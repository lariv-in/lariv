package lib

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const pinCodeUpsertBatchSize = 500

var pinCodeUpsertColumns = []string{
	"created_at", "updated_at", "pincode", "office_name", "office_type", "delivery",
	"district", "state_name", "circle_name", "region_name", "division_name", "latitude", "longitude",
}

func normalizeHeader(h string) string {
	h = strings.TrimPrefix(h, "\xef\xbb\xbf")
	h = strings.ToLower(strings.TrimSpace(h))
	h = strings.ReplaceAll(h, "_", "")
	h = strings.ReplaceAll(h, "-", "")
	h = strings.ReplaceAll(h, " ", "")
	return h
}

func cleanCSVText(s string) *string {
	cleaned := strings.Join(strings.Fields(s), " ")
	if cleaned == "" || strings.EqualFold(cleaned, "NA") {
		return nil
	}
	return &cleaned
}

func parseCSVFloat(s string) *float64 {
	cleaned := strings.TrimSpace(s)
	if cleaned == "" || strings.EqualFold(cleaned, "NA") {
		return nil
	}
	v, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return nil
	}
	return &v
}

// pinCodeRank scores a post-office row so that when multiple offices share one pincode,
// we keep the most informative representative (valid coords > delivery > HO > SO > BO).
func pinCodeRank(p PinCode) int {
	score := 0
	if p.Latitude != nil && p.Longitude != nil {
		score += 10
	}
	if strings.EqualFold(derefStr(p.Delivery), "Delivery") {
		score += 4
	}
	switch strings.ToUpper(derefStr(p.OfficeType)) {
	case "HO":
		score += 3
	case "SO":
		score += 2
	case "BO":
		score += 1
	}
	return score
}

// parsePinCodesCSV reads an India Post pin-code CSV and deduplicates rows by pincode.
func parsePinCodesCSV(r io.Reader) ([]PinCode, int, int, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true

	header, err := cr.Read()
	if err != nil {
		if err == io.EOF {
			return nil, 0, 0, ValidationError{Message: "CSV file is empty"}
		}
		return nil, 0, 0, ValidationError{Message: fmt.Sprintf("failed to read CSV header: %v", err)}
	}

	colIdx := map[string]int{}
	for i, h := range header {
		norm := normalizeHeader(h)
		switch norm {
		case "circlename", "circle":
			colIdx["circle_name"] = i
		case "regionname", "region":
			colIdx["region_name"] = i
		case "divisionname", "division":
			colIdx["division_name"] = i
		case "officename", "office":
			colIdx["office_name"] = i
		case "pincode", "pin", "postalcode":
			colIdx["pincode"] = i
		case "officetype":
			colIdx["office_type"] = i
		case "delivery":
			colIdx["delivery"] = i
		case "district":
			colIdx["district"] = i
		case "statename", "state":
			colIdx["state_name"] = i
		case "latitude", "lat":
			colIdx["latitude"] = i
		case "longitude", "lon", "lng":
			colIdx["longitude"] = i
		}
	}
	if _, ok := colIdx["pincode"]; !ok {
		return nil, 0, 0, ValidationError{Message: "CSV is missing required \"pincode\" column"}
	}

	get := func(rec []string, key string) string {
		idx, ok := colIdx[key]
		if !ok || idx >= len(rec) {
			return ""
		}
		return rec[idx]
	}

	byPin := make(map[string]PinCode)
	order := make([]string, 0, 20000)
	totalRows := 0
	skippedRows := 0

	for {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, 0, 0, ValidationError{Message: fmt.Sprintf("failed to read CSV row %d: %v", totalRows+2, err)}
		}
		totalRows++
		pin := normalizePinCode(get(rec, "pincode"))
		if pin == "" {
			skippedRows++
			continue
		}
		cand := PinCode{
			PinCode:      pin,
			OfficeName:   cleanCSVText(get(rec, "office_name")),
			OfficeType:   cleanCSVText(get(rec, "office_type")),
			Delivery:     cleanCSVText(get(rec, "delivery")),
			District:     cleanCSVText(get(rec, "district")),
			StateName:    cleanCSVText(get(rec, "state_name")),
			CircleName:   cleanCSVText(get(rec, "circle_name")),
			RegionName:   cleanCSVText(get(rec, "region_name")),
			DivisionName: cleanCSVText(get(rec, "division_name")),
			Latitude:     parseCSVFloat(get(rec, "latitude")),
			Longitude:    parseCSVFloat(get(rec, "longitude")),
		}
		existing, seen := byPin[pin]
		if !seen {
			byPin[pin] = cand
			order = append(order, pin)
		} else if pinCodeRank(cand) > pinCodeRank(existing) {
			byPin[pin] = cand
		}
	}

	if len(order) == 0 {
		return nil, totalRows, skippedRows, ValidationError{Message: "no valid pin codes found in CSV"}
	}

	out := make([]PinCode, 0, len(order))
	for _, pin := range order {
		out = append(out, byPin[pin])
	}
	return out, totalRows, skippedRows, nil
}

func upsertPinCodes(ctx context.Context, pool *pgxpool.Pool, items []PinCode) error {
	if len(items) == 0 {
		return nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	now := time.Now().UTC()
	colsPerRow := len(pinCodeUpsertColumns)
	for start := 0; start < len(items); start += pinCodeUpsertBatchSize {
		end := min(start+pinCodeUpsertBatchSize, len(items))
		batch := items[start:end]

		var valuesSQL strings.Builder
		args := make([]any, 0, len(batch)*colsPerRow)
		for i, p := range batch {
			if i > 0 {
				valuesSQL.WriteByte(',')
			}
			base := i * colsPerRow
			fmt.Fprintf(&valuesSQL, "($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
				base+1, base+2, base+3, base+4, base+5, base+6, base+7, base+8, base+9, base+10, base+11, base+12, base+13)
			args = append(args,
				now, now, p.PinCode, p.OfficeName, p.OfficeType, p.Delivery,
				p.District, p.StateName, p.CircleName, p.RegionName, p.DivisionName, p.Latitude, p.Longitude,
			)
		}
		sql := "INSERT INTO addresses.pin_codes (" + strings.Join(pinCodeUpsertColumns, ", ") + ") VALUES " +
			valuesSQL.String() + `
			ON CONFLICT (pincode) DO UPDATE SET
				updated_at = EXCLUDED.updated_at,
				office_name = EXCLUDED.office_name,
				office_type = EXCLUDED.office_type,
				delivery = EXCLUDED.delivery,
				district = EXCLUDED.district,
				state_name = EXCLUDED.state_name,
				circle_name = EXCLUDED.circle_name,
				region_name = EXCLUDED.region_name,
				division_name = EXCLUDED.division_name,
				latitude = EXCLUDED.latitude,
				longitude = EXCLUDED.longitude`
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func importPinCodesCSV(ctx context.Context, pool *pgxpool.Pool, r io.Reader) (PinCodeImportResult, error) {
	items, totalRows, skippedRows, err := parsePinCodesCSV(r)
	if err != nil {
		return PinCodeImportResult{}, err
	}
	if err := upsertPinCodes(ctx, pool, items); err != nil {
		return PinCodeImportResult{}, err
	}
	return PinCodeImportResult{
		TotalRows:     totalRows,
		ImportedCount: len(items),
		SkippedRows:   skippedRows,
	}, nil
}

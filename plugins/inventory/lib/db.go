package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

func poolFromBus(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("database pool not found; is lariv.pgdb installed?")
	}
	return pool, nil
}

type stockRow struct {
	ID      int64
	Name    string
	QtyType string
	QtyUnit string
}

type partyInput struct {
	CreatedByID        int64
	Number             string
	Datetime           time.Time
	VehicleOutDatetime *time.Time
	TransactingPartyID int64
	VehicleType        string
	VehicleNumber      string
	References         [][2]string
	DriverID           *int64
	DeliveryChallan    *int64
	InIDs              []int64
	ProcessIDs         []int64
	Lines              []LineInput
}

type processInput struct {
	CreatedByID        int64
	Number             string
	Datetime           time.Time
	TransactingPartyID int64
	References         [][2]string
	Inputs             []LineInput
	Outputs            []LineInput
}

type preferences struct {
	MovementNumberFormat string
	CompanyName          string
	CompanyAddress       string
	CompanyPhone         pgdb.PhoneNumber
	CompanyEmail         string
	CompanyGSTIN         string
	Terms                string
	LogoVNodeID          *int64
	SignatureVNodeID     *int64
	MovementInTemplate   string
	MovementOutTemplate  string
	DefaultReferences    [][2]string
}

func optionalText(raw string) *string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func positiveID(id int64) *int64 {
	if id > 0 {
		return &id
	}
	return nil
}

func dedupeIDs(ids []int64) []int64 {
	out := make([]int64, 0, len(ids))
	seen := map[int64]struct{}{}
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func createStock(ctx context.Context, pool *pgxpool.Pool, name, qtyType, qtyUnit string) (int64, error) {
	ty, err := formula.ParseVariableType(qtyType)
	if err != nil {
		return 0, fmt.Errorf("unknown quantity type `%s`", qtyType)
	}
	unit, err := stockDisplayUnit(ty, qtyUnit)
	if err != nil {
		return 0, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, fmt.Errorf("name is required")
	}
	var id int64
	err = pool.QueryRow(ctx, `
		INSERT INTO inventory.inventory_stocks (created_at, updated_at, name, qty_type, qty_unit)
		VALUES (now(), now(), $1, $2, $3) RETURNING id`, name, string(ty), unit).Scan(&id)
	return id, err
}

// updateStock updates a stock row, rejecting quantity-type changes whenever any
// in, out, or process movement line references the stock.
func updateStock(ctx context.Context, pool *pgxpool.Pool, id int64, name, qtyType, qtyUnit string) error {
	existing, ok, err := findStock(ctx, pool, id)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("stock not found")
	}
	ty, err := formula.ParseVariableType(qtyType)
	if err != nil {
		return fmt.Errorf("unknown quantity type `%s`", qtyType)
	}
	if string(ty) != existing.QtyType {
		var n int
		if err := pool.QueryRow(ctx, `
			SELECT (
				(SELECT COUNT(*) FROM inventory.inventory_stock_movement_in_lines WHERE stock_id = $1) +
				(SELECT COUNT(*) FROM inventory.inventory_stock_movement_out_lines WHERE stock_id = $1) +
				(SELECT COUNT(*) FROM inventory.inventory_stock_movement_process_lines WHERE stock_id = $1)
			)`, id).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("quantity type cannot change while movement lines exist")
		}
	}
	unit, err := stockDisplayUnit(ty, qtyUnit)
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("name is required")
	}
	tag, err := pool.Exec(ctx, `
		UPDATE inventory.inventory_stocks SET updated_at = now(), name = $2, qty_type = $3, qty_unit = $4 WHERE id = $1`,
		id, name, string(ty), unit)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("stock not found")
	}
	return nil
}

func deleteStock(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	tag, err := pool.Exec(ctx, `DELETE FROM inventory.inventory_stocks WHERE id = $1`, id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return fmt.Errorf("stock is used by a movement")
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("stock not found")
	}
	return nil
}

func findStock(ctx context.Context, pool *pgxpool.Pool, id int64) (stockRow, bool, error) {
	var row stockRow
	err := pool.QueryRow(ctx, `SELECT id, name, qty_type, qty_unit FROM inventory.inventory_stocks WHERE id = $1`, id).
		Scan(&row.ID, &row.Name, &row.QtyType, &row.QtyUnit)
	if errors.Is(err, pgx.ErrNoRows) {
		return stockRow{}, false, nil
	}
	if err != nil {
		return stockRow{}, false, err
	}
	return row, true, nil
}

func stockNames(ctx context.Context, pool *pgxpool.Pool, ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `SELECT id, name FROM inventory.inventory_stocks WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

func prepareLines(ctx context.Context, pool *pgxpool.Pool, lines []LineInput) ([]preparedLine, error) {
	if len(lines) == 0 {
		return nil, fmt.Errorf("add at least one line")
	}
	out := make([]preparedLine, 0, len(lines))
	for _, input := range lines {
		if input.StockID <= 0 {
			return nil, fmt.Errorf("stock is required")
		}
		stock, ok, err := findStock(ctx, pool, input.StockID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("stock not found")
		}
		qtyType := input.QtyType
		qtyUnit := input.QtyUnit
		if strings.TrimSpace(qtyType) == "" {
			qtyType = stock.QtyType
		}
		if strings.TrimSpace(qtyUnit) == "" {
			qtyUnit = stock.QtyUnit
		}
		storedType, storedUnit, err := checkLine(stock.QtyType, stock.QtyUnit, input.Qty, qtyUnit, qtyType)
		if err != nil {
			return nil, err
		}
		out = append(out, preparedLine{
			StockID: stock.ID,
			Qty:     input.Qty,
			QtyUnit: storedUnit,
			QtyType: storedType,
		})
	}
	return out, nil
}

// nextMovementNumber keeps an explicit requested number or formats the next
// sequence number across all three movement tables (global and Indian fiscal year).
func nextMovementNumber(ctx context.Context, q pgx.Tx, datetime time.Time, kind, requested string) (string, error) {
	if trimmed := strings.TrimSpace(requested); trimmed != "" {
		return trimmed, nil
	}
	prefs, err := loadPreferences(ctx, q)
	if err != nil {
		return "", err
	}
	total, err := movementCount(ctx, q, time.Time{}, time.Time{})
	if err != nil {
		return "", err
	}
	_, start, end := fiscalBounds(datetime)
	fiscal, err := movementCount(ctx, q, start, end)
	if err != nil {
		return "", err
	}
	return formatMovementNumber(prefs.MovementNumberFormat, datetime, total+1, fiscal+1, kind), nil
}

func movementCount(ctx context.Context, q pgx.Tx, start, end time.Time) (int64, error) {
	var n int64
	filter := ""
	args := []any{}
	if !start.IsZero() {
		filter = " WHERE datetime >= $1 AND datetime < $2"
		args = []any{start, end}
	}
	for _, table := range []string{
		"inventory.inventory_stock_movements_in",
		"inventory.inventory_stock_movements_out",
		"inventory.inventory_stock_movements_process",
	} {
		var part int64
		if err := q.QueryRow(ctx, `SELECT COUNT(*) FROM `+table+filter, args...).Scan(&part); err != nil {
			return 0, err
		}
		n += part
	}
	return n, nil
}

func createIn(ctx context.Context, pool *pgxpool.Pool, input partyInput) (int64, error) {
	prepared, err := prepareLines(ctx, pool, input.Lines)
	if err != nil {
		return 0, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	number, err := nextMovementNumber(ctx, tx, input.Datetime, kindIn, input.Number)
	if err != nil {
		return 0, err
	}
	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO inventory.inventory_stock_movements_in
			(created_at, updated_at, datetime, vehicle_out_datetime, number, transacting_party_id, vehicle_type, vehicle_number, "references", driver_id, delivery_challan, created_by_id)
		VALUES (now(), now(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
		input.Datetime, input.VehicleOutDatetime, number, input.TransactingPartyID,
		optionalText(input.VehicleType), optionalText(input.VehicleNumber), financecommon.NormalizeReferences(input.References),
		input.DriverID, input.DeliveryChallan, positiveID(input.CreatedByID),
	).Scan(&id)
	if err != nil {
		return 0, err
	}
	if err := insertLines(ctx, tx, "inventory.inventory_stock_movement_in_lines", id, "", prepared); err != nil {
		return 0, err
	}
	return id, tx.Commit(ctx)
}

func updateIn(ctx context.Context, pool *pgxpool.Pool, id int64, input partyInput) error {
	prepared, err := prepareLines(ctx, pool, input.Lines)
	if err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	number, err := nextMovementNumber(ctx, tx, input.Datetime, kindIn, input.Number)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE inventory.inventory_stock_movements_in
		SET updated_at = now(), datetime = $2, vehicle_out_datetime = $3, number = $4, transacting_party_id = $5,
			vehicle_type = $6, vehicle_number = $7, "references" = $8, driver_id = $9, delivery_challan = $10
		WHERE id = $1`,
		id, input.Datetime, input.VehicleOutDatetime, number, input.TransactingPartyID,
		optionalText(input.VehicleType), optionalText(input.VehicleNumber), financecommon.NormalizeReferences(input.References),
		input.DriverID, input.DeliveryChallan)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("movement not found")
	}
	if _, err := tx.Exec(ctx, `DELETE FROM inventory.inventory_stock_movement_in_lines WHERE movement_id = $1`, id); err != nil {
		return err
	}
	if err := insertLines(ctx, tx, "inventory.inventory_stock_movement_in_lines", id, "", prepared); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func deleteIn(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	var used int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM inventory.inventory_stock_movement_out_ins WHERE in_id = $1`, id).Scan(&used); err != nil {
		return err
	}
	if used > 0 {
		return fmt.Errorf("movement is used by an out movement")
	}
	tag, err := pool.Exec(ctx, `DELETE FROM inventory.inventory_stock_movements_in WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("movement not found")
	}
	return nil
}

func createOut(ctx context.Context, pool *pgxpool.Pool, input partyInput) (int64, error) {
	sources, err := requireOutSources(ctx, pool, input.InIDs, input.ProcessIDs)
	if err != nil {
		return 0, err
	}
	prepared, err := prepareLines(ctx, pool, input.Lines)
	if err != nil {
		return 0, err
	}
	if err := ensureOutWithinSources(ctx, pool, sources.inIDs, sources.processIDs, prepared); err != nil {
		return 0, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	number, err := nextMovementNumber(ctx, tx, input.Datetime, kindOut, input.Number)
	if err != nil {
		return 0, err
	}
	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO inventory.inventory_stock_movements_out
			(created_at, updated_at, datetime, vehicle_out_datetime, number, transacting_party_id, vehicle_type, vehicle_number, "references", driver_id, created_by_id)
		VALUES (now(), now(), $1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		input.Datetime, input.VehicleOutDatetime, number, input.TransactingPartyID,
		optionalText(input.VehicleType), optionalText(input.VehicleNumber), financecommon.NormalizeReferences(input.References),
		input.DriverID, positiveID(input.CreatedByID),
	).Scan(&id)
	if err != nil {
		return 0, err
	}
	if err := replaceOutSources(ctx, tx, id, sources); err != nil {
		return 0, err
	}
	if err := insertLines(ctx, tx, "inventory.inventory_stock_movement_out_lines", id, "", prepared); err != nil {
		return 0, err
	}
	return id, tx.Commit(ctx)
}

func updateOut(ctx context.Context, pool *pgxpool.Pool, id int64, input partyInput) error {
	sources, err := requireOutSources(ctx, pool, input.InIDs, input.ProcessIDs)
	if err != nil {
		return err
	}
	prepared, err := prepareLines(ctx, pool, input.Lines)
	if err != nil {
		return err
	}
	if err := ensureOutWithinSources(ctx, pool, sources.inIDs, sources.processIDs, prepared); err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	number, err := nextMovementNumber(ctx, tx, input.Datetime, kindOut, input.Number)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE inventory.inventory_stock_movements_out
		SET updated_at = now(), datetime = $2, vehicle_out_datetime = $3, number = $4, transacting_party_id = $5,
			vehicle_type = $6, vehicle_number = $7, "references" = $8, driver_id = $9
		WHERE id = $1`,
		id, input.Datetime, input.VehicleOutDatetime, number, input.TransactingPartyID,
		optionalText(input.VehicleType), optionalText(input.VehicleNumber), financecommon.NormalizeReferences(input.References), input.DriverID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("movement not found")
	}
	if err := replaceOutSources(ctx, tx, id, sources); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM inventory.inventory_stock_movement_out_lines WHERE movement_id = $1`, id); err != nil {
		return err
	}
	if err := insertLines(ctx, tx, "inventory.inventory_stock_movement_out_lines", id, "", prepared); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func deleteOut(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM inventory.inventory_stock_movement_out_ins WHERE out_id = $1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM inventory.inventory_stock_movement_out_processes WHERE out_id = $1`, id); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM inventory.inventory_stock_movements_out WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("movement not found")
	}
	return tx.Commit(ctx)
}

func createProcess(ctx context.Context, pool *pgxpool.Pool, input processInput) (int64, error) {
	inputs, err := prepareLines(ctx, pool, input.Inputs)
	if err != nil {
		return 0, err
	}
	outputs, err := prepareLines(ctx, pool, input.Outputs)
	if err != nil {
		return 0, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	number, err := nextMovementNumber(ctx, tx, input.Datetime, kindProcess, input.Number)
	if err != nil {
		return 0, err
	}
	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO inventory.inventory_stock_movements_process
			(created_at, updated_at, datetime, number, transacting_party_id, "references", created_by_id)
		VALUES (now(), now(), $1, $2, $3, $4, $5) RETURNING id`,
		input.Datetime, number, input.TransactingPartyID, financecommon.NormalizeReferences(input.References), positiveID(input.CreatedByID)).Scan(&id)
	if err != nil {
		return 0, err
	}
	if err := insertLines(ctx, tx, "inventory.inventory_stock_movement_process_lines", id, sideInput, inputs); err != nil {
		return 0, err
	}
	if err := insertLines(ctx, tx, "inventory.inventory_stock_movement_process_lines", id, sideOutput, outputs); err != nil {
		return 0, err
	}
	return id, tx.Commit(ctx)
}

func updateProcess(ctx context.Context, pool *pgxpool.Pool, id int64, input processInput) error {
	inputs, err := prepareLines(ctx, pool, input.Inputs)
	if err != nil {
		return err
	}
	outputs, err := prepareLines(ctx, pool, input.Outputs)
	if err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	number, err := nextMovementNumber(ctx, tx, input.Datetime, kindProcess, input.Number)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE inventory.inventory_stock_movements_process
		SET updated_at = now(), datetime = $2, number = $3, transacting_party_id = $4, "references" = $5 WHERE id = $1`,
		id, input.Datetime, number, input.TransactingPartyID, financecommon.NormalizeReferences(input.References))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("movement not found")
	}
	if _, err := tx.Exec(ctx, `DELETE FROM inventory.inventory_stock_movement_process_lines WHERE movement_id = $1`, id); err != nil {
		return err
	}
	if err := insertLines(ctx, tx, "inventory.inventory_stock_movement_process_lines", id, sideInput, inputs); err != nil {
		return err
	}
	if err := insertLines(ctx, tx, "inventory.inventory_stock_movement_process_lines", id, sideOutput, outputs); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func deleteProcess(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	var used int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM inventory.inventory_stock_movement_out_processes WHERE process_id = $1`, id).Scan(&used); err != nil {
		return err
	}
	if used > 0 {
		return fmt.Errorf("movement is used by an out movement")
	}
	tag, err := pool.Exec(ctx, `DELETE FROM inventory.inventory_stock_movements_process WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("movement not found")
	}
	return nil
}

func insertLines(ctx context.Context, tx pgx.Tx, table string, movementID int64, side string, lines []preparedLine) error {
	for _, line := range lines {
		if side == "" {
			_, err := tx.Exec(ctx, `INSERT INTO `+table+` (created_at, updated_at, stock_id, movement_id, qty, qty_unit, qty_type)
				VALUES (now(), now(), $1, $2, $3, $4, $5)`,
				line.StockID, movementID, line.Qty, line.QtyUnit, line.QtyType)
			if err != nil {
				return err
			}
			continue
		}
		_, err := tx.Exec(ctx, `INSERT INTO `+table+` (created_at, updated_at, stock_id, movement_id, qty, qty_unit, qty_type, side)
			VALUES (now(), now(), $1, $2, $3, $4, $5, $6)`,
			line.StockID, movementID, line.Qty, line.QtyUnit, line.QtyType, side)
		if err != nil {
			return err
		}
	}
	return nil
}

type outSources struct {
	inIDs      []int64
	processIDs []int64
}

func requireOutSources(ctx context.Context, pool *pgxpool.Pool, inIDs, processIDs []int64) (outSources, error) {
	inIDs = dedupeIDs(inIDs)
	processIDs = dedupeIDs(processIDs)
	if len(inIDs) == 0 && len(processIDs) == 0 {
		return outSources{}, fmt.Errorf("select an in or process movement")
	}
	if len(inIDs) > 0 {
		var n int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM inventory.inventory_stock_movements_in WHERE id = ANY($1)`, inIDs).Scan(&n); err != nil {
			return outSources{}, err
		}
		if n != len(inIDs) {
			return outSources{}, fmt.Errorf("in movement not found")
		}
	}
	if len(processIDs) > 0 {
		var n int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM inventory.inventory_stock_movements_process WHERE id = ANY($1)`, processIDs).Scan(&n); err != nil {
			return outSources{}, err
		}
		if n != len(processIDs) {
			return outSources{}, fmt.Errorf("process movement not found")
		}
	}
	return outSources{inIDs: inIDs, processIDs: processIDs}, nil
}

func replaceOutSources(ctx context.Context, tx pgx.Tx, outID int64, sources outSources) error {
	if _, err := tx.Exec(ctx, `DELETE FROM inventory.inventory_stock_movement_out_ins WHERE out_id = $1`, outID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM inventory.inventory_stock_movement_out_processes WHERE out_id = $1`, outID); err != nil {
		return err
	}
	for _, id := range sources.inIDs {
		if _, err := tx.Exec(ctx, `INSERT INTO inventory.inventory_stock_movement_out_ins (out_id, in_id) VALUES ($1, $2)`, outID, id); err != nil {
			return err
		}
	}
	for _, id := range sources.processIDs {
		if _, err := tx.Exec(ctx, `INSERT INTO inventory.inventory_stock_movement_out_processes (out_id, process_id) VALUES ($1, $2)`, outID, id); err != nil {
			return err
		}
	}
	return nil
}

// ensureOutWithinSources verifies that every out-movement line is present on
// the selected in/process sources and does not exceed their combined quantity
// (converted into each stock's display unit).
func ensureOutWithinSources(ctx context.Context, pool *pgxpool.Pool, inIDs, processIDs []int64, lines []preparedLine) error {
	if len(inIDs) == 0 && len(processIDs) == 0 {
		return fmt.Errorf("select an in or process movement")
	}
	available := map[int64][]QtyLine{}
	if len(inIDs) > 0 {
		rows, err := pool.Query(ctx, `
			SELECT stock_id, qty, qty_unit, qty_type FROM inventory.inventory_stock_movement_in_lines WHERE movement_id = ANY($1)`, inIDs)
		if err != nil {
			return err
		}
		if err := collectQty(rows, QtyAdd, available); err != nil {
			return err
		}
	}
	if len(processIDs) > 0 {
		rows, err := pool.Query(ctx, `
			SELECT stock_id, qty, qty_unit, qty_type FROM inventory.inventory_stock_movement_process_lines
			WHERE movement_id = ANY($1) AND side = $2`, processIDs, sideOutput)
		if err != nil {
			return err
		}
		if err := collectQty(rows, QtyAdd, available); err != nil {
			return err
		}
	}
	taken := map[int64][]QtyLine{}
	var stockIDs []int64
	seen := map[int64]struct{}{}
	for _, line := range lines {
		taken[line.StockID] = append(taken[line.StockID], QtyLine{Sign: QtyAdd, Qty: line.Qty, QtyUnit: line.QtyUnit, QtyType: line.QtyType})
		if _, ok := seen[line.StockID]; !ok {
			seen[line.StockID] = struct{}{}
			stockIDs = append(stockIDs, line.StockID)
		}
	}
	names, err := stockNames(ctx, pool, stockIDs)
	if err != nil {
		return err
	}
	for _, stockID := range stockIDs {
		name := names[stockID]
		if name == "" {
			name = fmt.Sprintf("#%d", stockID)
		}
		sourceLines, ok := available[stockID]
		if !ok {
			return fmt.Errorf("%s is not on the selected movements", name)
		}
		stock, found, err := findStock(ctx, pool, stockID)
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("%s was not found", name)
		}
		over, err := outExceeds(stock.QtyType, stock.QtyUnit, sourceLines, taken[stockID])
		if err != nil {
			return err
		}
		if over {
			return fmt.Errorf("%s is more than the selected movements have", name)
		}
	}
	return nil
}

func collectQty(rows pgx.Rows, sign QtySign, into map[int64][]QtyLine) error {
	defer rows.Close()
	for rows.Next() {
		var id int64
		var qty formula.Decimal
		var unit, ty string
		if err := rows.Scan(&id, &qty, &unit, &ty); err != nil {
			return err
		}
		into[id] = append(into[id], QtyLine{Sign: sign, Qty: qty, QtyUnit: unit, QtyType: ty})
	}
	return rows.Err()
}

func loadPreferences(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}) (preferences, error) {
	var p preferences
	var format, name, address, phone, email, gstin, terms, inTmpl, outTmpl *string
	err := q.QueryRow(ctx, `
		SELECT movement_number_format, company_name, company_address, company_phone, company_email, company_gstin,
			terms_and_conditions, logo_vnode_id, signature_vnode_id, movement_in_template, movement_out_template,
			COALESCE(default_references, '[]'::jsonb)
		FROM inventory.inventory_preferences WHERE id = 1`).Scan(
		&format, &name, &address, &phone, &email, &gstin, &terms, &p.LogoVNodeID, &p.SignatureVNodeID, &inTmpl, &outTmpl,
		&p.DefaultReferences)
	if errors.Is(err, pgx.ErrNoRows) {
		return preferences{MovementNumberFormat: defaultMovementNumberFormat}, nil
	}
	if err != nil {
		return preferences{}, err
	}
	p.MovementNumberFormat = deref(format)
	p.CompanyName = deref(name)
	p.CompanyAddress = deref(address)
	p.CompanyPhone = pgdb.PhoneNumber(deref(phone))
	p.CompanyEmail = deref(email)
	p.CompanyGSTIN = deref(gstin)
	p.Terms = deref(terms)
	p.MovementInTemplate = deref(inTmpl)
	p.MovementOutTemplate = deref(outTmpl)
	if strings.TrimSpace(p.MovementNumberFormat) == "" {
		p.MovementNumberFormat = defaultMovementNumberFormat
	}
	return p, nil
}

func savePreferences(ctx context.Context, pool *pgxpool.Pool, p preferences) error {
	country := pgdb.DefaultPhoneCountry()
	if country == "" {
		country = "IN"
	}
	companyPhone, err := pgdb.ParsePhoneNumber(string(p.CompanyPhone), country)
	if err != nil {
		return errors.New("enter a valid company phone number")
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO inventory.inventory_preferences (
			id, created_at, updated_at, movement_number_format, company_name, company_address, company_phone,
			company_email, company_gstin, terms_and_conditions, logo_vnode_id, signature_vnode_id,
			movement_in_template, movement_out_template, default_references)
		VALUES (1, now(), now(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT (id) DO UPDATE SET
			updated_at = now(),
			movement_number_format = EXCLUDED.movement_number_format,
			company_name = EXCLUDED.company_name,
			company_address = EXCLUDED.company_address,
			company_phone = EXCLUDED.company_phone,
			company_email = EXCLUDED.company_email,
			company_gstin = EXCLUDED.company_gstin,
			terms_and_conditions = EXCLUDED.terms_and_conditions,
			logo_vnode_id = EXCLUDED.logo_vnode_id,
			signature_vnode_id = EXCLUDED.signature_vnode_id,
			movement_in_template = EXCLUDED.movement_in_template,
			movement_out_template = EXCLUDED.movement_out_template,
			default_references = EXCLUDED.default_references`,
		optionalText(p.MovementNumberFormat), optionalText(p.CompanyName), optionalText(p.CompanyAddress),
		optionalText(string(companyPhone)), optionalText(p.CompanyEmail), optionalText(p.CompanyGSTIN), optionalText(p.Terms),
		p.LogoVNodeID, p.SignatureVNodeID, optionalText(p.MovementInTemplate), optionalText(p.MovementOutTemplate),
		financecommon.NormalizeReferences(p.DefaultReferences))
	return err
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// onHandFor computes formatted on-hand balances for stocks by summing in lines
// and process outputs (+) against out lines and process inputs (-).
func onHandFor(ctx context.Context, pool *pgxpool.Pool, stocks []stockRow) (map[int64]string, error) {
	if len(stocks) == 0 {
		return map[int64]string{}, nil
	}
	ids := make([]int64, len(stocks))
	byID := map[int64]stockRow{}
	for i, s := range stocks {
		ids[i] = s.ID
		byID[s.ID] = s
	}
	lines := map[int64][]QtyLine{}
	queries := []struct {
		sql  string
		sign QtySign
		args []any
	}{
		{`SELECT stock_id, qty, qty_unit, qty_type FROM inventory.inventory_stock_movement_in_lines WHERE stock_id = ANY($1)`, QtyAdd, []any{ids}},
		{`SELECT stock_id, qty, qty_unit, qty_type FROM inventory.inventory_stock_movement_out_lines WHERE stock_id = ANY($1)`, QtySubtract, []any{ids}},
		{`SELECT stock_id, qty, qty_unit, qty_type FROM inventory.inventory_stock_movement_process_lines WHERE stock_id = ANY($1) AND side = 'input'`, QtySubtract, []any{ids}},
		{`SELECT stock_id, qty, qty_unit, qty_type FROM inventory.inventory_stock_movement_process_lines WHERE stock_id = ANY($1) AND side = 'output'`, QtyAdd, []any{ids}},
	}
	for _, q := range queries {
		rows, err := pool.Query(ctx, q.sql, q.args...)
		if err != nil {
			return nil, err
		}
		if err := collectQty(rows, q.sign, lines); err != nil {
			return nil, err
		}
	}
	out := map[int64]string{}
	for _, stock := range stocks {
		sum, err := sumOnHand(stock.QtyType, stock.QtyUnit, lines[stock.ID])
		if err != nil {
			out[stock.ID] = err.Error()
			continue
		}
		out[stock.ID] = formatOnHand(sum, stock.QtyUnit)
	}
	return out, nil
}

package lib

import (
	"testing"
	"time"
)

func csvRow(pairs ...string) map[string]string {
	m := map[string]string{}
	for i := 0; i+1 < len(pairs); i += 2 {
		m[pairs[i]] = pairs[i+1]
	}
	return m
}

func TestJoinUsesPrefixAndBankMeta(t *testing.T) {
	banks := map[string]bankMeta{"HDFC": {ACHCredit: true, ACHDebit: true, APBS: true, BankType: strPtr("Private")}}
	row, ok := joinBranchRow(csvRow(
		"BANK", "HDFC Bank", "IFSC", "HDFC0001234", "BRANCH", "Andheri", "IMPS", "true",
		"MICR", "400240001", "CONTACT", "", "SWIFT", "",
	), banks, map[string]string{})
	if !ok {
		t.Fatal("expected row")
	}
	if row.BankCode != "HDFC" || !row.ACHCredit || row.NACHDebit || !row.IMPS {
		t.Fatalf("unexpected row: %+v", row)
	}
	if row.MICR == nil || *row.MICR != "400240001" || row.Swift != nil || row.Contact != nil {
		t.Fatalf("unexpected optional cells: %+v", row)
	}
	if row.BankType == nil || *row.BankType != "Private" {
		t.Fatalf("bank type not joined: %+v", row)
	}
}

func TestJoinHonoursSubletAndBlankBankName(t *testing.T) {
	banks := map[string]bankMeta{"AACX": {ACHCredit: true, BankType: strPtr("O-UCB")}}
	sublets := map[string]string{"HDFC0CAACOB": "AACX"}
	row, ok := joinBranchRow(csvRow("BANK", "", "IFSC", "HDFC0CAACOB", "SWIFT", "ABCDEFGH"), banks, sublets)
	if !ok {
		t.Fatal("expected row")
	}
	if row.BankCode != "AACX" || row.BankName != nil || !row.ACHCredit || row.ACHDebit {
		t.Fatalf("unexpected row: %+v", row)
	}
}

func TestJoinSkipsRowWithoutIFSC(t *testing.T) {
	if _, ok := joinBranchRow(csvRow("BANK", "X", "IFSC", "  "), nil, nil); ok {
		t.Fatal("row without IFSC should be skipped")
	}
}

func TestParseIFSCCSVDedupesByIFSC(t *testing.T) {
	data := []byte("BANK,IFSC,BRANCH,CENTRE,DISTRICT,STATE,ADDRESS,CONTACT,IMPS,RTGS,CITY,ISO3166,NEFT,MICR,UPI,SWIFT\n" +
		"HDFC Bank,HDFC0000001,Old,,,,,,true,true,,,true,,true,\n" +
		"HDFC Bank,HDFC0000001,New,,,,,,true,true,,,true,,true,\n" +
		"HDFC Bank,HDFC0000002,Other,,,,,,false,false,,,false,,false,\n")
	rows, err := parseIFSCCSV(data, nil, nil)
	if err != nil {
		t.Fatalf("parseIFSCCSV: %v", err)
	}
	if len(rows) != 2 || rows[0].BranchName == nil || *rows[0].BranchName != "New" {
		t.Fatalf("unexpected rows: %+v", rows)
	}
}

func TestParseBanksJSON(t *testing.T) {
	banks, err := parseBanksJSON([]byte(`{"HDFC":{"ach_credit":true,"type":"Private"},"XXXX":{"type":" "}}`))
	if err != nil {
		t.Fatalf("parseBanksJSON: %v", err)
	}
	if !banks["HDFC"].ACHCredit || banks["HDFC"].BankType == nil || banks["XXXX"].BankType != nil {
		t.Fatalf("unexpected banks: %+v", banks)
	}
}

func TestSleepUntilRespects24hWindow(t *testing.T) {
	now := time.Now()
	if got := sleepUntilNextSync(nil, now); got != 0 {
		t.Fatalf("never synced should sync now, got %v", got)
	}
	recent := now.Add(-time.Hour)
	if got := sleepUntilNextSync(&recent, now); got < 22*time.Hour {
		t.Fatalf("recent sync should wait ~23h, got %v", got)
	}
	old := now.Add(-25 * time.Hour)
	if got := sleepUntilNextSync(&old, now); got != 0 {
		t.Fatalf("old sync should run now, got %v", got)
	}
}

func TestBankLabel(t *testing.T) {
	if got := bankLabel("HDFC0001234", "HDFC Bank", "Andheri"); got != "HDFC0001234 — HDFC Bank / Andheri" {
		t.Fatalf("got %q", got)
	}
	if got := bankLabel("HDFC0001234", "", ""); got != "HDFC0001234" {
		t.Fatalf("got %q", got)
	}
}

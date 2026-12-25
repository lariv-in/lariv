package lib

import (
	"errors"
	"strings"
	"testing"
)

func TestParsePinCodesCSVDeduplicatesAndHandlesNA(t *testing.T) {
	sample := "\xef\xbb\xbfcirclename,regionname,divisionname,officename,pincode,officetype,delivery,district,statename,latitude,longitude\n" +
		`"Telangana Circle","Hyderabad Region","Adilabad Division","Kothimir B.O",504273,BO,Delivery,"KUMURAM BHEEM ASIFABAD",TELANGANA,19.3638689,79.5376658` + "\n" +
		`"Telangana Circle","Hyderabad Region","Adilabad Division","Kukuda B.O",504299,BO,Delivery,"KUMURAM BHEEM ASIFABAD",TELANGANA,NA,NA` + "\n" +
		`"Telangana Circle","Hyderabad Region","Adilabad Division","Papanpet B.O",504299,BO,Delivery,"KUMURAM BHEEM ASIFABAD",TELANGANA,19.4764899,79.5839230` + "\n" +
		`"Telangana Circle","Hyderabad Region","Adilabad Division","Old Town B.O",504296,BO,"Non Delivery","KUMURAM BHEEM ASIFABAD",TELANGANA,19.3454350,79.4782916` + "\n" +
		`"Telangana Circle","Hyderabad Region","Adilabad Division","Kammergaon  S.O",504296,SO,Delivery,"KUMURAM BHEEM ASIFABAD",TELANGANA,19.3285752,79.4760132` + "\n" +
		`"Telangana Circle","Hyderabad Region","Adilabad Division","Empty Pin",,BO,Delivery,"KUMURAM BHEEM ASIFABAD",TELANGANA,NA,NA` + "\n"

	items, total, skipped, err := parsePinCodesCSV(strings.NewReader(sample))
	if err != nil {
		t.Fatalf("parsePinCodesCSV: %v", err)
	}
	if total != 6 || skipped != 1 || len(items) != 3 {
		t.Fatalf("got total=%d skipped=%d len=%d, want 6/1/3", total, skipped, len(items))
	}

	byPin := map[string]PinCode{}
	for _, item := range items {
		byPin[item.PinCode] = item
	}

	p504273 := byPin["504273"]
	if derefStr(p504273.OfficeName) != "Kothimir B.O" || p504273.Latitude == nil || p504273.Longitude == nil {
		t.Fatalf("unexpected 504273: %+v", p504273)
	}

	// Row with valid coordinates must beat NA row for 504299.
	p504299 := byPin["504299"]
	if derefStr(p504299.OfficeName) != "Papanpet B.O" || p504299.Latitude == nil {
		t.Fatalf("expected Papanpet B.O with coords for 504299, got %+v", p504299)
	}

	// Delivery SO must beat Non Delivery BO for 504296, and double spaces are collapsed.
	p504296 := byPin["504296"]
	if derefStr(p504296.OfficeName) != "Kammergaon S.O" || derefStr(p504296.OfficeType) != "SO" {
		t.Fatalf("expected Kammergaon S.O for 504296, got %+v", p504296)
	}
}

func TestParsePinCodesCSVMissingColumnAndEmpty(t *testing.T) {
	if _, _, _, err := parsePinCodesCSV(strings.NewReader("")); err == nil {
		t.Fatal("expected error for empty CSV")
	}
	_, _, _, err := parsePinCodesCSV(strings.NewReader("city,state\nHyderabad,Telangana\n"))
	if _, ok := errors.AsType[ValidationError](err); !ok {
		t.Fatalf("expected ValidationError for missing pincode column, got %v", err)
	}
}

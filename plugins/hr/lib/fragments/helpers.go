package fragments

import "strconv"

var commonNationalities = []string{
	"Indian",
	"Afghan",
	"American",
	"Australian",
	"Bangladeshi",
	"Bhutanese",
	"British",
	"Canadian",
	"Chinese",
	"Emirati",
	"Filipino",
	"French",
	"German",
	"Indonesian",
	"Irish",
	"Italian",
	"Japanese",
	"Malaysian",
	"Nepalese",
	"Nigerian",
	"Pakistani",
	"Russian",
	"Saudi Arabian",
	"Singaporean",
	"South African",
	"South Korean",
	"Spanish",
	"Sri Lankan",
	"Thai",
	"Vietnamese",
	"Other",
}

func hasNationality(value string) bool {
	for _, n := range commonNationalities {
		if n == value {
			return true
		}
	}
	return false
}

func itoa(n int) string {
	return strconv.Itoa(n)
}

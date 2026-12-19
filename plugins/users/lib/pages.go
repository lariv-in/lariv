package lib

import "time"

type listView struct {
	Query         listQuery
	Users         []User
	Total         int64
	ShowLastLogin bool
	Timezone      string
	Path          string
	Picker        bool
	MyselfID      int64
	ShowMyself    bool
}

func emailText(email *string) string {
	if email == nil {
		return ""
	}
	return *email
}

// formatWhen formats value in the IANA timezone tz, returning "Never" for nil
// timestamps and falling back to UTC if tz is empty or invalid.
func formatWhen(value *time.Time, tz string) string {
	if value == nil {
		return "Never"
	}
	loc := time.UTC
	if tz != "" {
		if loaded, err := time.LoadLocation(tz); err == nil {
			loc = loaded
		}
	}
	return value.In(loc).Format("2006-01-02 15:04 MST")
}

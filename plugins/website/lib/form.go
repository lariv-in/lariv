package lib

import (
	"net/http"
	"strconv"
	"strings"
)

func parseRequestForm(r *http.Request) error {
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/form-data") {
		return r.ParseMultipartForm(32 << 20)
	}
	return r.ParseForm()
}

func parsePositiveID(raw string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func parseOptPositiveID(raw string) (*int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	id, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil || id <= 0 {
		return nil, err
	}
	return &id, nil
}

// parseRefIDs accepts both repeated form values and comma-separated values (as emitted by
// FormData.append on array values in lariv-form.js).
func parseRefIDs(values []string) []int64 {
	var out []int64
	seen := map[int64]struct{}{}
	for _, entry := range values {
		for _, part := range strings.Split(entry, ",") {
			id, ok := parsePositiveID(part)
			if !ok {
				continue
			}
			if _, exists := seen[id]; exists {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out
}

func parseCheckbox(values []string) bool {
	for _, v := range values {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "1", "on", "yes":
			return true
		}
	}
	return false
}

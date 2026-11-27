package lib

import "encoding/json"

// LogDescriptionSides converts a stored audit log description into the left and
// right JSON strings needed by <lariv-json-diff>.
//
// Create diffs null -> row. Delete diffs row -> null.
// Update rows stored as {"before","after"} use those full documents.
// Legacy update rows stored as {"field":{"from","to"}} reconstruct left and right maps.
func LogDescriptionSides(kind string, raw json.RawMessage) (string, string) {
	var parsed any
	if len(raw) == 0 || json.Unmarshal(raw, &parsed) != nil {
		return "null", "null"
	}
	switch kind {
	case string(KindCreate):
		return "null", marshalJSON(parsed)
	case string(KindDelete):
		return marshalJSON(parsed), "null"
	case string(KindUpdate):
		return updateSides(parsed)
	default:
		return "null", marshalJSON(parsed)
	}
}

func marshalJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}
	return string(b)
}

func updateSides(parsed any) (string, string) {
	fields, ok := parsed.(map[string]any)
	if !ok {
		return "null", marshalJSON(parsed)
	}
	if isBeforeAfter(fields) {
		return marshalJSON(fields["before"]), marshalJSON(fields["after"])
	}
	left := make(map[string]any, len(fields))
	right := make(map[string]any, len(fields))
	for key, child := range fields {
		pair, ok := child.(map[string]any)
		if !ok || !isFromTo(pair) {
			return "null", marshalJSON(parsed)
		}
		left[key] = pair["from"]
		right[key] = pair["to"]
	}
	return marshalJSON(left), marshalJSON(right)
}

func isBeforeAfter(fields map[string]any) bool {
	if len(fields) == 0 {
		return false
	}
	hasNonFromTo := false
	for key, val := range fields {
		if key != "before" && key != "after" {
			return false
		}
		if !isFromToValue(val) {
			hasNonFromTo = true
		}
	}
	return hasNonFromTo
}

func isFromToValue(val any) bool {
	fields, ok := val.(map[string]any)
	return ok && isFromTo(fields)
}

func isFromTo(fields map[string]any) bool {
	if len(fields) == 0 {
		return false
	}
	for key := range fields {
		if key != "from" && key != "to" {
			return false
		}
	}
	return true
}

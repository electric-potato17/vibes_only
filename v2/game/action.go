package game

// PayloadInt safely extracts an integer from an event payload (which JSON-
// unmarshals into map[string]any as float64). Returns def if the key is
// missing or not a number.
// PayloadString safely extracts a string from an event payload.
// Returns empty string if the key is missing or not a string.
func PayloadString(payload interface{}, key string) string {
	m, ok := payload.(map[string]any)
	if !ok {
		return ""
	}
	v, ok := m[key]
	if !ok {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}

// PayloadInt safely extracts an integer from an event payload (which JSON-
// unmarshals into map[string]any as float64). Returns def if the key is
// missing or not a number.
func PayloadInt(payload interface{}, key string, def int) int {
	m, ok := payload.(map[string]any)
	if !ok {
		return def
	}
	v, ok := m[key]
	if !ok {
		return def
	}
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return def
}
package misc

import "strings"

func MetadataString(metadata map[string]any, key string) string {
	switch v := metadata[key].(type) {
	case string:
		return strings.TrimSpace(v)
	case []byte:
		return strings.TrimSpace(string(v))
	default:
		return ""
	}
}

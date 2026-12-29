package sdk

import (
	"encoding/json"
	"strings"
)

// MarshalJSON encodes v as indented JSON with a trailing newline.
// Panics if marshaling fails — only use with structs whose fields are
// known-safe types (string, int, bool, slices/maps thereof).
func MarshalJSON(v any) []byte {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		panic("sdk.MarshalJSON: " + err.Error())
	}
	return append(data, '\n')
}

// DisplayJSON encodes v as indented JSON to show to the user. Unlike MarshalJSON it keeps
// &, < and >, which the user may copy. v must hold only types that always encode.
func DisplayJSON(v any) string {
	var text strings.Builder
	encoder := json.NewEncoder(&text)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(v)
	return strings.TrimSuffix(text.String(), "\n")
}

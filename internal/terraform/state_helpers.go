package terraform

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// ParseStateResources recursively extracts resources from a state module.
func ParseStateResources(module *tfjson.StateModule) []Resource {
	if module == nil {
		return []Resource{}
	}

	resources := make([]Resource, 0)

	for _, r := range module.Resources {
		resources = append(resources, Resource{
			Address:      r.Address,
			Type:         r.Type,
			Name:         r.Name,
			Module:       ExtractModule(r.Address),
			ProviderName: r.ProviderName,
			Tainted:      r.Tainted,
			Deposed:      r.DeposedKey,
			Values:       searchableValues(nil, "", r.AttributeValues, sensitiveMask(r.SensitiveValues)),
		})
	}

	for _, child := range module.ChildModules {
		resources = append(resources, ParseStateResources(child)...)
	}

	return resources
}

// searchableValues appends the strings inside value, with their paths, to found. It
// leaves out what mask marks. Where the shape of mask does not fit value, a mark in it
// could be for any part, so it leaves out all of value.
func searchableValues(found []sdk.ResourceValue, path string, value, mask any) []sdk.ResourceValue {
	switch value := value.(type) {
	case string:
		if value != "" && !markedValue(mask) {
			found = append(found, sdk.ResourceValue{Path: path, Folded: strings.ToLower(value)})
		}
	case map[string]any:
		marks, fits := mask.(map[string]any)
		if !fits && markedValue(mask) {
			return found
		}
		for _, key := range slices.Sorted(maps.Keys(value)) {
			child := key
			if path != "" {
				child = path + "." + key
			}
			found = searchableValues(found, child, value[key], marks[key])
		}
	case []any:
		marks, _ := mask.([]any)
		if len(marks) != len(value) {
			if markedValue(mask) {
				return found
			}
			marks = make([]any, len(value))
		}
		for i, element := range value {
			found = searchableValues(found, fmt.Sprintf("%s[%d]", path, i), element, marks[i])
		}
	}
	return found
}

// ShowResourceJSON renders a single resource from parsed state as indented,
// sensitive-redacted JSON; reveal names the one sensitive attribute that keeps its
// value. Both Service adapters route Show through this one function so the exec
// path and the recorded-command (macro) path can never diverge — previously each
// hand-rolled the display struct and the macro copy silently dropped the Tainted
// field (#46).
func ShowResourceJSON(state *tfjson.State, key sdk.InstanceKey, reveal string) (sdk.ResourceDetail, error) {
	if state == nil || state.Values == nil {
		return sdk.ResourceDetail{}, fmt.Errorf("no state available")
	}

	resource := FindResourceInState(state.Values.RootModule, key)
	if resource == nil {
		return sdk.ResourceDetail{}, fmt.Errorf("resource %q not found in state", key.Address)
	}

	mask := sensitiveMask(resource.SensitiveValues)
	var sensitive []string
	for name := range resource.AttributeValues {
		if maskMarked(mask, name) {
			sensitive = append(sensitive, name)
		}
	}
	slices.Sort(sensitive)

	redacted := RedactSensitiveValues(resource.AttributeValues, mask)
	if reveal != "" && slices.Contains(sensitive, reveal) {
		redacted[reveal] = resource.AttributeValues[reveal]
	}

	display := struct {
		Address      string                 `json:"address"`
		Type         string                 `json:"type"`
		Name         string                 `json:"name"`
		ProviderName string                 `json:"provider_name"`
		Tainted      bool                   `json:"tainted,omitempty"`
		Values       map[string]interface{} `json:"values"`
	}{
		Address:      resource.Address,
		Type:         resource.Type,
		Name:         resource.Name,
		ProviderName: resource.ProviderName,
		Tainted:      resource.Tainted,
		Values:       redacted,
	}

	var text strings.Builder
	encoder := json.NewEncoder(&text)
	encoder.SetEscapeHTML(false) // users copy revealed values
	encoder.SetIndent("", "  ")
	// Encode cannot fail here: the struct holds only strings and a
	// map[string]interface{} produced by json.Unmarshal (JSON-safe types).
	_ = encoder.Encode(display)
	return sdk.ResourceDetail{Text: strings.TrimSuffix(text.String(), "\n"), Sensitive: sensitive}, nil
}

// FindResourceInState searches for the object of key in the state module tree.
func FindResourceInState(module *tfjson.StateModule, key sdk.InstanceKey) *tfjson.StateResource {
	if module == nil {
		return nil
	}

	for _, r := range module.Resources {
		if r.Address == key.Address && r.DeposedKey == key.Deposed {
			return r
		}
	}

	for _, child := range module.ChildModules {
		if r := FindResourceInState(child, key); r != nil {
			return r
		}
	}

	return nil
}

// sensitiveMask decodes terraform's mask. One it cannot read marks every value, so
// that a secret is never shown.
func sensitiveMask(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	var mask any
	if err := json.Unmarshal(raw, &mask); err != nil {
		return true
	}
	switch mask.(type) {
	case bool, map[string]any:
		if readableMask(mask) {
			return mask
		}
	}
	return true
}

func readableMask(mask any) bool {
	switch value := mask.(type) {
	case nil, bool:
		return true
	case map[string]any:
		for _, child := range value {
			if !readableMask(child) {
				return false
			}
		}
		return true
	case []any:
		for _, child := range value {
			if !readableMask(child) {
				return false
			}
		}
		return true
	}
	return false
}

// RedactSensitiveValues replaces sensitive attribute values with "(sensitive)".
func RedactSensitiveValues(values map[string]interface{}, mask interface{}) map[string]interface{} {
	if values == nil {
		return nil
	}
	result := make(map[string]interface{}, len(values))
	for k, v := range values {
		if maskMarked(mask, k) {
			result[k] = "(sensitive)"
		} else {
			result[k] = v
		}
	}
	return result
}

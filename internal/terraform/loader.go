package terraform

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// LoadPlan parses terraform plan JSON (output of `terraform show -json <planfile>`)
// and returns a PlanSummary with phantom detection applied.
func LoadPlan(data []byte) (*PlanSummary, error) {
	var doc map[string]any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&doc); err != nil {
		return nil, fmt.Errorf("parsing plan JSON: %w (hint: use `terraform show -json <planfile>` to convert binary plans)", err)
	}

	if decoder.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("parsing plan JSON: expected one JSON document")
	}

	evidence := policyEvidence(data, doc)

	plan, err := decodeDisplayPlan(data, doc)
	if err != nil {
		return nil, fmt.Errorf("parsing plan JSON: %w (hint: use `terraform show -json <planfile>` to convert binary plans)", err)
	}

	summary := ParsePlan(plan)
	summary.PolicyEvidence = evidence
	// Any plan can report drift, but only a refresh-only one records it. Such a plan has no
	// resource_changes, and neither has a normal plan that covers no resource: that one is
	// often not applyable, and otherwise looks the same.
	_, planned := doc["resource_changes"]
	if !planned && doc["applyable"] != false {
		summary.Drift = parseDrift(plan.ResourceDrift)
	}
	// tfjson.Plan has no field for it.
	summary.Errored, _ = doc["errored"].(bool)

	DetectPhantomChanges(summary.Changes)

	return summary, nil
}

// LoadRunPlan is LoadPlan for a plan that tfui ran in the given mode. The mode, unlike
// the document, tells whether the plan is refresh-only, and only such a plan has Drift.
func LoadRunPlan(data []byte, mode sdk.RefreshMode) (*PlanSummary, error) {
	summary, err := LoadPlan(data)
	if err != nil {
		return nil, err
	}
	if mode != sdk.RefreshOnly {
		summary.Drift = nil
	}
	return summary, nil
}

// decodeDisplayPlan decodes the original bytes. Policy-only metadata that
// tfjson rejects must not prevent reviewing otherwise usable display changes,
// so a failed decode is retried on doc with that metadata removed; its original
// form is validated separately by policyEvidence. doc is modified by the retry.
func decodeDisplayPlan(data []byte, doc map[string]any) (*tfjson.Plan, error) {
	var plan tfjson.Plan
	if err := json.Unmarshal(data, &plan); err == nil {
		return &plan, nil
	}

	resources, _ := doc["resource_changes"].([]any)
	for _, value := range resources {
		resource, _ := value.(map[string]any)
		change, _ := resource["change"].(map[string]any)
		delete(change, "replace_paths")
		delete(change, "importing")
	}
	delete(doc, "deferred_changes")
	strippedData, _ := json.Marshal(doc) // Decoder output contains only JSON values.
	plan = tfjson.Plan{}
	if err := json.Unmarshal(strippedData, &plan); err != nil {
		return nil, err
	}
	return &plan, nil
}

// LoadState parses terraform state and returns resources and the parsed state.
// Supports two formats:
//   - Show JSON (output of `terraform show -json`): {"format_version": "1.0", "values": {...}}
//   - Raw tfstate (output of `terraform state pull`): {"version": 4, "resources": [...]}
func LoadState(data []byte) ([]sdk.Resource, *tfjson.State, error) {
	if isShowJSON(data) {
		return parseShowState(data)
	}
	return parseRawState(data)
}

func isShowJSON(data []byte) bool {
	var probe struct {
		FormatVersion string `json:"format_version"`
	}
	_ = json.Unmarshal(data, &probe)
	return probe.FormatVersion != ""
}

func parseShowState(data []byte) ([]sdk.Resource, *tfjson.State, error) {
	var state tfjson.State
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, nil, fmt.Errorf("parsing state JSON: %w", err)
	}

	if state.Values == nil {
		return []sdk.Resource{}, &state, nil
	}

	resources := ParseStateResources(state.Values.RootModule)
	return resources, &state, nil
}

type rawState struct {
	Version   int           `json:"version"`
	Resources []rawResource `json:"resources"`
}

type rawResource struct {
	Module    string        `json:"module"`
	Mode      string        `json:"mode"`
	Type      string        `json:"type"`
	Name      string        `json:"name"`
	Provider  string        `json:"provider"`
	Instances []rawInstance `json:"instances"`
}

type rawInstance struct {
	Deposed        string                 `json:"deposed"`
	IndexKey       interface{}            `json:"index_key"`
	Attributes     map[string]interface{} `json:"attributes"`
	SensitiveAttrs json.RawMessage        `json:"sensitive_attributes"`
}

func parseRawState(data []byte) ([]sdk.Resource, *tfjson.State, error) {
	var raw rawState
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, nil, fmt.Errorf("parsing state: %w", err)
	}

	if raw.Version == 0 {
		return nil, nil, fmt.Errorf("parsing state: not a valid terraform state file (no version field)")
	}

	stateResources := make([]*tfjson.StateResource, 0)

	for _, r := range raw.Resources {
		if r.Mode == "data" {
			continue
		}

		for _, inst := range r.Instances {
			address := buildAddress(r.Module, r.Type, r.Name, inst.IndexKey)
			providerName := cleanProvider(r.Provider)

			stateResources = append(stateResources, &tfjson.StateResource{
				Address:         address,
				DeposedKey:      inst.Deposed,
				Type:            r.Type,
				Name:            r.Name,
				ProviderName:    providerName,
				AttributeValues: inst.Attributes,
				SensitiveValues: rawSensitiveMask(inst.SensitiveAttrs, inst.Attributes),
			})
		}
	}

	state := &tfjson.State{
		FormatVersion: "1.0",
		Values: &tfjson.StateValues{
			RootModule: &tfjson.StateModule{
				Resources: stateResources,
			},
		},
	}

	return ParseStateResources(state.Values.RootModule), state, nil
}

// rawPathStep is a step of a path in a state file. Value is the name of an attribute, or
// for an index a key with its type.
type rawPathStep struct {
	Type  string          `json:"type"`
	Value json.RawMessage `json:"value"`
}

// rawSensitiveMask converts the paths a state file marks sensitive to the mask of
// `terraform show -json`. A path that does not surely lead to a part of attributes marks
// the whole attribute, and one without an attribute marks every value, so that a secret
// is never shown.
func rawSensitiveMask(paths json.RawMessage, attributes map[string]any) json.RawMessage {
	if len(paths) == 0 {
		return nil
	}
	everything := json.RawMessage("true")
	var parsed [][]rawPathStep
	if err := json.Unmarshal(paths, &parsed); err != nil {
		return everything
	}
	marks := make(map[string]any, len(parsed))
	for _, path := range parsed {
		if len(path) == 0 {
			return everything
		}
		name, ok := path[0].attribute()
		if !ok {
			return everything
		}
		mask, ok := markPath(marks[name], attributes[name], path[1:])
		if !ok {
			mask = true
		}
		marks[name] = mask
	}
	mask, _ := json.Marshal(marks) // A map of booleans, maps and lists of them always marshals.
	return mask
}

// markPath adds the mark at the end of path to mask, the mask of value so far. It reports
// false when path does not surely fit value.
func markPath(mask, value any, path []rawPathStep) (any, bool) {
	if len(path) == 0 || mask == true {
		return true, true
	}
	switch value := value.(type) {
	case map[string]any:
		key, ok := path[0].key()
		child, found := value[key]
		if !ok || !found || maybeDynamic(value) {
			return nil, false
		}
		marks, _ := mask.(map[string]any)
		if marks == nil {
			marks = map[string]any{}
		}
		marks[key], ok = markPath(marks[key], child, path[1:])
		return marks, ok
	case []any:
		i, ok := path[0].position()
		if !ok || i < 0 || i >= len(value) {
			return nil, false
		}
		marks, _ := mask.([]any)
		if marks == nil {
			marks = make([]any, len(value))
		}
		marks[i], ok = markPath(marks[i], value[i], path[1:])
		return marks, ok
	}
	return nil, false
}

// maybeDynamic reports whether object can be how a state file holds a value of a dynamic
// type: next to its type, one level deeper than the paths say.
func maybeDynamic(object map[string]any) bool {
	_, hasValue := object["value"]
	_, hasType := object["type"]
	return len(object) == 2 && hasValue && hasType
}

// attribute returns the name in a step to an attribute.
func (s rawPathStep) attribute() (string, bool) {
	if s.Type != "get_attr" {
		return "", false
	}
	return rawString(s.Value)
}

// key returns the name of an attribute or the key of a map.
func (s rawPathStep) key() (string, bool) {
	if index, ok := s.index("string"); ok {
		return rawString(index)
	}
	return s.attribute()
}

// position returns the place in a list. A set has no such steps: the step to its element
// holds the element.
func (s rawPathStep) position() (int, bool) {
	index, ok := s.index("number")
	if !ok {
		return 0, false
	}
	i, err := strconv.Atoi(string(index)) // refuses a fraction, which float64 can round away
	return i, err == nil
}

// index returns the key in an index step, if it has the wanted type.
func (s rawPathStep) index(want string) (json.RawMessage, bool) {
	var key struct {
		Value json.RawMessage `json:"value"`
		Type  json.RawMessage `json:"type"`
	}
	if s.Type != "index" || json.Unmarshal(s.Value, &key) != nil {
		return nil, false
	}
	kind, ok := rawString(key.Type)
	return key.Value, ok && kind == want
}

func rawString(raw json.RawMessage) (string, bool) {
	var text *string
	if json.Unmarshal(raw, &text) != nil || text == nil {
		return "", false
	}
	return *text, true
}

func buildAddress(module, resourceType, name string, indexKey interface{}) string {
	var addr string
	if module != "" {
		addr = module + "." + resourceType + "." + name
	} else {
		addr = resourceType + "." + name
	}

	if indexKey != nil {
		switch k := indexKey.(type) {
		case float64:
			addr = fmt.Sprintf("%s[%d]", addr, int(k))
		case string:
			addr = fmt.Sprintf(`%s["%s"]`, addr, k)
		}
	}

	return addr
}

func cleanProvider(provider string) string {
	p := strings.TrimPrefix(provider, `provider["`)
	p = strings.TrimSuffix(p, `"]`)
	return p
}

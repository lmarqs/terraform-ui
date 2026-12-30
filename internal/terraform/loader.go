package terraform

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/hashicorp/hcl/v2/hclwrite"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/zclconf/go-cty/cty"
)

// LoadPlan parses terraform plan JSON (output of `terraform show -json <planfile>`)
// and returns a PlanSummary with phantom detection applied. Only the plan itself can say
// that it is a refresh-only one.
func LoadPlan(data []byte) (*PlanSummary, error) {
	return loadPlan(data, looksRefreshOnly)
}

// LoadPlanOfRun is LoadPlan for a plan that terraform made with the typed flags, those
// after -- included. They say what kind it is, because terraform writes the same JSON for
// some plans of two kinds.
func LoadPlanOfRun(data []byte, typed sdk.TypedFlags) (*PlanSummary, error) {
	summary, err := loadPlan(data, func(map[string]any) bool { return typed.TurnedOn("refresh-only") })
	if err != nil {
		return nil, err
	}
	summary.Destroy = typed.TurnedOn("destroy")
	return summary, nil
}

func loadPlan(data []byte, isRefreshOnly func(doc map[string]any) bool) (*PlanSummary, error) {
	var doc map[string]any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&doc); err != nil {
		return nil, fmt.Errorf("parsing plan JSON: %w (hint: use `terraform show -json <planfile>` to convert binary plans)", err)
	}

	if decoder.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("parsing plan JSON: expected one JSON document")
	}

	refreshOnly := isRefreshOnly(doc)
	evidence := policyEvidence(data, doc, refreshOnly)

	plan, err := decodeDisplayPlan(data, doc)
	if err != nil {
		return nil, fmt.Errorf("parsing plan JSON: %w (hint: use `terraform show -json <planfile>` to convert binary plans)", err)
	}

	summary := ParsePlan(plan)
	summary.JSON, summary.PolicyEvidence = data, evidence
	// tfjson.Plan has no field for it.
	summary.Errored, _ = doc["errored"].(bool)
	if refreshOnly {
		summary.RefreshOnly, summary.Changes = true, parseDrift(plan.ResourceDrift)
	}

	DetectPhantomChanges(summary.Changes)

	return summary, nil
}

// looksRefreshOnly reports whether doc reads as a refresh-only plan that records drift. Any
// plan can have drift, but terraform leaves resource_changes out of a refresh-only one.
// It does so too in a normal plan that covers no resource: that one has nothing to apply,
// unless an output changes, and then nothing tells the two apart.
func looksRefreshOnly(doc map[string]any) bool {
	changes, _ := doc["resource_changes"].([]any)
	drift, _ := doc["resource_drift"].([]any)
	return len(changes) == 0 && len(drift) > 0 && doc["applyable"] != false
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
	state.UseJSONNumber(true)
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
	Deposed        string                     `json:"deposed"`
	Status         string                     `json:"status"`
	IndexKey       interface{}                `json:"index_key"`
	Attributes     map[string]json.RawMessage `json:"attributes"`
	SensitiveAttrs json.RawMessage            `json:"sensitive_attributes"`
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
		for _, inst := range r.Instances {
			address := buildAddress(r.Module, r.Mode, r.Type, r.Name, inst.IndexKey)
			providerName := cleanProvider(r.Provider)
			attributes := make(map[string]any, len(inst.Attributes))
			for name, value := range inst.Attributes {
				attributes[name] = rawValue(value)
			}

			stateResources = append(stateResources, &tfjson.StateResource{
				Address:         address,
				DeposedKey:      inst.Deposed,
				Type:            r.Type,
				Name:            r.Name,
				ProviderName:    providerName,
				Tainted:         inst.Status == "tainted",
				AttributeValues: attributes,
				SensitiveValues: rawSensitiveMask(inst.SensitiveAttrs, attributes),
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

// rawValue decodes a value of a state file, which is valid JSON, with its numbers as they
// are written. A value of a dynamic type stands there as {"value": ..., "type": ...}, and
// comes back without its type. Terraform sorts the keys of every other object, so an
// object of the user with these two has its type first.
func rawValue(raw json.RawMessage) any {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	return nextRawValue(decoder)
}

func nextRawValue(decoder *json.Decoder) any {
	token, _ := decoder.Token()
	switch token {
	case json.Delim('['):
		list := []any{}
		for decoder.More() {
			list = append(list, nextRawValue(decoder))
		}
		_, _ = decoder.Token() // the closing bracket
		return list
	case json.Delim('{'):
		object := map[string]any{}
		var keys []string
		for decoder.More() {
			token, _ := decoder.Token()
			key, _ := token.(string)
			keys = append(keys, key)
			object[key] = nextRawValue(decoder)
		}
		_, _ = decoder.Token() // the closing brace
		if slices.Equal(keys, []string{"value", "type"}) {
			return object["value"]
		}
		return object
	}
	return token
}

// rawPathStep is a step of a path in a state file. Value is the name of an attribute, or
// for an index a key with its type.
type rawPathStep struct {
	Type  string          `json:"type"`
	Value json.RawMessage `json:"value"`
}

// rawSensitiveMask converts the paths a state file marks sensitive to the mask of
// `terraform show -json`. A path that does not surely lead to a part of attributes marks
// the whole attribute, and one that starts at no attribute of the resource marks every
// value, so that a secret is never shown.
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
		name, _ := path[0].attribute()
		value, ok := attributes[name]
		if !ok {
			return everything
		}
		mask, ok := markPath(marks[name], value, path[1:])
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

// maybeDynamic reports whether object can still be a value of a dynamic type next to its
// type, one level deeper than the paths say: a tool that sorts the keys of a state file
// hides it from rawValue.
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

func buildAddress(module, mode, resourceType, name string, indexKey interface{}) string {
	addr := resourceType + "." + name
	if mode == "data" {
		addr = "data." + addr
	}
	if module != "" {
		addr = module + "." + addr
	}

	if indexKey != nil {
		switch k := indexKey.(type) {
		case float64:
			addr = fmt.Sprintf("%s[%d]", addr, int(k))
		case string:
			addr = fmt.Sprintf("%s[%s]", addr, hclwrite.TokensForValue(cty.StringVal(k)).Bytes())
		}
	}

	return addr
}

// cleanProvider returns the source address in the address of a provider configuration,
// such as module.m.provider["registry.terraform.io/hashicorp/local"].alias.
func cleanProvider(provider string) string {
	_, source, found := strings.Cut(provider, `provider["`)
	if !found {
		return provider
	}
	source, _, _ = strings.Cut(source, `"]`)
	return source
}

package terraform

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// ParsePlan converts a tfjson.Plan into a PlanSummary.
func ParsePlan(plan *tfjson.Plan) *PlanSummary {
	summary := &PlanSummary{
		Changes: make([]PlanChange, 0),
	}

	if plan == nil {
		return summary
	}

	for _, rc := range plan.ResourceChanges {
		action := resourceAction(rc)
		switch action {
		case ActionNoOp:
			continue
		case ActionRead:
			summary.ToRead++
			continue
		case ActionCreate:
			summary.ToCreate++
		case ActionUpdate:
			summary.ToUpdate++
		case ActionDelete:
			summary.ToDelete++
		case ActionDeleteThenCreate, ActionCreateThenDelete:
			summary.ToCreate++
			summary.ToDelete++
		case ActionForget:
			summary.ToForget++
		case ActionMove:
			summary.ToMove++
		}
		if rc.Change.Importing != nil {
			summary.ToImport++
		}
		summary.Changes = append(summary.Changes, planChange(rc, action))
	}
	summary.Outputs = parseOutputChanges(plan.OutputChanges)
	summary.Invocations = parseActionInvocations(plan.ActionInvocations)
	summary.Incomplete = plan.Complete != nil && !*plan.Complete

	return summary
}

// parseDrift lists what changed outside terraform.
func parseDrift(drift []*tfjson.ResourceChange) []PlanChange {
	var changes []PlanChange
	for _, rc := range drift {
		if action := resourceAction(rc); action != ActionNoOp {
			changes = append(changes, planChange(rc, action))
		}
	}
	return changes
}

// resourceAction is the action of rc, where a no-op that moves or imports the resource
// counts as that.
func resourceAction(rc *tfjson.ResourceChange) Action {
	if rc == nil || rc.Change == nil {
		return ActionNoOp
	}
	action := mapActions(rc.Change.Actions)
	switch {
	case action != ActionNoOp:
		return action
	case rc.PreviousAddress != "":
		return ActionMove
	case rc.Change.Importing != nil:
		return ActionImport
	}
	return ActionNoOp
}

func planChange(rc *tfjson.ResourceChange, action Action) PlanChange {
	change := PlanChange{
		Resource: Resource{
			Address:      rc.Address,
			Type:         rc.Type,
			Name:         rc.Name,
			Module:       ExtractModule(rc.Address),
			ProviderName: rc.ProviderName,
			Deposed:      rc.DeposedKey,
		},
		Action:          action,
		PreviousAddress: rc.PreviousAddress,
		ImportID:        importID(rc.Change.Importing),
	}
	// Terraform changes nothing in a forgotten object, and a diff to null would read as a destroy.
	if action != ActionForget {
		change.AttributeDiffs = parseAttributeDiffs(rc.Change)
	}
	return change
}

// importID is what a resource is imported from, as text to show.
func importID(importing *tfjson.Importing) string {
	switch {
	case importing == nil:
		return ""
	case importing.ID != "":
		return sdk.Printable(importing.ID)
	case importing.Identity != nil:
		return sdk.Printable(marshalValue(importing.Identity))
	}
	return "(known after apply)"
}

// parseOutputChanges lists the outputs that change, by name.
func parseOutputChanges(changes map[string]*tfjson.Change) []sdk.OutputChange {
	var outputs []sdk.OutputChange
	for name, change := range changes {
		if change == nil {
			continue
		}
		if action := mapActions(change.Actions); action != ActionNoOp {
			outputs = append(outputs, sdk.OutputChange{Name: name, Action: action})
		}
	}
	slices.SortFunc(outputs, func(a, b sdk.OutputChange) int { return strings.Compare(a.Name, b.Name) })
	return outputs
}

// Config values are left out: they may be sensitive.
func parseActionInvocations(invocations []*tfjson.ActionInvocation) []sdk.ActionInvocation {
	var actions []sdk.ActionInvocation
	for _, invocation := range invocations {
		if invocation == nil {
			continue
		}
		action := sdk.ActionInvocation{Address: invocation.Address}
		if trigger := invocation.LifecycleActionTrigger; trigger != nil {
			action.Trigger = trigger.ActionTriggerEvent + " of " + trigger.TriggeringResourceAddress
		}
		actions = append(actions, action)
	}
	return actions
}

// mapActions maps terraform's action list to the Action tfui models.
func mapActions(actions tfjson.Actions) Action {
	strs := make([]string, len(actions))
	for i, a := range actions {
		strs[i] = string(a)
	}
	return sdk.ActionFromStrings(strs)
}

func parseAttributeDiffs(change *tfjson.Change) []AttributeDiff {
	diffs := make([]AttributeDiff, 0)

	if change.Before == nil && change.After == nil {
		return diffs
	}

	beforeMap := jsonToMap(change.Before)
	afterMap := jsonToMap(change.After)

	keys := make(map[string]bool)
	for k := range beforeMap {
		keys[k] = true
	}
	for k := range afterMap {
		keys[k] = true
	}

	unknownMap := jsonToMap(change.AfterUnknown)
	for k := range unknownMap {
		keys[k] = true
	}
	sortedKeys := make([]string, 0, len(keys))
	for key := range keys {
		sortedKeys = append(sortedKeys, key)
	}
	sort.Strings(sortedKeys)
	for _, key := range sortedKeys {
		oldVal := marshalValue(beforeMap[key])
		newVal := marshalValue(afterMap[key])
		if markedValue(unknownMap[key]) {
			newVal = marshalWithUnknown(afterMap[key], unknownMap[key])
		}

		if oldVal == newVal {
			continue
		}

		sensitive := false
		if change.BeforeSensitive != nil || change.AfterSensitive != nil {
			sensitive = isKeySensitive(change.BeforeSensitive, key) ||
				isKeySensitive(change.AfterSensitive, key)
		}

		diffs = append(diffs, AttributeDiff{
			Key:       key,
			OldValue:  oldVal,
			NewValue:  newVal,
			Sensitive: sensitive,
			ForcesNew: attributeForcesNew(change.ReplacePaths, key),
		})
	}

	return diffs
}

func jsonToMap(v interface{}) map[string]interface{} {
	if v == nil {
		return make(map[string]interface{})
	}
	if m, ok := v.(map[string]interface{}); ok {
		return m
	}
	return make(map[string]interface{})
}

func marshalValue(v interface{}) string {
	if v == nil {
		return "null"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}

// unknownLeaf marks an unknown leaf until marshalling, after which its quoted form is
// replaced with the bare notation so it cannot be mistaken for a string value.
const unknownLeaf = "\x00known after apply\x00"

func marshalWithUnknown(value, unknown interface{}) string {
	return strings.ReplaceAll(marshalValue(withUnknownLeaves(value, unknown)), `"\u0000known after apply\u0000"`, "(known after apply)")
}

// withUnknownLeaves adds each unknown leaf of the after_unknown mask to the known after
// value: Terraform omits an unknown object key from after and nulls an unknown list element.
func withUnknownLeaves(value, unknown interface{}) interface{} {
	switch mask := unknown.(type) {
	case map[string]interface{}:
		object, _ := value.(map[string]interface{})
		filled := make(map[string]interface{}, len(object))
		for key, child := range object {
			filled[key] = child
		}
		for key, child := range mask {
			if markedValue(child) {
				filled[key] = withUnknownLeaves(object[key], child)
			}
		}
		return filled
	case []interface{}:
		list, _ := value.([]interface{})
		filled := make([]interface{}, max(len(list), len(mask)))
		copy(filled, list)
		for i, child := range mask {
			if markedValue(child) {
				filled[i] = withUnknownLeaves(filled[i], child)
			}
		}
		return filled
	}
	return unknownLeaf
}

func isKeySensitive(sensitive interface{}, key string) bool {
	return maskMarked(sensitive, key)
}

func maskMarked(mask interface{}, key string) bool {
	if mask == nil {
		return false
	}
	switch m := mask.(type) {
	case bool:
		return m
	case map[string]interface{}:
		return markedValue(m[key])
	}
	return false
}

func markedValue(mask interface{}) bool {
	switch value := mask.(type) {
	case bool:
		return value
	case map[string]interface{}:
		for _, child := range value {
			if markedValue(child) {
				return true
			}
		}
	case []interface{}:
		for _, child := range value {
			if markedValue(child) {
				return true
			}
		}
	}
	return false
}

func attributeForcesNew(paths []interface{}, key string) bool {
	for _, value := range paths {
		path, ok := value.([]interface{})
		if !ok {
			continue
		}
		if len(path) > 0 && path[0] == key {
			return true
		}
	}
	return false
}

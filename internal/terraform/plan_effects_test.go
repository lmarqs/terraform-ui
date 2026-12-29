package terraform

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func effectsResource(extra, change string) string {
	return `{"address":"terraform_data.web","mode":"managed","type":"terraform_data","name":"web","provider_name":"terraform.io/builtin/terraform",` + extra + `"change":` + change + `}`
}

func effectsPlan(resource string) string {
	return `{"format_version":"1.2","resource_changes":[` + resource + `]}`
}

func TestLoadPlan_GivenForgetMoveOrImport_ShouldListTheChange(t *testing.T) {
	const same = `"before":{"input":"a"},"after":{"input":"a"},"after_unknown":{}`
	const differs = `"before":{"input":"a"},"after":{"input":"b"},"after_unknown":{}`
	const moved = `"previous_address":"terraform_data.old",`
	type counts struct{ update, forget, move, imports int }
	tests := []struct {
		name     string
		resource string
		action   sdk.Action
		previous string
		importID string
		diffs    int
		counts   counts
	}{
		{
			name:     "forget has no attribute diffs",
			resource: effectsResource("", `{"actions":["forget"],"before":{"input":"a"},"after":null,"after_unknown":{}}`),
			action:   sdk.ActionForget,
			counts:   counts{forget: 1},
		},
		{
			name:     "pure move",
			resource: effectsResource(moved, `{"actions":["no-op"],`+same+`}`),
			action:   sdk.ActionMove,
			previous: "terraform_data.old",
			counts:   counts{move: 1},
		},
		{
			name:     "pure import by id",
			resource: effectsResource("", `{"actions":["no-op"],`+same+`,"importing":{"id":"abc-123"}}`),
			action:   sdk.ActionImport,
			importID: "abc-123",
			counts:   counts{imports: 1},
		},
		{
			name:     "pure import by identity",
			resource: effectsResource("", `{"actions":["no-op"],`+same+`,"importing":{"identity":{"region":"eu","name":"web"}}}`),
			action:   sdk.ActionImport,
			importID: `{"name":"web","region":"eu"}`,
			counts:   counts{imports: 1},
		},
		{
			name:     "identity with a character that does not print",
			resource: effectsResource("", `{"actions":["no-op"],`+same+`,"importing":{"identity":{"name":"a\u202eb"}}}`),
			action:   sdk.ActionImport,
			importID: `{"name":"a\u202eb"}`,
			counts:   counts{imports: 1},
		},
		{
			name:     "pure import with an unknown id",
			resource: effectsResource("", `{"actions":["no-op"],`+same+`,"importing":{"unknown":true}}`),
			action:   sdk.ActionImport,
			importID: "(known after apply)",
			counts:   counts{imports: 1},
		},
		{
			name:     "move wins over import",
			resource: effectsResource(moved, `{"actions":["no-op"],`+same+`,"importing":{"id":"abc-123"}}`),
			action:   sdk.ActionMove,
			previous: "terraform_data.old",
			importID: "abc-123",
			counts:   counts{move: 1},
		},
		{
			name:     "update that moves",
			resource: effectsResource(moved, `{"actions":["update"],`+differs+`}`),
			action:   sdk.ActionUpdate,
			previous: "terraform_data.old",
			diffs:    1,
			counts:   counts{update: 1},
		},
		{
			name:     "update that imports",
			resource: effectsResource("", `{"actions":["update"],`+differs+`,"importing":{"id":"abc-123"}}`),
			action:   sdk.ActionUpdate,
			importID: "abc-123",
			diffs:    1,
			counts:   counts{update: 1},
		},
		{
			name:     "update that moves and imports",
			resource: effectsResource(moved, `{"actions":["update"],`+differs+`,"importing":{"id":"abc-123"}}`),
			action:   sdk.ActionUpdate,
			previous: "terraform_data.old",
			importID: "abc-123",
			diffs:    1,
			counts:   counts{update: 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			summary, err := LoadPlan([]byte(effectsPlan(tt.resource)))
			if err != nil {
				t.Fatal(err)
			}
			if len(summary.Changes) != 1 {
				t.Fatalf("changes = %d, want 1", len(summary.Changes))
			}
			change := summary.Changes[0]
			if change.Action != tt.action || change.PreviousAddress != tt.previous || change.ImportID != tt.importID {
				t.Errorf("change = %q, previous %q, import %q; want %q, %q, %q",
					change.Action, change.PreviousAddress, change.ImportID, tt.action, tt.previous, tt.importID)
			}
			if len(change.AttributeDiffs) != tt.diffs {
				t.Errorf("diffs = %+v, want %d", change.AttributeDiffs, tt.diffs)
			}
			got := counts{summary.ToUpdate, summary.ToForget, summary.ToMove, summary.ToImport}
			if got != tt.counts {
				t.Errorf("counts = %+v, want %+v", got, tt.counts)
			}
		})
	}
}

func TestLoadPlan_GivenNothingThatChanges_ShouldBeEmpty(t *testing.T) {
	const same = `"before":{"input":"a"},"after":{"input":"a"},"after_unknown":{}`
	for name, source := range map[string]string{
		"null importing":           effectsPlan(effectsResource("", `{"actions":["no-op"],`+same+`,"importing":null}`)),
		"data read that moved":     effectsPlan(effectsResource(`"previous_address":"terraform_data.old",`, `{"actions":["read"],`+same+`}`)),
		"missing change object":    effectsPlan(`{"address":"terraform_data.web"}`),
		"null output":              `{"format_version":"1.2","output_changes":{"url":null}}`,
		"missing resource_changes": `{"format_version":"1.2"}`,
	} {
		t.Run(name, func(t *testing.T) {
			summary, err := LoadPlan([]byte(source))
			if err != nil {
				t.Fatal(err)
			}
			if !summary.Empty() {
				t.Errorf("summary = %+v, want no changes", summary)
			}
		})
	}
}

func TestLoadPlan_GivenUnreadableBytes_ShouldFailWithoutASummary(t *testing.T) {
	for name, source := range map[string]string{
		"truncated":          `{"format_version":"1.2","resource_changes":[`,
		"empty":              "",
		"unsupported format": `{"format_version":"2.0","resource_changes":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			if summary, err := LoadPlan([]byte(source)); err == nil || summary != nil {
				t.Errorf("LoadPlan() = %+v, %v; want no summary and an error", summary, err)
			}
		})
	}
}

func TestLoadPlan_GivenDataRead_ShouldOnlyCountIt(t *testing.T) {
	summary, err := LoadPlan([]byte(effectsPlan(effectsResource("", `{"actions":["read"],"before":null,"after":{},"after_unknown":{}}`))))
	if err != nil {
		t.Fatal(err)
	}
	if summary.ToRead != 1 || len(summary.Changes) != 0 {
		t.Errorf("ToRead = %d, changes = %+v; want 1 and none", summary.ToRead, summary.Changes)
	}
}

func TestLoadPlan_GivenOutputChanges_ShouldListThemByNameWithoutValues(t *testing.T) {
	output := func(action, before, after string, sensitive bool) string {
		return fmt.Sprintf(`{"actions":[%q],"before":%s,"after":%s,"after_unknown":false,"before_sensitive":%t,"after_sensitive":%t}`,
			action, before, after, sensitive, sensitive)
	}
	source := `{"format_version":"1.2","output_changes":{` +
		`"url":` + output("update", `"a"`, `"b"`, false) + `,` +
		`"token":` + output("create", `null`, `"hunter2"`, true) + `,` +
		`"legacy":` + output("delete", `"a"`, `null`, false) + `,` +
		`"same":` + output("no-op", `"a"`, `"a"`, false) + `,` +
		`"missing":null}}`

	summary, err := LoadPlan([]byte(source))
	if err != nil {
		t.Fatal(err)
	}

	want := []sdk.OutputChange{
		{Name: "legacy", Action: sdk.ActionDelete},
		{Name: "token", Action: sdk.ActionCreate},
		{Name: "url", Action: sdk.ActionUpdate},
	}
	if !reflect.DeepEqual(summary.Outputs, want) {
		t.Errorf("Outputs = %+v, want %+v", summary.Outputs, want)
	}
	if strings.Contains(fmt.Sprintf("%+v", summary.Outputs), "hunter2") {
		t.Errorf("Outputs = %+v, must not hold a value", summary.Outputs)
	}
	if len(summary.Changes) != 0 || summary.Empty() {
		t.Errorf("changes = %+v, Empty() = %v; want no changes in a non-empty plan", summary.Changes, summary.Empty())
	}
}

func TestLoadPlan_GivenTheCompleteField_ShouldMarkOnlyAFalseOneIncomplete(t *testing.T) {
	for _, tc := range []struct {
		name  string
		field string
		want  bool
	}{
		{"not complete", `"complete":false,`, true},
		{"complete", `"complete":true,`, false},
		{"absent before Terraform 1.8", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			summary, err := LoadPlan([]byte(`{"format_version":"1.2",` + tc.field + `"resource_changes":[]}`))
			if err != nil {
				t.Fatal(err)
			}

			if summary.Incomplete != tc.want {
				t.Errorf("Incomplete = %t, want %t", summary.Incomplete, tc.want)
			}
		})
	}
}

func TestLoadPlan_GivenActionInvocations_ShouldListThemInTerraformsOrderWithoutValues(t *testing.T) {
	lifecycle := func(address, event string) string {
		return fmt.Sprintf(`{"address":%q,"type":"local_command","config_values":{"command":"hunter2"},`+
			`"lifecycle_action_trigger":{"triggering_resource_address":"terraform_data.a","action_trigger_event":%q,"action_trigger_block_index":0,"actions_list_index":0}}`, address, event)
	}
	source := `{"format_version":"1.2","action_invocations":[` +
		lifecycle("action.local_command.hello", "BeforeCreate") + `,` +
		lifecycle("action.local_command.hello", "AfterCreate") + `,` +
		`null,` +
		lifecycle("action.local_command.bye", "BeforeCreate") + `,` +
		`{"address":"action.local_command.hello","config_values":{"command":"hunter2"},"invoke_action_trigger":{}}]}`

	summary, err := LoadPlan([]byte(source))
	if err != nil {
		t.Fatal(err)
	}

	want := []sdk.ActionInvocation{
		{Address: "action.local_command.hello", Trigger: "BeforeCreate of terraform_data.a"},
		{Address: "action.local_command.hello", Trigger: "AfterCreate of terraform_data.a"},
		{Address: "action.local_command.bye", Trigger: "BeforeCreate of terraform_data.a"},
		{Address: "action.local_command.hello"},
	}
	if !reflect.DeepEqual(summary.Invocations, want) {
		t.Errorf("Invocations = %+v, want %+v", summary.Invocations, want)
	}
	if len(summary.Changes) != 0 || summary.Empty() {
		t.Errorf("changes = %+v, Empty() = %v; want no changes in a non-empty plan", summary.Changes, summary.Empty())
	}
}

func TestLoadPlan_GivenTheErroredField_ShouldSayWhetherThePlanFailed(t *testing.T) {
	// tfjson rejects the string until the retry removes deferred_changes.
	const retried = `"deferred_changes":"unreadable",`
	tests := []struct {
		name   string
		fields string
		want   bool
	}{
		{name: "errored", fields: `"errored":true,"complete":false,`, want: true},
		{name: "not errored", fields: `"errored":false,"complete":false,`},
		{name: "absent", fields: ""},
		{name: "errored, decoded on the retry", fields: retried + `"errored":true,`, want: true},
		{name: "not errored, decoded on the retry", fields: retried + `"errored":false,`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			summary, err := LoadPlan([]byte(`{"format_version":"1.2",` + tt.fields + `"resource_changes":[]}`))
			if err != nil {
				t.Fatal(err)
			}
			if summary.Errored != tt.want {
				t.Errorf("Errored = %t, want %t", summary.Errored, tt.want)
			}
		})
	}
}

func TestLoadPlan_GivenARefreshOnlyPlan_ShouldListTheDrift(t *testing.T) {
	document, err := os.ReadFile("../../tests/fixtures/refresh-only-plan.json")
	if err != nil {
		t.Fatal(err)
	}

	summary, err := LoadPlan(document)
	if err != nil {
		t.Fatal(err)
	}

	if want := []sdk.DriftChange{{Address: "local_file.a", Action: sdk.ActionDelete}}; !reflect.DeepEqual(summary.Drift, want) {
		t.Errorf("Drift = %+v, want %+v", summary.Drift, want)
	}
	if len(summary.Changes) != 0 || summary.ToDelete != 0 || summary.Empty() {
		t.Errorf("changes = %+v, ToDelete = %d, Empty() = %v; want no changes in a non-empty plan", summary.Changes, summary.ToDelete, summary.Empty())
	}
}

func TestLoadPlan_GivenDriftBesideResourceChanges_ShouldNotListIt(t *testing.T) {
	drifted := effectsResource("", `{"actions":["delete"],"before":{"input":"a"},"after":null,"after_unknown":{}}`)
	for name, changes := range map[string]string{
		"a change": effectsResource("", `{"actions":["create"],"before":null,"after":{"input":"a"},"after_unknown":{}}`),
		"none":     "",
	} {
		summary, err := LoadPlan([]byte(`{"format_version":"1.2","resource_drift":[` + drifted + `],"resource_changes":[` + changes + `]}`))
		if err != nil {
			t.Fatal(err)
		}
		if len(summary.Drift) != 0 {
			t.Errorf("%s: Drift = %+v, want none in a normal plan", name, summary.Drift)
		}
	}
}

func TestLoadPlan_GivenDriftWithoutAnAction_ShouldListOnlyAMove(t *testing.T) {
	const same = `{"actions":["no-op"],"before":{"input":"a"},"after":{"input":"a"},"after_unknown":{}}`
	moved := effectsResource(`"previous_address":"terraform_data.old",`, same)

	summary, err := LoadPlan([]byte(`{"format_version":"1.2","resource_drift":[null,` + effectsResource("", same) + `,` + moved + `]}`))
	if err != nil {
		t.Fatal(err)
	}

	if want := []sdk.DriftChange{{Address: "terraform_data.web", Action: sdk.ActionMove}}; !reflect.DeepEqual(summary.Drift, want) {
		t.Errorf("Drift = %+v, want %+v", summary.Drift, want)
	}
}

// driftPlan is a document without resource_changes, which terraform omits from a
// refresh-only plan and from a normal plan that covers no resource.
func driftPlan(fields string) []byte {
	return []byte(`{"format_version":"1.2",` + fields + `"resource_drift":[` +
		effectsResource("", `{"actions":["delete"],"before":{"input":"a"},"after":null,"after_unknown":{}}`) + `]}`)
}

func TestLoadPlan_GivenDriftWithoutResourceChanges_ShouldListItUnlessThereIsNothingToApply(t *testing.T) {
	for name, tc := range map[string]struct {
		fields string
		want   int
	}{
		"applyable":     {`"applyable":true,`, 1},
		"not applyable": {`"applyable":false,`, 0},
		"unknown":       {"", 1},
	} {
		t.Run(name, func(t *testing.T) {
			summary, err := LoadPlan(driftPlan(tc.fields))
			if err != nil {
				t.Fatal(err)
			}
			if len(summary.Drift) != tc.want || summary.Empty() != (tc.want == 0) {
				t.Errorf("Drift = %+v, Empty() = %v; want %d entries", summary.Drift, summary.Empty(), tc.want)
			}
		})
	}
}

func TestLoadRunPlan_GivenDrift_ShouldListItOnlyForARefreshOnlyRun(t *testing.T) {
	for mode, want := range map[sdk.RefreshMode]int{sdk.RefreshOnly: 1, sdk.RefreshEnabled: 0, sdk.RefreshDisabled: 0, sdk.PlanOptions{}.Refresh: 0} {
		summary, err := LoadRunPlan(driftPlan(`"applyable":true,`), mode)
		if err != nil {
			t.Fatal(err)
		}
		if len(summary.Drift) != want {
			t.Errorf("mode %v: Drift = %+v, want %d entries", mode, summary.Drift, want)
		}
	}
}

func TestLoadRunPlan_GivenAnUnreadableDocument_ShouldFail(t *testing.T) {
	if summary, err := LoadRunPlan([]byte("{"), sdk.RefreshOnly); summary != nil || err == nil {
		t.Errorf("LoadRunPlan() = %+v, %v; want only an error", summary, err)
	}
}

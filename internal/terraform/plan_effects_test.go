package terraform

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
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
			counts:   counts{move: 1, imports: 1},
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
			counts:   counts{update: 1, imports: 1},
		},
		{
			name:     "update that moves and imports",
			resource: effectsResource(moved, `{"actions":["update"],`+differs+`,"importing":{"id":"abc-123"}}`),
			action:   sdk.ActionUpdate,
			previous: "terraform_data.old",
			importID: "abc-123",
			diffs:    1,
			counts:   counts{update: 1, imports: 1},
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

func TestLoadPlan_GivenDrift_ShouldListOnlyThatOfARefreshOnlyPlan(t *testing.T) {
	drift := `"resource_drift":[` +
		effectsResource("", `{"actions":["update"],"before":{"input":"plum"},"after":{"input":"pear"},"after_unknown":{}}`) + `,` +
		strings.ReplaceAll(effectsResource("", `{"actions":["delete"],"before":{"input":"plum"},"after":null,"after_unknown":{}}`), "web", "old") + `,` +
		strings.ReplaceAll(effectsResource("", `{"actions":["no-op"],"before":{},"after":{},"after_unknown":{}}`), "web", "same") + `]`
	created := `"resource_changes":[` + effectsResource("", `{"actions":["create"],"before":null,"after":{},"after_unknown":{}}`) + `],`
	recorded := []string{"update terraform_data.web", "delete terraform_data.old"}
	for name, tc := range map[string]struct {
		fields      string
		refreshOnly bool
		want        []string
	}{
		"refresh-only":                       {`"applyable":true,`, true, recorded},
		"refresh-only of an older terraform": {"", true, recorded},
		"normal":                             {`"applyable":true,` + created, false, []string{"create terraform_data.web"}},
		// Terraform writes no resource_changes for a resource that is gone from the configuration too.
		"normal without any resource": {`"applyable":false,`, false, nil},
	} {
		t.Run(name, func(t *testing.T) {
			summary, err := LoadPlan([]byte(`{"format_version":"1.2",` + tc.fields + drift + `}`))
			if err != nil {
				t.Fatal(err)
			}

			var got []string
			for _, change := range summary.Changes {
				got = append(got, string(change.Action)+" "+change.Resource.Address)
			}
			if !reflect.DeepEqual(got, tc.want) || summary.RefreshOnly != tc.refreshOnly {
				t.Errorf("changes = %q, RefreshOnly = %t; want %q, %t", got, summary.RefreshOnly, tc.want, tc.refreshOnly)
			}
			if tc.refreshOnly && summary.ToUpdate+summary.ToDelete != 0 {
				t.Errorf("the drift counts as %d to change and %d to destroy, want none", summary.ToUpdate, summary.ToDelete)
			}
		})
	}
}

// Terraform writes this document for a refresh-only plan, and for a normal one after the
// resource left the configuration too.
func TestLoadPlanOfRun_GivenAnAmbiguousDocument_ShouldTakeTheKindFromTheFlags(t *testing.T) {
	document := `{"format_version":"1.2","applyable":true,"resource_drift":[` +
		effectsResource("", `{"actions":["delete"],"before":{},"after":null,"after_unknown":{}}`) + `],` +
		`"output_changes":{"name":{"actions":["delete"],"before":"plum","after":null,"after_unknown":false}}}`
	drift, output := "terraform_data.web no_op", "output.name output_only"
	for name, tc := range map[string]struct {
		document string
		typed    sdk.TypedFlags
		marks    string
		changes  int
		evidence []string
	}{
		"normal":                    {document, nil, "", 0, []string{output}},
		"refresh-only off":          {document, sdk.TypedFlags{"-refresh-only=false"}, "", 0, []string{output}},
		"refresh-only":              {document, sdk.TypedFlags{"-refresh-only=true"}, " [refresh-only]", 1, []string{drift, output}},
		"refresh-only of an output": {strings.Replace(document, "resource_drift", "ignored", 1), sdk.TypedFlags{"-refresh-only=true"}, " [refresh-only]", 0, []string{output}},
		"destroy":                   {document, sdk.TypedFlags{"-destroy=true"}, " [destroy]", 0, []string{output}},
		"destroy off":               {document, sdk.TypedFlags{"-destroy=false"}, "", 0, []string{output}},
	} {
		t.Run(name, func(t *testing.T) {
			summary, err := LoadPlanOfRun([]byte(tc.document), tc.typed)
			if err != nil {
				t.Fatal(err)
			}

			if marks := ansi.Strip(summary.Marks(false)); marks != tc.marks || len(summary.Changes) != tc.changes {
				t.Errorf("marks = %q with %d changes, want %q with %d", marks, len(summary.Changes), tc.marks, tc.changes)
			}
			var evidence []string
			for _, row := range summary.PolicyEvidence.Resources {
				evidence = append(evidence, row.Address+" "+string(row.Exclusion))
			}
			if !reflect.DeepEqual(evidence, tc.evidence) {
				t.Errorf("evidence = %q, want %q", evidence, tc.evidence)
			}
		})
	}
}

func TestLoadPlan_GivenARefreshOnlyPlan_ShouldLeaveItsDriftOutOfTheRiskPolicy(t *testing.T) {
	summary, err := LoadPlan([]byte(`{"format_version":"1.2","resource_drift":[` +
		effectsResource("", `{"actions":["delete"],"before":{"input":"plum"},"after":null,"after_unknown":{}}`) + `]}`))
	if err != nil {
		t.Fatal(err)
	}

	want := []sdk.PolicyResourceEvidence{{Address: "terraform_data.web", Actions: []string{"delete"}, Exclusion: sdk.ExclusionNoOp}}
	if got := summary.PolicyEvidence; got.ErrorCode != "" || !reflect.DeepEqual(got.Resources, want) {
		t.Errorf("evidence = %+v, want %+v", got, want)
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
			if summary, err := LoadPlanOfRun([]byte(source), nil); err == nil || summary != nil {
				t.Errorf("LoadPlanOfRun() = %+v, %v; want no summary and an error", summary, err)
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

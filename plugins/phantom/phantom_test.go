package phantom

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

func TestPlugin_Lifecycle(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)

	if p.ID() != "phantom" {
		t.Errorf("ID() = %q, want %q", p.ID(), "phantom")
	}
	if p.Name() != "Phantom Changes" {
		t.Errorf("Name() = %q, want %q", p.Name(), "Phantom Changes")
	}
	if p.Description() == "" {
		t.Error("Description() should not be empty")
	}
	if err := p.Configure(map[string]interface{}{}); err != nil {
		t.Errorf("Configure() = %v, want nil", err)
	}
	if cmd := p.Init(&sdk.PluginDeps{Service: svc}); cmd != nil {
		t.Error("Init() should return nil cmd")
	}
	if p.Ready() {
		t.Error("Ready() should be false before analysis")
	}
}

func TestAnalyze_WhenNilSummary_ShouldSetDoneWithNoData(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)

	p.Analyze(nil)
	if p.status != sdk.StatusDone {
		t.Errorf("status = %v, want sdk.StatusDone", p.status)
	}
	if p.phantoms != nil {
		t.Error("phantoms = non-nil, want nil")
	}
	if p.total != 0 {
		t.Errorf("total = %d, want 0", p.total)
	}
	if p.real != 0 {
		t.Errorf("real = %d, want 0", p.real)
	}
	if !p.Ready() {
		t.Error("Ready() = false after Analyze(nil), want true")
	}
}

func TestAnalyze_WhenEmptyChanges_ShouldSetDoneWithNilPhantoms(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)

	p.Analyze(&sdk.PlanSummary{Changes: []sdk.PlanChange{}})
	if p.status != sdk.StatusDone {
		t.Errorf("status = %v, want sdk.StatusDone", p.status)
	}
	if p.phantoms != nil {
		t.Error("phantoms = non-nil after empty changes, want nil")
	}
}

func TestAnalyze_WhenPhantomChangesPresent_ShouldFilterAndExplain(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)

	summary := &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, IsPhantom: true, AttributeDiffs: []sdk.AttributeDiff{
				{Key: "tags.Name", OldValue: "old", NewValue: "old"},
			}},
			{Resource: sdk.Resource{Address: "b"}, IsPhantom: false},
			{Resource: sdk.Resource{Address: "c"}, IsPhantom: true, AttributeDiffs: []sdk.AttributeDiff{
				{Key: "policy_json", OldValue: "{}", NewValue: "{}"},
			}},
		},
	}

	p.Analyze(summary)

	if p.status != sdk.StatusDone {
		t.Errorf("status = %v, want sdk.StatusDone", p.status)
	}
	if p.PhantomCount() != 2 {
		t.Errorf("PhantomCount() = %d, want 2", p.PhantomCount())
	}
	if p.RealCount() != 1 {
		t.Errorf("RealCount() = %d, want 1", p.RealCount())
	}
	if p.TotalCount() != 3 {
		t.Errorf("TotalCount() = %d, want 3", p.TotalCount())
	}
	if p.selected != 0 {
		t.Errorf("selected = %d, want 0 after Analyze", p.selected)
	}
}

func TestAnalyze_WhenNoPhantoms_ShouldReturnZeroPhantomCount(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)

	summary := &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, IsPhantom: false},
			{Resource: sdk.Resource{Address: "b"}, IsPhantom: false},
		},
	}

	p.Analyze(summary)
	if p.PhantomCount() != 0 {
		t.Errorf("PhantomCount() = %d, want 0", p.PhantomCount())
	}
	if p.RealCount() != 2 {
		t.Errorf("RealCount() = %d, want 2", p.RealCount())
	}
}

func TestPlugin_WhenNew_ShouldHaveIdleStatus(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	if p.Status() != sdk.StatusIdle {
		t.Errorf("Status() = %v, want sdk.StatusIdle", p.Status())
	}
}

func TestSelected_WhenSet_ShouldReturnCurrentIndex(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.selected = 2
	if p.Selected() != 2 {
		t.Errorf("Selected() = %d, want 2", p.Selected())
	}
}

func TestUpdate_WhenJKPressed_ShouldNavigateUpAndDown(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.phantoms = []PhantomChange{
		{Change: sdk.PlanChange{Resource: sdk.Resource{Address: "a"}}},
		{Change: sdk.PlanChange{Resource: sdk.Resource{Address: "b"}}},
		{Change: sdk.PlanChange{Resource: sdk.Resource{Address: "c"}}},
	}

	// Move down with j
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if p.selected != 1 {
		t.Errorf("after j: selected = %d, want 1", p.selected)
	}

	// Move down again
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if p.selected != 2 {
		t.Errorf("after j,j: selected = %d, want 2", p.selected)
	}

	// Boundary
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if p.selected != 2 {
		t.Errorf("after j,j,j: selected = %d, want 2 (boundary)", p.selected)
	}

	// Move up with k
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
	if p.selected != 1 {
		t.Errorf("after k: selected = %d, want 1", p.selected)
	}

	// Move up to start
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
	if p.selected != 0 {
		t.Errorf("after k,k: selected = %d, want 0", p.selected)
	}

	// Boundary
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
	if p.selected != 0 {
		t.Errorf("after k,k,k: selected = %d, want 0 (boundary)", p.selected)
	}
}

func TestUpdate_WhenEnterOrIPressed_ShouldToggleExpand(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.phantoms = []PhantomChange{
		{Change: sdk.PlanChange{Resource: sdk.Resource{Address: "a"}}},
	}

	// Toggle with enter
	p.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !p.expanded[0] {
		t.Error("after enter: expanded[0] = false, want true")
	}

	// Toggle again
	p.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if p.expanded[0] {
		t.Error("after enter,enter: expanded[0] = true, want false")
	}

	// Toggle with i
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	if !p.expanded[0] {
		t.Error("after i: expanded[0] = false, want true")
	}
}

func TestUpdate_WhenUnknownMsg_ShouldReturnSelfWithNoCmd(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)

	type unknownMsg struct{}
	result, cmd := p.Update(unknownMsg{})
	if cmd != nil {
		t.Errorf("Update(unknownMsg) cmd = %v, want nil", cmd)
	}
	if result != p {
		t.Error("Update(unknownMsg) returned different plugin reference")
	}
}

func TestNavigation_WhenMoving_ShouldUpdateSelectionWithBounds(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.phantoms = []PhantomChange{{}, {}, {}}

	p.Move(ui.MoveDown)
	if p.selected != 1 {
		t.Errorf("MoveDown: selected = %d, want 1", p.selected)
	}
	p.Move(ui.MoveDown)
	if p.selected != 2 {
		t.Errorf("MoveDown: selected = %d, want 2", p.selected)
	}
	p.Move(ui.MoveDown)
	if p.selected != 2 {
		t.Errorf("MoveDown boundary: selected = %d, want 2", p.selected)
	}
	p.Move(ui.MoveUp)
	if p.selected != 1 {
		t.Errorf("MoveUp: selected = %d, want 1", p.selected)
	}
	p.selected = 0
	p.Move(ui.MoveUp)
	if p.selected != 0 {
		t.Errorf("MoveUp boundary: selected = %d, want 0", p.selected)
	}
}

func TestNavigation_WhenEmptyPhantoms_ShouldNotMoveSelection(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.phantoms = []PhantomChange{}

	p.Move(ui.MoveDown)
	if p.selected != 0 {
		t.Errorf("MoveDown empty: selected = %d, want 0", p.selected)
	}
}

func TestToggleExpand_WhenCalled_ShouldFlipExpandedState(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.selected = 1

	p.ToggleExpand()
	if !p.expanded[1] {
		t.Error("ToggleExpand: expanded[1] = false, want true")
	}
	p.ToggleExpand()
	if p.expanded[1] {
		t.Error("ToggleExpand: expanded[1] = true, want false")
	}
}

func TestView_WhenIdle_ShouldShowWaitingMessage(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusIdle

	view := p.View(80, 24)
	if !strings.Contains(view, "plan") || !strings.Contains(view, "phantom") {
		t.Errorf("view should indicate waiting for plan to detect phantoms, got %q", view)
	}
}

func TestView_WhenDoneWithNoPhantoms_ShouldShowCleanMessage(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusDone
	p.phantoms = []PhantomChange{}
	p.total = 5

	view := p.View(80, 24)
	if !strings.Contains(view, "No phantom changes detected") {
		t.Errorf("view should indicate no phantom changes detected, got %q", view)
	}
	if !strings.Contains(view, "5") {
		t.Errorf("view should show total changes count '5', got %q", view)
	}
}

func TestView_WhenDoneWithPhantoms_ShouldRenderPhantomList(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusDone
	p.total = 3
	p.real = 1
	p.phantoms = []PhantomChange{
		{
			Change:      sdk.PlanChange{Resource: sdk.Resource{Address: "aws_s3_bucket.data"}},
			Explanation: "JSON field reordering",
			Attributes: []sdk.AttributeDiff{
				{Key: "policy", OldValue: "{}", NewValue: "{}"},
				{Key: "secret", OldValue: "x", NewValue: "y", Sensitive: true},
			},
		},
		{
			Change:      sdk.PlanChange{Resource: sdk.Resource{Address: "aws_iam_role.admin"}},
			Explanation: "tag ordering",
			Attributes:  []sdk.AttributeDiff{},
		},
	}

	view := p.View(80, 24)
	if !strings.Contains(view, "aws_s3_bucket.data") {
		t.Errorf("view should contain phantom resource 'aws_s3_bucket.data', got %q", view)
	}
	if !strings.Contains(view, "aws_iam_role.admin") {
		t.Errorf("view should contain phantom resource 'aws_iam_role.admin', got %q", view)
	}
	if !strings.Contains(view, "2") && !strings.Contains(view, "phantom change") {
		t.Errorf("view should show phantom change count, got %q", view)
	}
}

func TestView_WhenPhantomExpanded_ShouldShowAttributeDiffs(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusDone
	p.total = 2
	p.real = 1
	p.phantoms = []PhantomChange{
		{
			Change:      sdk.PlanChange{Resource: sdk.Resource{Address: "aws_s3_bucket.data"}},
			Explanation: "JSON field reordering",
			Attributes: []sdk.AttributeDiff{
				{Key: "policy", OldValue: "{\"a\":1}", NewValue: "{\"a\":1}"},
				{Key: "secret", OldValue: "x", NewValue: "y", Sensitive: true},
			},
		},
	}
	p.expanded = map[int]bool{0: true}

	view := p.View(80, 24)
	if !strings.Contains(view, "aws_s3_bucket.data") {
		t.Errorf("expanded view should show resource address, got %q", view)
	}
	if !strings.Contains(view, "Reason") {
		t.Errorf("expanded view should show explanation with 'Reason:', got %q", view)
	}
	if !strings.Contains(view, "policy") {
		t.Errorf("expanded view should show attribute key 'policy', got %q", view)
	}
	if !strings.Contains(view, "sensitive") {
		t.Errorf("expanded view should show '(sensitive)' for redacted attr, got %q", view)
	}
}

func TestView_WhenInvalidStatus_ShouldReturnEmptyString(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.Status(99)

	view := p.View(80, 24)
	if view != "" {
		t.Errorf("View(invalid status) = %q, want empty", view)
	}
}

func TestView_WhenSmallHeight_ShouldStillRender(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusDone
	p.total = 1
	p.phantoms = []PhantomChange{
		{Change: sdk.PlanChange{Resource: sdk.Resource{Address: "a"}}, Explanation: "test"},
	}

	// verifies rendering completes without panic
	view := p.View(80, 5)
	if view == "" {
		t.Error("View with small height returned empty string")
	}
}

func TestView_WhenManyPhantoms_ShouldHandleScrolling(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.StatusDone
	p.total = 20

	phantoms := make([]PhantomChange, 20)
	for i := range phantoms {
		phantoms[i] = PhantomChange{
			Change:      sdk.PlanChange{Resource: sdk.Resource{Address: "res_" + string(rune('a'+i%26))}},
			Explanation: "test",
		}
	}
	p.phantoms = phantoms
	p.selected = 15

	// verifies rendering completes without panic under scrolling
	view := p.View(80, 10)
	if view == "" {
		t.Error("View with scrolling returned empty string")
	}
}

func TestExplainPhantom_GivenChange_ShouldReturnAppropriateExplanation(t *testing.T) {
	tests := []struct {
		name   string
		change sdk.PlanChange
		want   string
	}{
		{
			name:   "empty diffs",
			change: sdk.PlanChange{AttributeDiffs: []sdk.AttributeDiff{}},
			want:   "empty diff detected",
		},
		{
			name: "json field",
			change: sdk.PlanChange{AttributeDiffs: []sdk.AttributeDiff{
				{Key: "policy_json", OldValue: "{}", NewValue: "{}"},
			}},
			want: "JSON/policy field reordering or whitespace difference",
		},
		{
			name: "policy field",
			change: sdk.PlanChange{AttributeDiffs: []sdk.AttributeDiff{
				{Key: "assume_role_policy", OldValue: "{}", NewValue: "{}"},
			}},
			want: "JSON/policy field reordering or whitespace difference",
		},
		{
			name: "tags ordering",
			change: sdk.PlanChange{AttributeDiffs: []sdk.AttributeDiff{
				{Key: "tags.Name", OldValue: "a", NewValue: "a"},
			}},
			want: "tag/label ordering difference (cosmetic)",
		},
		{
			name: "labels ordering",
			change: sdk.PlanChange{AttributeDiffs: []sdk.AttributeDiff{
				{Key: "labels.env", OldValue: "prod", NewValue: "prod"},
			}},
			want: "tag/label ordering difference (cosmetic)",
		},
		{
			name: "generic diff",
			change: sdk.PlanChange{AttributeDiffs: []sdk.AttributeDiff{
				{Key: "name", OldValue: "a", NewValue: "b"},
			}},
			want: "semantically equivalent values with different serialization",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := explainPhantom(tt.change)
			if result != tt.want {
				t.Errorf("explainPhantom() = %q, want %q", result, tt.want)
			}
		})
	}
}

func TestHints_WhenStatusDoneWithPhantoms_ShouldIncludeInspectWrapAndQuit(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusDone
	p.phantoms = []PhantomChange{
		{Change: sdk.PlanChange{Resource: sdk.Resource{Address: "a"}}},
	}

	hints := p.Hints()
	if len(hints) != 3 {
		t.Fatalf("Hints() len = %d, want 3", len(hints))
	}
	if hints[0].Key != "Enter" || hints[0].Description != "inspect" {
		t.Errorf("Hints()[0] = {%q, %q}, want {Enter, inspect}", hints[0].Key, hints[0].Description)
	}
	if hints[1].Key != "^w" || hints[1].Description != "wrap(off)" {
		t.Errorf("Hints()[1] = {%q, %q}, want {^w, wrap(off)}", hints[1].Key, hints[1].Description)
	}
	if hints[2].Key != "q" || hints[2].Description != "quit" {
		t.Errorf("Hints()[2] = {%q, %q}, want {q, quit}", hints[2].Key, hints[2].Description)
	}
}

func TestHints_WhenStatusDoneNoPhantoms_ShouldReturnOnlyBack(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusDone
	p.phantoms = []PhantomChange{}

	hints := p.Hints()
	if len(hints) != 1 {
		t.Fatalf("Hints() len = %d, want 1", len(hints))
	}
	if hints[0].Key != "q" || hints[0].Description != "quit" {
		t.Errorf("Hints()[0] = {%q, %q}, want {q, back}", hints[0].Key, hints[0].Description)
	}
}

func TestHints_WhenStatusIdle_ShouldReturnOnlyBack(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusIdle

	hints := p.Hints()
	if len(hints) != 1 {
		t.Fatalf("Hints() len = %d, want 1", len(hints))
	}
	if hints[0].Key != "q" || hints[0].Description != "quit" {
		t.Errorf("Hints()[0] = {%q, %q}, want {q, back}", hints[0].Key, hints[0].Description)
	}
}

func TestCursorPosition_WhenDoneWithPhantoms_ShouldReturnOneBasedPositionAndTotal(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.status = sdk.StatusDone
	p.phantoms = []PhantomChange{
		{Change: sdk.PlanChange{Resource: sdk.Resource{Address: "a"}}},
		{Change: sdk.PlanChange{Resource: sdk.Resource{Address: "b"}}},
		{Change: sdk.PlanChange{Resource: sdk.Resource{Address: "c"}}},
	}
	p.selected = 0

	pos, total := p.CursorPosition()
	if pos != 1 || total != 3 {
		t.Errorf("CursorPosition() = (%d, %d), want (1, 3)", pos, total)
	}

	p.selected = 2
	pos, total = p.CursorPosition()
	if pos != 3 || total != 3 {
		t.Errorf("CursorPosition() after move = (%d, %d), want (3, 3)", pos, total)
	}
}

func TestCursorPosition_WhenNotDoneOrEmpty_ShouldReturnZeros(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)

	pos, total := p.CursorPosition()
	if pos != 0 || total != 0 {
		t.Errorf("CursorPosition() idle = (%d, %d), want (0, 0)", pos, total)
	}

	p.status = sdk.StatusDone
	p.phantoms = []PhantomChange{}
	pos, total = p.CursorPosition()
	if pos != 0 || total != 0 {
		t.Errorf("CursorPosition() done+empty = (%d, %d), want (0, 0)", pos, total)
	}
}

func TestTruncate_GivenString_ShouldRespectMaxLength(t *testing.T) {
	tests := []struct {
		input string
		max   int
		want  string
	}{
		{"short", 20, "short"},
		{"a long string that exceeds", 15, "a long strin..."},
		{"tiny", 3, "tiny"}, // max < 10 gets set to 10
	}

	for _, tt := range tests {
		got := sdk.Truncate(tt.input, tt.max)
		if tt.max < 10 {
			if len(tt.input) <= 10 && got != tt.input {
				t.Errorf("sdk.Truncate(%q, %d) = %q, want %q", tt.input, tt.max, got, tt.input)
			}
		} else if len(tt.input) > tt.max {
			if len(got) != tt.max {
				t.Errorf("sdk.Truncate(%q, %d): len = %d, want %d", tt.input, tt.max, len(got), tt.max)
			}
		} else {
			if got != tt.input {
				t.Errorf("sdk.Truncate(%q, %d) = %q, want %q", tt.input, tt.max, got, tt.input)
			}
		}
	}
}

func TestAnalyze_GivenForgetMoveAndImport_ShouldCountAsWithoutThem(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)

	p.Analyze(&sdk.PlanSummary{Changes: []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionForget},
		{Resource: sdk.Resource{Address: "b"}, Action: sdk.ActionUpdate, IsPhantom: true},
		{Resource: sdk.Resource{Address: "c"}, Action: sdk.ActionMove},
		{Resource: sdk.Resource{Address: "d"}, Action: sdk.ActionUpdate},
		{Resource: sdk.Resource{Address: "e"}, Action: sdk.ActionImport},
	}})

	if p.TotalCount() != 2 || p.RealCount() != 1 || p.PhantomCount() != 1 {
		t.Errorf("total, real, phantom = %d, %d, %d; want 2, 1, 1", p.TotalCount(), p.RealCount(), p.PhantomCount())
	}
}

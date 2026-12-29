package plan

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

func TestPlugin_WhenHandleLockCleared_ShouldClearLockInfo(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.lockInfo = &sdk.StateLock{ID: "abc"}

	cmd := p.HandleLockCleared(sdk.LockClearedEvent{})
	if cmd != nil {
		t.Error("HandleLockCleared() should return nil cmd")
	}
	if p.lockInfo != nil {
		t.Error("lockInfo should be nil after HandleLockCleared")
	}
}

// wideText is wider than any pane here, and each part of it occurs once.
var wideText = func() string {
	var b strings.Builder
	for column := 0; column < 300; column += 5 {
		fmt.Fprintf(&b, "<%03d>", column)
	}
	return b.String()
}()

func TestPlugin_WhenInspectSelectedPopsFilterFrame(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{
				Resource:       sdk.Resource{Address: "a"},
				Action:         sdk.ActionCreate,
				AttributeDiffs: []sdk.AttributeDiff{{Key: "x"}},
			},
		},
	}
	p.status = sdk.StatusDone
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if p.stack.Peek().ID() != "filter" {
		t.Fatal("expected filter frame after /")
	}

	p.inspectSelected()
	if p.stack.Peek().ID() != "inspect" {
		t.Errorf("inspectSelected should pop filter and push inspect, got %q", p.stack.Peek().ID())
	}
	if p.Filtering() {
		t.Error("inspectSelected should set filtering to false")
	}
}

func TestPlugin_WhenBuildInspectContentWithPhantom_ShouldIncludePhantomLine(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	change := &sdk.PlanChange{
		Resource:  sdk.Resource{Address: "aws_instance.web", Type: "aws_instance", ProviderName: "aws"},
		Action:    sdk.ActionUpdate,
		IsPhantom: true,
	}

	content := p.buildInspectContent(change, "")
	if want := "Phantom:  yes (only null against an absent field)"; !strings.Contains(content, want) {
		t.Errorf("buildInspectContent should contain %q, got %q", want, content)
	}
}

func TestPlugin_WhenBuildInspectContentWithModule_ShouldIncludeModuleLine(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	change := &sdk.PlanChange{
		Resource: sdk.Resource{Address: "module.vpc.aws_subnet.a", Type: "aws_subnet", Module: "module.vpc", ProviderName: "aws"},
		Action:   sdk.ActionCreate,
	}

	content := p.buildInspectContent(change, "")
	if !strings.Contains(content, "Module:") {
		t.Error("buildInspectContent should include Module line when module is set")
	}
	if !strings.Contains(content, "module.vpc") {
		t.Error("buildInspectContent should contain the module path")
	}
}

func TestUpdate_GivenAStoppedTimer_WhenTimerTickMsg_ShouldNotTickAgain(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusLoading

	_, cmd := p.Update(ui.TimerTickMsg{})
	if cmd != nil {
		t.Error("Update(TimerTickMsg) without running timer should return nil")
	}
}

func TestPlugin_WhenPlanResultWithLockError_ShouldEmitLockDetectedEvent(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusLoading

	lockErrMsg := "Error acquiring the state lock\n  ID:        abc-123\n  Path:      terraform.tfstate\n  Operation: OperationTypePlan\n  Who:       user@host\n  Version:   1.5.0\n  Created:   2023-01-01 00:00:00.000000000 +0000 UTC"

	_, cmd := p.Update(PlanResultMsg{Err: fmt.Errorf("%s", lockErrMsg)})
	if cmd == nil {
		t.Fatal("Update with lock error should return cmd")
	}
	msg := cmd()
	evt, ok := msg.(sdk.LockDetectedEvent)
	if !ok {
		t.Fatalf("cmd() = %T, want sdk.LockDetectedEvent", msg)
	}
	if evt.Lock == nil {
		t.Fatal("LockDetectedEvent.Lock = nil")
	}
	if evt.Lock.ID != "abc-123" {
		t.Errorf("Lock.ID = %q, want %q", evt.Lock.ID, "abc-123")
	}
}

func TestStdout_GivenEachKindOfChange_ShouldListItAndCountAsTerraform(t *testing.T) {
	change := func(address string, action sdk.Action) sdk.PlanChange {
		return sdk.PlanChange{Resource: sdk.Resource{Address: address}, Action: action}
	}
	tests := []struct {
		name    string
		summary sdk.PlanSummary
		stdout  string
	}{
		{
			name: "every kind",
			summary: sdk.PlanSummary{
				Changes: []sdk.PlanChange{
					change("gone", sdk.ActionForget),
					change("imported", sdk.ActionImport),
					change("moved", sdk.ActionMove),
					change("replaced", sdk.ActionDeleteThenCreate),
					change("replaced_first", sdk.ActionCreateThenDelete),
					change("created", sdk.ActionCreate),
					change("updated", sdk.ActionUpdate),
					change("deleted", sdk.ActionDelete),
					change("read", sdk.ActionRead),
					change("kept", sdk.ActionNoOp),
				},
				Outputs:     []sdk.OutputChange{{Name: "added", Action: sdk.ActionCreate}, {Name: "url", Action: sdk.ActionUpdate}},
				Invocations: []sdk.ActionInvocation{{Address: "action.a.b"}},
				ToCreate:    1, ToDelete: 1, ToForget: 1, ToMove: 1, ToImport: 1,
			},
			stdout: ". gone\n+. imported\n~. moved\n-/+ replaced\n-/+ replaced_first\n+ created\n~ updated\n- deleted\n<= read\n  kept\n+ output.added\n~ output.url\n\n" +
				"Plan: 1 to import, 1 to add, 0 to change, 1 to destroy. Actions: 1 to invoke.\n",
		},
		{
			name:    "only a move",
			summary: sdk.PlanSummary{Changes: []sdk.PlanChange{change("moved", sdk.ActionMove)}, ToMove: 1},
			stdout:  "~. moved\n\nPlan: 0 to add, 0 to change, 0 to destroy.\n",
		},
		{
			name:    "only an output",
			summary: sdk.PlanSummary{Outputs: []sdk.OutputChange{{Name: "url", Action: sdk.ActionDelete}}},
			stdout:  "- output.url\n\nPlan: 0 to add, 0 to change, 0 to destroy.\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := New(&sdktest.MockService{}).(*Plugin)
			p.summary = &tt.summary
			assertStdout(t, p, tt.stdout)
		})
	}
}

func TestPlugin_GivenOneEffectAlone_ShouldExitTwo(t *testing.T) {
	resource := func(action sdk.Action) *sdk.PlanSummary {
		return &sdk.PlanSummary{Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}, Action: action}}}
	}
	tests := []struct {
		name    string
		summary *sdk.PlanSummary
	}{
		{
			name:    "forget",
			summary: resource(sdk.ActionForget),
		},
		{
			name:    "move",
			summary: resource(sdk.ActionMove),
		},
		{
			name:    "import",
			summary: resource(sdk.ActionImport),
		},
		{
			name:    "output change",
			summary: &sdk.PlanSummary{Outputs: []sdk.OutputChange{{Name: "url", Action: sdk.ActionUpdate}}},
		},
		{
			name:    "action invocation",
			summary: &sdk.PlanSummary{Invocations: []sdk.ActionInvocation{{Address: "action.a.b"}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := New(&sdktest.MockService{}).(*Plugin)
			text.summary = tt.summary
			if code := text.ExitCode(); code != 2 {
				t.Errorf("ExitCode() = %d, want 2", code)
			}

			doc := newTestPlugin(&sdktest.MockService{})
			doc.Activate(Input{JSON: true})
			doc.Update(planJSONMsg{Summary: tt.summary})
			if code := doc.ExitCode(); code != 2 {
				t.Errorf("-json ExitCode() = %d, want 2", code)
			}
		})
	}
}

func TestStdout_GivenAPhantomChange_ShouldMarkItAfterTheAddress(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.summary = &sdk.PlanSummary{ToUpdate: 2, Changes: []sdk.PlanChange{
		{Resource: sdk.Resource{Address: `module.a["x y"].aws_s3_bucket.logs`}, Action: sdk.ActionUpdate, IsPhantom: true},
		{Resource: sdk.Resource{Address: "aws_iam_role.app"}, Action: sdk.ActionUpdate},
	}}
	assertStdout(t, p, "~ module.a[\"x y\"].aws_s3_bucket.logs (phantom)\n~ aws_iam_role.app\n\nPlan: 0 to add, 2 to change, 0 to destroy.\n")
}

// hiddenColumns returns how far view has panned over text, the only wide line in it.
func hiddenColumns(t *testing.T, view, text string) int {
	t.Helper()
	view = sdktest.StripANSI(view)
	for column := range len(text) - 10 {
		if strings.Contains(view, text[column:column+10]) {
			return column
		}
	}
	t.Fatalf("view has no part of %q:\n%s", text, view)
	return 0
}

func TestPanAndWrap_GivenWideText_ShouldMoveByTenColumnsAndUnwrapAtTheLeft(t *testing.T) {
	const rowStart = len("[ ] + ")
	for _, tc := range []struct {
		name, address string
		open          func(p *Plugin)
		before        int // the columns of the row before the wide text
	}{
		{"list", wideText, func(*Plugin) {}, rowStart},
		{"open filter", wideText, func(p *Plugin) { pressKeys(p, "/") }, rowStart},
		{"details", "a", func(p *Plugin) {
			p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})
			p.detail.SetText(wideText)
		}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := newPlanPluginWithChanges([]sdk.PlanChange{{Resource: sdk.Resource{Address: tc.address}, Action: sdk.ActionCreate}})
			tc.open(p)

			for i, step := range []struct {
				key       tea.KeyType
				hidden    int
				wantWhole bool
			}{
				{tea.KeyRight, 10, false},
				{tea.KeyRight, 20, false},
				{tea.KeyLeft, 10, false},
				{tea.KeyCtrlW, 0, true},
				{tea.KeyCtrlW, 0, false},
			} {
				p.stack.Update(tea.KeyMsg{Type: step.key})
				view := p.View(80, 24)

				if got, want := hiddenColumns(t, view, wideText), max(0, step.hidden-tc.before); got != want {
					t.Errorf("step %d, %s: %d columns of the text hidden, want %d", i+1, step.key, got, want)
				}
				if whole := strings.Contains(view, "<295>"); whole != step.wantWhole {
					t.Errorf("step %d, %s: end of the text shown = %t, want %t", i+1, step.key, whole, step.wantWhole)
				}
			}
		})
	}
}

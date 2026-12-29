package plan

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui/tree"
)

func TestActivateWhileLoadingRestartsTick(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return &sdk.PlanSummary{Changes: []sdk.PlanChange{}}, nil
		},
	}
	p := New(svc)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)

	pp := p.(*Plugin)
	// JSON mode has no streaming WaitForLine Cmd for LandTick to block on
	sdktest.LandTick(t, pp.Activate(Input{JSON: true}))

	// Simulate re-entering the plugin while plan is still loading, after the
	// first tick landed elsewhere and left the timer without one
	cmd := pp.Activate(Input{})
	if cmd == nil {
		t.Error("Activate() while loading returned nil cmd, want tick cmd")
	}
}

func TestUpdatePlanResultSuccess(t *testing.T) {
	svc := &sdktest.MockService{}
	p, h := newTestPluginWithHarness(svc)
	p.status = sdk.StatusLoading
	p.planFile = sdk.NewUserPlanFile("/tmp/tfui-test.tfplan")
	h.Ctx.Pins = []string{"aws_s3_bucket.unchanged"}
	planned := h.Ctx

	summary := &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_s3_bucket.test"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	h.AssessmentEvent = sdk.RiskAssessedEvent{Summary: summary, Assessment: sdk.PolicyAssessment{Status: sdk.AssessmentComplete}}

	result, cmd := p.Update(PlanResultMsg{Summary: summary, Err: nil})
	if cmd == nil {
		t.Fatal("Update(PlanResultMsg) cmd = nil, want batched cmd")
	}

	msg := cmd()
	batchMsg, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("cmd() = %T, want tea.BatchMsg", msg)
	}
	foundPlanCompleted := false
	foundStateRefreshed := false
	var assessed []sdk.RiskAssessedEvent
	for _, subCmd := range batchMsg {
		if subCmd == nil {
			continue
		}
		subMsg := subCmd()
		switch evt := subMsg.(type) {
		case sdk.RiskAssessedEvent:
			assessed = append(assessed, evt)
		case sdk.PlanCompletedEvent:
			foundPlanCompleted = true
			if evt.ResourceCount != 1 {
				t.Errorf("event.ResourceCount = %d, want 1", evt.ResourceCount)
			}
			if evt.Summary != summary {
				t.Error("event.Summary does not match")
			}
			if evt.PlanFile != "/tmp/tfui-test.tfplan" || evt.Context != planned {
				t.Errorf("event = %+v, want the plan file and the planned Context", evt)
			}
		case sdk.StateRefreshedEvent:
			foundStateRefreshed = true
		}
	}
	if !foundPlanCompleted {
		t.Error("batched cmd should contain PlanCompletedEvent")
	}
	if !foundStateRefreshed {
		t.Error("batched cmd should contain StateRefreshedEvent")
	}

	updated := result.(*Plugin)
	if updated.status != sdk.StatusDone {
		t.Errorf("status = %v, want sdk.StatusDone", updated.status)
	}
	if updated.summary == nil {
		t.Error("summary = nil, want non-nil")
	}
	if len(h.PinRequests) != 0 {
		t.Errorf("pin requests = %v, want the pruning left to the App", h.PinRequests)
	}
	if len(assessed) != 1 {
		t.Fatalf("batched cmd requested %d assessments, want 1", len(assessed))
	}
	updated.HandleRiskAssessed(assessed[0])
	if !updated.Ready() {
		t.Error("Ready() = false after success, want true")
	}
	if got := updated.Assessment(); got == nil || got.Status != sdk.AssessmentComplete {
		t.Errorf("Assessment() = %+v, want the delivered host assessment", got)
	}
}

func TestUpdateKeyMsgInspect(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, AttributeDiffs: []sdk.AttributeDiff{{Key: "name"}}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	// Enter opens inspect frame
	p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if p.stack.Peek().ID() != "inspect" {
		t.Errorf("after enter: top frame = %q, want %q", p.stack.Peek().ID(), "inspect")
	}
	if p.detail.Address() != "a" {
		t.Errorf("detail.Address() = %q, want %q", p.detail.Address(), "a")
	}

	// Esc closes inspect
	p.stack.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if p.stack.Peek().ID() != "list" {
		t.Errorf("after esc: top frame = %q, want %q", p.stack.Peek().ID(), "list")
	}
}

func TestUpdate_GivenAPlanWithoutSummary_WhenTreeToggled_ShouldListNothing(t *testing.T) {
	p, _ := newPlanPluginWithChanges([]sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_instance.old"}}})

	p.Update(PlanResultMsg{})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlT})

	if change := p.SelectedChange(); change != nil {
		t.Errorf("selected = %q, want no change of the plan before", change.Resource.Address)
	}
}

func TestReset_GivenANarrowedAndPannedList_ShouldShowTheNextPlanFromTheLeft(t *testing.T) {
	changes := []sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_instance.a" + wideText}}, {Resource: sdk.Resource{Address: "aws_instance.b"}}}
	for name, reset := range map[string]func(p *Plugin){
		"replan": func(p *Plugin) { p.Refresh() },
		"chdir change": func(p *Plugin) {
			p.stack.Update(tea.KeyMsg{Type: tea.KeyEsc})
			p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{WorkingDir: "/other"}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			p, h := newPlanPluginWithChanges(changes)
			h.Ctx.Pins = []string{"aws_instance.b"}
			p.stack.Update(tea.KeyMsg{Type: tea.KeyRight})
			if name == "chdir change" {
				p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
			}
			pressKeys(p, "/b")

			reset(p)
			p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: changes}})

			if view := ansi.Strip(p.View(80, 20)); p.Filter() != "" || !strings.Contains(view, "[ ]   aws_instance.a") {
				t.Errorf("filter = %q, want none and every row from its start:\n%s", p.Filter(), view)
			}
		})
	}
}

func TestListActions_GivenCursorOnAnOutput_ShouldLeaveOutTheResourceActions(t *testing.T) {
	p := newOutputsPlugin(twoChanges(), "one")
	if view := ansi.Strip(p.View(80, 20)); !strings.Contains(view, "e edit") {
		t.Fatalf("setup: no resource actions on a resource:\n%s", view)
	}

	pressKeys(p, "G")

	view := ansi.Strip(p.View(80, 20))
	for _, chip := range []string{"e edit", "t taint", "T untaint"} {
		if strings.Contains(view, chip) {
			t.Errorf("view offers %q on an output:\n%s", chip, view)
		}
	}
}

func TestListActions_GivenCursorOnATreeRow_ShouldOfferResourceActionsOnlyOnAResource(t *testing.T) {
	tests := []struct {
		name string
		keys string
		kind tree.NodeKind
		want bool
	}{
		{name: "module row", kind: tree.KindBranch},
		{name: "resource", keys: "]j", kind: tree.KindLeaf, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, _ := newPlanPluginWithChanges([]sdk.PlanChange{
				{Resource: sdk.Resource{Address: "module.net.aws_instance.a"}, Action: sdk.ActionCreate},
			})
			pressList(p, tea.KeyCtrlT)
			pressKeys(p, tt.keys)
			if node := p.list.CursorNode(); node == nil || node.Kind != tt.kind {
				t.Fatalf("setup: cursor node = %+v, want kind %v", node, tt.kind)
			}

			view := ansi.Strip(p.View(80, 20))

			for _, chip := range []string{"e edit", "t taint", "T untaint"} {
				if strings.Contains(view, chip) != tt.want {
					t.Errorf("offers %q = %t, want %t:\n%s", chip, !tt.want, tt.want, view)
				}
			}
			for _, chip := range []string{"a apply", "A auto-apply"} {
				if !strings.Contains(view, chip) {
					t.Errorf("view lacks %q:\n%s", chip, view)
				}
			}
		})
	}
}

func TestUpdateUnknownMsg(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)

	type unknownMsg struct{}
	result, cmd := p.Update(unknownMsg{})
	if cmd != nil {
		t.Errorf("Update(unknownMsg) cmd = %v, want nil", cmd)
	}
	if result.(*Plugin) != p {
		t.Error("Update(unknownMsg) returned different plugin reference")
	}
}

func TestRenderOverallRisk(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)

	// nil summary
	p.summary = nil
	if p.renderOverallRisk() != "" {
		t.Error("renderOverallRisk nil summary: want empty")
	}

	// empty changes
	p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{}}
	if p.renderOverallRisk() != "" {
		t.Error("renderOverallRisk empty changes: want empty")
	}

	// various risk levels
	tests := []struct {
		risk    sdk.RiskLevel
		wantNon bool
	}{
		{sdk.RiskCritical, true},
		{sdk.RiskHigh, true},
		{sdk.RiskMedium, true},
		{sdk.RiskLow, true},
		{sdk.RiskNone, false},
	}

	for _, tt := range tests {
		p.summary = &sdk.PlanSummary{
			Changes: []sdk.PlanChange{
				{Risk: tt.risk},
			},
		}
		classifyAsChangeRisk(p, p.summary.Changes...)
		result := p.renderOverallRisk()
		if tt.wantNon && result == "" {
			t.Errorf("renderOverallRisk(risk=%v): got empty, want non-empty", tt.risk)
		}
		if !tt.wantNon && result != "" {
			t.Errorf("renderOverallRisk(risk=%v): got %q, want empty", tt.risk, result)
		}
	}
}

func TestPlugin_GivenAShortPane_ShouldKeepTheReviewNotice(t *testing.T) {
	const (
		cursorRow = "aws_instance.c"
		summary   = "Plan: 3 to add"
		notice    = "press a or A again"
		chips     = "a apply"
	)
	for _, tc := range []struct {
		name          string
		width, height int
		filter        string
		replanned     bool
		want          []string
	}{
		{name: "4 rows", width: 80, height: 4, replanned: true, want: []string{cursorRow, summary, notice, chips}},
		{name: "3 rows", width: 80, height: 3, replanned: true, want: []string{cursorRow, summary, notice}},
		{name: "2 rows", width: 80, height: 2, replanned: true, want: []string{cursorRow, notice}},
		{name: "1 row", width: 80, height: 1, replanned: true, want: []string{cursorRow}},
		{name: "3 rows with a filter", width: 80, height: 3, filter: "aws", replanned: true, want: []string{"ᗊ: aws", cursorRow, notice}},
		{name: "wrapped notice", width: 30, height: 4, replanned: true, want: []string{cursorRow, "Nothing applied yet: review", "this plan, then press a or A", "again."}},
		{name: "2 rows without a notice", width: 80, height: 2, want: []string{cursorRow, chips}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newOutputsPlugin([]sdk.PlanChange{
				{Resource: sdk.Resource{Address: "aws_instance.a"}, Action: sdk.ActionCreate},
				{Resource: sdk.Resource{Address: "aws_instance.b"}, Action: sdk.ActionCreate},
				{Resource: sdk.Resource{Address: cursorRow}, Action: sdk.ActionCreate},
			})
			p.summary.ToCreate = 3
			p.list.SetFilter(tc.filter)
			pressKeys(p, "jj")
			p.replanned = tc.replanned

			view := ansi.Strip(p.View(tc.width, tc.height))
			rows := strings.Split(view, "\n")

			if len(rows) != len(tc.want) {
				t.Fatalf("drew %d rows, want %d:\n%s", len(rows), len(tc.want), view)
			}
			for i, want := range tc.want {
				if !strings.Contains(strings.TrimRight(rows[i], " "), want) {
					t.Errorf("row %d: missing %q:\n%s", i+1, want, view)
				}
			}
		})
	}
}

func newTestPluginWithHarness(svc sdk.Service) (*Plugin, *sdktest.PluginDepsHarness) {
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	return p, h
}

// classifyAsChangeRisk gives p the host assessment of a policy that classifies
// each change at its own Risk.
func classifyAsChangeRisk(p *Plugin, changes ...sdk.PlanChange) {
	assessment := sdk.PolicyAssessment{Status: sdk.AssessmentComplete}
	for _, change := range changes {
		level := change.Risk
		assessment.Resources = append(assessment.Resources, sdk.PolicyResourceAssessment{Address: change.Resource.Address, Deposed: change.Resource.Deposed, Status: sdk.ResourceClassified, Level: &level})
	}
	p.setAssessment(&assessment)
}

// pressList gives keys to the list, whatever the status is and whatever covers it.
func pressList(p *Plugin, keys ...tea.KeyType) tea.Cmd {
	var cmd tea.Cmd
	for _, key := range keys {
		cmd, _ = p.list.HandleKey(tea.KeyMsg{Type: key})
	}
	return cmd
}

func cursorOf(p *Plugin) int {
	pos, _ := p.list.Position()
	return pos
}

func hasScores(p *Plugin) bool {
	return slices.ContainsFunc(p.summary.Changes, func(c sdk.PlanChange) bool {
		_, ok := p.list.Score(c.Resource.Address)
		return ok
	})
}

func newTestPlugin(svc sdk.Service) *Plugin {
	p, _ := newTestPluginWithHarness(svc)
	return p
}

func TestPlugin_WhenChdirChanged_ShouldResetState(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}}}}
	p.list.SetItems(p.summary.Changes, 0)
	p.errMsg = "old error"

	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{
		Next: &sdk.Context{Service: svc, WorkingDir: "/projects/infra/modules/vpc"},
	})

	if cmd != nil {
		t.Error("HandleContextChanged() cmd != nil, want nil")
	}
	if p.status != sdk.StatusIdle {
		t.Errorf("status = %v, want Idle", p.status)
	}
	if p.summary != nil {
		t.Error("summary != nil after reset")
	}
	if cursorOf(p) != 0 {
		t.Error("cursor != 0 after reset")
	}
	if p.errMsg != "" {
		t.Errorf("errMsg = %q, want empty", p.errMsg)
	}
}

func TestPlugin_WhenPlanInvalidated_WhileDone_ShouldKeepTheResultsUntilThePlanRunsAgain(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}}}}})

	h.InvalidatePlan()
	cmd := p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})

	if cmd != nil {
		t.Error("HandlePlanInvalidated() cmd != nil, want nil")
	}
	if p.status != sdk.StatusDone {
		t.Errorf("status = %v, want Done (results preserved)", p.status)
	}
	if p.summary == nil {
		t.Error("summary = nil, want preserved")
	}
	if p.Activate(Input{}); !p.Busy() {
		t.Error("Activate() after the invalidation did not plan again")
	}
}

func TestHandlePlanInvalidated_GivenARunningPlan_ShouldShowItsResultButNotOfferItToApply(t *testing.T) {
	summary := &sdk.PlanSummary{ToCreate: 1, Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate}}}
	p, svc, _ := newAssessedPlugin(t, summary, allHigh(summary))
	result := p.Activate(Input{})().(tea.BatchMsg)[0]()

	p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
	if run := p.run; p.Activate(Input{}) != nil && p.run != run || !p.Busy() {
		t.Fatal("the invalidation dropped the running plan")
	}
	_, next := p.Update(result)

	if view := p.View(120, 40); p.Status() != sdk.StatusDone || !strings.Contains(view, "aws_instance.web") {
		t.Fatalf("status = %v, view = %q; want the plan", p.Status(), view)
	}
	var completed []sdk.PlanCompletedEvent
	if drainAssessmentPlan(t, p, next, &completed); len(completed) != 0 {
		t.Error("published the plan that a change overtook")
	}
	if p.requestApply(); !p.Busy() || len(svc.ApplyCalls) != 0 {
		t.Error("an apply request did not plan again")
	}
}

func TestHandlePlanInvalidated_GivenAFailedPlan_ShouldKeepItsError(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.Update(PlanResultMsg{Err: errors.New("quota exceeded")})

	p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})

	if view := p.View(80, 24); !strings.Contains(view, "quota exceeded") {
		t.Errorf("view = %q, want the error", view)
	}
}

func TestPlugin_WhenActivatedWhileLoading_ShouldReturnNil(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusLoading

	cmd := p.Activate(Input{})
	if cmd != nil {
		t.Error("Activate() while loading returned non-nil cmd, want nil")
	}
}

// jsonMsgFrom runs cmd and returns the planJSONMsg it (or a batched sub-cmd)
// produces, without delivering it to the plugin.
func jsonMsgFrom(t *testing.T, cmd tea.Cmd) planJSONMsg {
	t.Helper()
	if cmd == nil {
		t.Fatal("cmd = nil, want a plan --json cmd")
	}
	msg := cmd()
	if jm, ok := msg.(planJSONMsg); ok {
		return jm
	}
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("cmd returned %T, want planJSONMsg or tea.BatchMsg", msg)
	}
	for _, sub := range batch {
		if sub == nil {
			continue
		}
		if jm, ok := sub().(planJSONMsg); ok {
			return jm
		}
	}
	t.Fatal("batch carried no planJSONMsg")
	return planJSONMsg{}
}

func TestUpdate_GivenAResetJSONRun_WhenItsResultArrivesLate_ShouldIgnoreIt(t *testing.T) {
	svc := &sdktest.MockService{
		PlanJSONFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
			return &sdk.PlanSummary{}, []byte(`{"format_version":"1.2","resource_changes":[]}`), nil
		},
	}
	p := newTestPlugin(svc)
	stale := jsonMsgFrom(t, p.Activate(Input{JSON: true}))

	p.reset()
	wantStatus, wantJSON, wantErr := p.status, p.jsonBytes, p.errMsg

	p.Update(stale)

	if p.status != wantStatus {
		t.Errorf("status = %v, want %v (late result of a run that a reset ended must be ignored)", p.status, wantStatus)
	}
	if string(p.jsonBytes) != string(wantJSON) {
		t.Errorf("jsonBytes = %q, want %q (late result of a run that a reset ended must be ignored)", p.jsonBytes, wantJSON)
	}
	if p.errMsg != wantErr {
		t.Errorf("errMsg = %q, want %q (late result of a run that a reset ended must be ignored)", p.errMsg, wantErr)
	}
}

// TestUpdate_GivenReplacedJSONRun_WhenBothResultsArrive_ShouldApplyOnlyTheCurrentRun
// verifies that once Refresh() starts a new run, the old run's planJSONMsg is
// ignored and the new run's is applied.
func TestUpdate_GivenReplacedJSONRun_WhenBothResultsArrive_ShouldApplyOnlyTheCurrentRun(t *testing.T) {
	calls := 0
	svc := &sdktest.MockService{
		PlanJSONFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
			calls++
			return &sdk.PlanSummary{}, []byte(fmt.Sprintf(`{"format_version":"1.2","resource_changes":[],"run":%d}`, calls)), nil
		},
	}
	p := newTestPlugin(svc)
	old := jsonMsgFrom(t, p.Activate(Input{JSON: true}))
	current := jsonMsgFrom(t, p.Refresh())

	p.Update(old)

	if p.status != sdk.StatusLoading {
		t.Errorf("status = %v after the old run's result, want StatusLoading (old run must be ignored)", p.status)
	}
	if p.jsonBytes != nil {
		t.Errorf("jsonBytes = %q after the old run's result, want nil (old run must be ignored)", p.jsonBytes)
	}

	p.Update(current)

	if p.status != sdk.StatusDone {
		t.Errorf("status = %v after the new run's result, want StatusDone", p.status)
	}
	if string(p.jsonBytes) != string(current.Data) {
		t.Errorf("jsonBytes = %q, want the new run's %q", p.jsonBytes, current.Data)
	}
}

// --- CLI --target scoping ---

func assertTargets(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("PlanOptions.Targets = %v, want %v", got, want)
	}
}

// --- JSON-mode exit codes ---

// TestUpdate_WhenJSONIsUnreadable_ShouldFailRatherThanReportClean covers a plan
// document the Service cannot parse: exiting 0 would tell the caller "no changes",
// which is the one answer we know to be unfounded.
func TestUpdate_WhenJSONIsUnreadable_ShouldFailRatherThanReportClean(t *testing.T) {
	raw := []byte("not a plan document")
	svc := &sdktest.MockService{
		PlanJSONFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
			return nil, raw, errors.New("reading plan file: parsing plan JSON: invalid character")
		},
	}
	p := newTestPlugin(svc)

	p = drainActivate(t, p, Input{JSON: true})

	if p.status != sdk.StatusError {
		t.Fatalf("status = %v, want sdk.StatusError", p.status)
	}
	if got := p.ExitCode(); got != 1 {
		t.Errorf("ExitCode() = %d, want 1", got)
	}
	if len(p.Stderr()) == 0 {
		t.Error("Stderr() = empty, want the parse failure reported")
	}
	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Stdout() error = %v", err)
	}
	if string(data) != string(raw) {
		t.Errorf("Stdout() = %q, want terraform's bytes passed through verbatim", data)
	}
}

func TestReset_GivenAJSONPlanWithChanges_ShouldExitZero(t *testing.T) {
	svc := &sdktest.MockService{
		PlanJSONFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
			return &sdk.PlanSummary{Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate}}},
				[]byte(`{"resource_changes":[{"address":"a","change":{"actions":["create"]}}]}`), nil
		},
	}
	p := newTestPlugin(svc)
	p = drainActivate(t, p, Input{JSON: true})

	p.reset()

	if got := p.ExitCode(); got != 0 {
		t.Errorf("ExitCode() after reset = %d, want 0", got)
	}
}

func TestPlugin_WhenPlanResultNilSummary_ShouldNotEmitPlanCompletedEvent(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusLoading

	_, cmd := p.Update(PlanResultMsg{Summary: nil, Err: nil})
	if cmd == nil {
		t.Fatal("Update(PlanResultMsg) cmd = nil, want StateRefreshedEvent cmd")
	}
	msg := cmd()
	if _, ok := msg.(sdk.PlanCompletedEvent); ok {
		t.Error("nil summary should not emit PlanCompletedEvent")
	}
	if _, ok := msg.(sdk.StateRefreshedEvent); !ok {
		t.Errorf("cmd() = %T, want sdk.StateRefreshedEvent", msg)
	}
	if p.status != sdk.StatusDone {
		t.Errorf("status = %v, want Done", p.status)
	}
}

func TestPlugin_WhenViewErrorWithLockInfo_ShouldShowLockDetails(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusError
	p.errMsg = "Error acquiring the state lock"
	p.lockInfo = &sdk.StateLock{
		ID:  "abc-123",
		Who: "user@host",
	}

	view := p.View(80, 24)
	if !strings.Contains(view, "abc-123") {
		t.Errorf("View with lockInfo should contain lock ID, got: %q", view)
	}
	if !strings.Contains(view, "State Lock Detected") {
		t.Errorf("View with lockInfo should contain 'State Lock Detected', got: %q", view)
	}
}

func TestPlugin_WhenStaleReplanFails_ShouldNotEmitApplyRequest(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return nil, errors.New("boom")
		},
	}
	p, h := newTestPluginWithHarness(svc)
	p.planFile = sdk.NewUserPlanFile("/tmp/tfui-stale.tfplan")
	p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{
		Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate}},
	}})
	h.InvalidatePlan()

	if cmd := p.requestApply(); cmd == nil {
		t.Fatal("requestApply() while stale returned nil cmd")
	}

	_, errCmd := p.Update(PlanResultMsg{Err: errors.New("boom")})
	if findApplyRequest(errCmd) != nil {
		t.Error("ApplyRequestMsg should not be emitted when replan fails")
	}
	if view := p.View(80, 24); !strings.Contains(view, "boom") {
		t.Errorf("View after a failed replan should show its error, got: %q", view)
	}
}

func TestPlugin_WhenStaleReplanReturnsNoChanges_ShouldNotEmitApplyRequest(t *testing.T) {
	p := newStalePlugin()
	p.requestApply()

	_, cmd := p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{}})

	if findApplyRequest(cmd) != nil {
		t.Error("ApplyRequestMsg should not be emitted when replan has zero changes")
	}
	if view := p.View(80, 24); !strings.Contains(view, "No changes.") || strings.Contains(view, "Nothing applied yet") {
		t.Errorf("View should show only the no-changes verdict, got: %q", view)
	}
	if cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}}); cmd != nil {
		t.Error("a on a plan with no changes: cmd != nil, want nil")
	}
}

// newStalePlugin returns Plan on a finished plan with a change that went stale.
func newStalePlugin() *Plugin {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	p.planFile = sdk.NewUserPlanFile("/tmp/tfui-stale.tfplan")
	p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{
		Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate}},
	}})
	h.InvalidatePlan()
	return p
}

func drainAndAssertNoApply(t *testing.T, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		return
	}
	switch v := cmd().(type) {
	case ApplyRequestMsg:
		t.Fatal("ApplyRequestMsg emitted before replan completed")
	case tea.BatchMsg:
		for _, sub := range v {
			if sub == nil {
				continue
			}
			if _, ok := sub().(ApplyRequestMsg); ok {
				t.Fatal("ApplyRequestMsg emitted before replan completed")
			}
		}
	}
}

func findApplyRequest(cmd tea.Cmd) *ApplyRequestMsg {
	if cmd == nil {
		return nil
	}
	switch v := cmd().(type) {
	case ApplyRequestMsg:
		return &v
	case tea.BatchMsg:
		for _, sub := range v {
			if sub == nil {
				continue
			}
			if msg, ok := sub().(ApplyRequestMsg); ok {
				return &msg
			}
		}
	}
	return nil
}

// --- Frame tests ---

func TestCursorPosition_WhenNotDoneOrEmpty_ShouldReturnZeros(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})

	pos, total := p.CursorPosition()
	if pos != 0 || total != 0 {
		t.Errorf("CursorPosition() idle = (%d, %d), want (0, 0)", pos, total)
	}

	p.status = sdk.StatusDone
	p.summary = nil
	pos, total = p.CursorPosition()
	if pos != 0 || total != 0 {
		t.Errorf("CursorPosition() done+nil summary = (%d, %d), want (0, 0)", pos, total)
	}

	p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{}}
	pos, total = p.CursorPosition()
	if pos != 0 || total != 0 {
		t.Errorf("CursorPosition() done+empty changes = (%d, %d), want (0, 0)", pos, total)
	}
}

func TestLKey_GivenStreamPresent_ShouldPushStreamFrameOnStack(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	lw, ch := frames.NewLineWriter()
	lw.Close()
	p.lastStream = frames.NewStreamFrame("terraform plan", ch, nil)
	depthBefore := p.stack.Depth()

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})

	if p.stack.Depth() != depthBefore+1 {
		t.Errorf("after l: stack depth = %d, want %d", p.stack.Depth(), depthBefore+1)
	}
	if p.stack.Peek().ID() != "stream" {
		t.Errorf("after l: top frame ID = %q, want %q", p.stack.Peek().ID(), "stream")
	}
}

func TestUpdate_GivenPlanError_ShouldPreserveLastStreamForLKey(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	lw, ch := frames.NewLineWriter()
	lw.Close()
	sf := frames.NewStreamFrame("terraform plan", ch, nil)
	p.lastStream = sf
	p.stack.Push(sf)

	p.Update(PlanResultMsg{Err: errors.New("plan failed")})

	if p.lastStream == nil {
		t.Error("lastStream should be preserved after plan error for l key access")
	}
}

func TestUpdate_WhenTheLogOfAnEarlierPlanEndsDuringTheNext_ShouldKeepTheRunningLogOpen(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.Activate(Input{})
	earlier := p.streamCh
	p.reset()
	p.Activate(Input{})
	if p.streamCh == earlier {
		t.Fatal("setup: the next plan did not open its own log")
	}

	p.Update(frames.StreamLineMsg{Stream: earlier, Line: "Interrupt received."})
	p.Update(frames.StreamDoneMsg{Stream: earlier})

	if p.lastStream.Quits(tea.KeyMsg{Type: tea.KeyCtrlC}) || p.stack.Peek() != p.lastStream || len(p.lastStream.Lines()) != 0 {
		t.Errorf("top frame = %q with %q; want the running log untouched", p.stack.Peek().ID(), p.lastStream.Lines())
	}
}

func TestUpdate_WhenStreamLineMsgArrives_ShouldAddItToTheLog(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	lw, ch := frames.NewLineWriter()
	p.lastStream = frames.NewStreamFrame("terraform plan", ch, nil)

	_, cmd := p.Update(frames.StreamLineMsg{Stream: ch, Line: "output line"})
	if cmd == nil {
		t.Fatal("Update(StreamLineMsg) should wait for the next line")
	}
	if got := p.lastStream.Lines(); len(got) != 1 || got[0] != "output line" {
		t.Errorf("log = %q, want the line", got)
	}
	lw.Close()
}

func TestUpdate_WhenStreamMsgArrivesAfterAReset_ShouldStopReading(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	lw, ch := frames.NewLineWriter()
	p.lastStream = frames.NewStreamFrame("terraform plan", ch, nil)
	p.reset()

	for _, msg := range []tea.Msg{frames.StreamLineMsg{Stream: ch, Line: "late"}, frames.StreamDoneMsg{Stream: ch}} {
		if _, cmd := p.Update(msg); cmd != nil {
			t.Errorf("Update(%T) after a reset returned a command", msg)
		}
	}
	lw.Close()
}

func TestHandleContextChanged_WhenOnlyPinsChange_ShouldPreserveUIUntilThePlanRunsAgain(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	summary := &sdk.PlanSummary{}
	p.Update(PlanResultMsg{Summary: summary})

	h.InvalidatePlan()
	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{
		Prev:   &sdk.Context{Pins: []string{"a"}},
		Next:   &sdk.Context{Pins: []string{"a", "b"}},
		Reason: sdk.ContextPinsChanged,
	})
	if cmd != nil {
		t.Error("HandleContextChanged returned non-nil cmd")
	}
	if p.Summary() != summary {
		t.Error("summary should be preserved on pin-only change (UI state intact)")
	}
	if p.Activate(Input{}); !p.Busy() {
		t.Error("Activate() after the pin change did not plan again")
	}
}

func TestHandleContextChanged_WhenOnlyPinsChangeWithPinnedOnly_ShouldRefilter(t *testing.T) {
	svc := &sdktest.MockService{}
	p, h := newTestPluginWithHarness(svc)
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_s3_bucket.a"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "aws_s3_bucket.b"}, Action: sdk.ActionCreate},
		},
		ToCreate: 2,
	}
	// Both pinned: the pinned-only view shows both rows.
	h.Ctx.Pins = []string{"aws_s3_bucket.a", "aws_s3_bucket.b"}
	p.list.SetItems(p.summary.Changes, 0)
	pressList(p, tea.KeyCtrlP)
	if len(p.list.Shown()) != 2 {
		t.Fatalf("precondition: pinned-only view should show 2 rows, got %d", len(p.list.Shown()))
	}

	// User unpins b; the app fires a pins-only ContextChangedEvent.
	h.Ctx.Pins = []string{"aws_s3_bucket.a"}
	p.HandleContextChanged(sdk.ContextChangedEvent{
		Prev:   &sdk.Context{Pins: []string{"aws_s3_bucket.a", "aws_s3_bucket.b"}},
		Next:   &sdk.Context{Pins: []string{"aws_s3_bucket.a"}},
		Reason: sdk.ContextPinsChanged,
	})

	if len(p.list.Shown()) != 1 {
		t.Fatalf("pinned-only view should refilter to 1 row after unpin, got %d", len(p.list.Shown()))
	}
	if p.list.Shown()[0].Resource.Address != "aws_s3_bucket.a" {
		t.Errorf("remaining row = %q, want aws_s3_bucket.a", p.list.Shown()[0].Resource.Address)
	}
}

// The App's unpin of addresses the plan no longer changes leaves the plan and its
// assessment current, held or pending, and shows every change of that plan.
func TestHandleContextChanged_GivenPrunedPinsWithPinnedOnly_ShouldStayCurrentAndShowEveryChange(t *testing.T) {
	for _, tc := range []struct {
		name string
		held *sdk.PolicyAssessment
	}{
		{"held assessment", &sdk.PolicyAssessment{Status: sdk.AssessmentComplete}},
		{"pending assessment", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, h := newTestPluginWithHarness(&sdktest.MockService{})
			p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{
				Changes: []sdk.PlanChange{
					{Resource: sdk.Resource{Address: "aws_s3_bucket.a"}, Action: sdk.ActionCreate},
					{Resource: sdk.Resource{Address: "aws_s3_bucket.b"}, Action: sdk.ActionCreate},
				},
				ToCreate: 2,
			}})
			h.Ctx.Pins = []string{"aws_s3_bucket.a", "aws_s3_bucket.unchanged"}
			pressList(p, tea.KeyCtrlP)
			p.list.SetFilter("bucket.a")
			if len(p.list.Shown()) != 1 {
				t.Fatalf("precondition: the filtered pinned-only view should show 1 row, got %d", len(p.list.Shown()))
			}
			if tc.held != nil {
				p.setAssessment(tc.held)
			}
			p.assessing = tc.held == nil

			h.Ctx.Pins = []string{"aws_s3_bucket.a"}
			p.HandleContextChanged(sdk.ContextChangedEvent{
				Prev:   &sdk.Context{Pins: []string{"aws_s3_bucket.a", "aws_s3_bucket.unchanged"}},
				Next:   &sdk.Context{Pins: []string{"aws_s3_bucket.a"}},
				Reason: sdk.ContextPinsPruned,
			})

			if p.assessment != tc.held {
				t.Errorf("assessment = %v after the plan's own prune, want %v", p.assessment, tc.held)
			}
			if p.assessing != (tc.held == nil) {
				t.Errorf("assessing = %v after the plan's own prune, want %v", p.assessing, tc.held == nil)
			}
			if p.list.PinnedOnly() || p.list.Filter() != "" || len(p.list.Shown()) != 2 {
				t.Errorf("pinnedOnly=%v filter=%q rows=%v, want every change without a filter", p.list.PinnedOnly(), p.list.Filter(), p.list.Shown())
			}
			if findApplyRequest(p.requestApply()) == nil {
				t.Error("no apply request after the plan's own prune, want the plan current")
			}
		})
	}
}

var typedTarget = sdk.TypedFlags{"-target=aws_s3_bucket.a"}

// Pins the plan ran with can be gone from the screen, so a plan with targets
// names its scope itself.
func TestView_GivenPlanWithChanges_ShouldLabelATargetedRun(t *testing.T) {
	summary := &sdk.PlanSummary{Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_s3_bucket.a"}, Action: sdk.ActionUpdate}}, ToUpdate: 1}
	for _, tc := range []struct {
		name   string
		pins   []string
		typed  sdk.TypedFlags
		left   []string
		filter string
		want   bool
	}{
		{"every pin pruned", []string{"aws_s3_bucket.gone"}, nil, nil, "", true},
		{"pin left", []string{"aws_s3_bucket.a"}, nil, []string{"aws_s3_bucket.a"}, "", true},
		{"-target flag", nil, typedTarget, nil, "", true},
		{"filter hides every change", []string{"aws_s3_bucket.gone"}, nil, nil, "nomatch", true},
		{"whole infrastructure", nil, nil, nil, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, h := newTestPluginWithHarness(&sdktest.MockService{})
			defer p.Shutdown()
			h.Ctx.Pins = tc.pins
			h.Ctx.Typed = tc.typed
			p.Activate(Input{})
			p.Update(PlanResultMsg{Summary: summary})
			h.Ctx.Pins = tc.left
			p.list.SetFilter(tc.filter)

			view := p.View(120, 40)

			if got := strings.Contains(view, "[targeted]"); got != tc.want {
				t.Fatalf("[targeted] shown = %v, want %v:\n%s", got, tc.want, view)
			}
		})
	}
}

// A targeted plan says nothing about the resources outside its targets, and the
// App unpins the targets of a clean one, so the view must carry the scope.
func TestView_GivenCleanTargetedPlan_ShouldNotClaimTheInfrastructureIsUpToDate(t *testing.T) {
	for _, tc := range []struct {
		name string
		pins []string
		want string
	}{
		{"targeted", []string{"aws_s3_bucket.a"}, "No changes to the targeted resources"},
		{"whole infrastructure", nil, "Infrastructure is up-to-date"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, h := newTestPluginWithHarness(&sdktest.MockService{})
			defer p.Shutdown()
			h.Ctx.Pins = tc.pins
			p.Activate(Input{})
			p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{}})
			h.Ctx.Pins = nil
			p.HandleContextChanged(sdk.ContextChangedEvent{Next: h.Ctx, Reason: sdk.ContextPinsPruned})

			view := p.View(120, 40)

			if !strings.Contains(view, tc.want) {
				t.Fatalf("view = %q, want %q", view, tc.want)
			}
			if tc.pins != nil && strings.Contains(view, "Infrastructure is up-to-date") {
				t.Fatalf("a targeted plan claims the whole infrastructure: %q", view)
			}
		})
	}
}

func TestView_GivenALoadedPlan_ShouldSayItIsTargetedOnlyWhenIncomplete(t *testing.T) {
	const verdict = "No changes to the targeted resources. Other resources may have changes."
	changes := []sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_s3_bucket.a"}, Action: sdk.ActionUpdate}}
	for _, tc := range []struct {
		name    string
		summary *sdk.PlanSummary
		typed   sdk.TypedFlags
		want    string
	}{
		{"incomplete and clean", &sdk.PlanSummary{Preseeded: true, Incomplete: true}, nil, verdict},
		{"incomplete with a change", &sdk.PlanSummary{Preseeded: true, Incomplete: true, Changes: changes, ToUpdate: 1}, nil, "[targeted]"},
		{"complete and clean", &sdk.PlanSummary{Preseeded: true}, typedTarget, "Infrastructure is up-to-date"},
		{"complete with a change", &sdk.PlanSummary{Preseeded: true, Changes: changes, ToUpdate: 1}, typedTarget, "aws_s3_bucket.a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, h := newTestPluginWithHarness(&sdktest.MockService{})
			defer p.Shutdown()
			h.Ctx.Typed = tc.typed
			p.Activate(Input{})
			p.Update(PlanResultMsg{Summary: tc.summary})

			view := ansi.Strip(p.View(120, 40))

			if !strings.Contains(view, tc.want) {
				t.Fatalf("view = %q, want %q", view, tc.want)
			}
			if !tc.summary.Incomplete && (strings.Contains(view, "[targeted]") || strings.Contains(view, verdict)) {
				t.Fatalf("a complete loaded plan is called targeted: %q", view)
			}
		})
	}
}

var _ sdk.StderrEmitter = (*Plugin)(nil)

// drainActivate executes the Activate cmd batch and feeds every plan result
// message back through Update, returning the settled plugin.
func drainActivate(t *testing.T, p *Plugin, input Input) *Plugin {
	t.Helper()
	cmd := p.Activate(input)
	if cmd == nil {
		t.Fatal("Activate returned nil cmd")
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("Activate cmd returned %T, want tea.BatchMsg", msg)
	}
	updated := p
	for _, sub := range batch {
		if sub == nil {
			continue
		}
		switch m := sub().(type) {
		case PlanResultMsg:
			res, _ := updated.Update(m)
			updated = res.(*Plugin)
		case planJSONMsg:
			res, _ := updated.Update(m)
			updated = res.(*Plugin)
		}
	}
	return updated
}

func TestShutdown_GivenAUserPlanFile_ShouldKeepIt(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	planPath := filepath.Join(t.TempDir(), "user.tfplan")
	if err := os.WriteFile(planPath, []byte("plan-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	p.planFile = sdk.NewUserPlanFile(planPath)

	p.Shutdown()

	if _, err := os.Stat(planPath); err != nil {
		t.Errorf("user plan file removed by Shutdown; err=%v", err)
	}
}

func TestActivate_GivenAUserPlanFile_WhenReplanning_ShouldKeepIt(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	userPath := filepath.Join(t.TempDir(), "user.tfplan")
	if err := os.WriteFile(userPath, []byte("plan-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	p.planFile = sdk.NewUserPlanFile(userPath)

	p = drainActivate(t, p, Input{})

	if p.planFile.Path() == userPath {
		t.Errorf("re-plan writes over the user's plan file %q", userPath)
	}
	if _, err := os.Stat(userPath); err != nil {
		t.Errorf("re-plan removed the user's plan file: %v", err)
	}
}

// TestPlugin_WhenRunSettles_ShouldKeepASingleListFrame guards the q-leaves-Plan
// contract: the stack root is the list frame, so a second list frame on top
// makes the first q a no-op that only drops the duplicate.
func TestPlugin_WhenRunSettles_ShouldKeepASingleListFrame(t *testing.T) {
	changes := []sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate}}
	tests := []struct {
		name string
		json bool
		step func(p *Plugin)
	}{
		{
			name: "plan completed",
			step: func(p *Plugin) { p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: changes}}) },
		},
		{
			name: "plan failed",
			step: func(p *Plugin) { p.Update(PlanResultMsg{Err: errors.New("boom")}) },
		},
		{
			name: "json run started",
			json: true,
			step: func(*Plugin) {},
		},
		{
			name: "json completed",
			json: true,
			step: func(p *Plugin) {
				p.Update(planJSONMsg{Summary: &sdk.PlanSummary{}, Data: []byte(`{"resource_changes":[]}`)})
			},
		},
		{
			name: "json failed",
			json: true,
			step: func(p *Plugin) { p.Update(planJSONMsg{Err: errors.New("boom")}) },
		},
		{
			name: "json unreadable",
			json: true,
			step: func(p *Plugin) { p.Update(planJSONMsg{Data: []byte("not json"), Err: errors.New("not a plan")}) },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newTestPlugin(&sdktest.MockService{})
			p.Activate(Input{JSON: tt.json})
			tt.step(p)

			if got := p.Stack().Depth(); got != 1 {
				t.Errorf("Stack().Depth() = %d, want 1", got)
			}
			if id := p.Stack().Peek().ID(); id != "list" {
				t.Errorf("top frame = %q, want list", id)
			}
		})
	}
}

// TestPlugin_WhenStaleReplanEndsWithoutAPlan_ShouldReplanInsteadOfApplying
// guards #176: a failed replan leaves planFile pointing at a path
// terraform never wrote, so the next apply request must plan again rather than
// hand that path to Apply.
func TestPlugin_WhenStaleReplanEndsWithoutAPlan_ShouldReplanInsteadOfApplying(t *testing.T) {
	tests := []struct {
		name string
		end  func(p *Plugin)
	}{
		{name: "error", end: func(p *Plugin) { p.Update(PlanResultMsg{Err: errors.New("boom")}) }},
	}
	changes := []sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate}}
	for _, tt := range tests {
		for _, request := range []string{"requestApply", "requestAutoApply"} {
			t.Run(tt.name+"/"+request, func(t *testing.T) {
				svc := &sdktest.MockService{
					PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
						return &sdk.PlanSummary{Changes: changes}, nil
					},
				}
				p, h := newTestPluginWithHarness(svc)
				p.planFile = sdk.NewUserPlanFile("/tmp/tfui-stale.tfplan")
				p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: changes}})
				h.InvalidatePlan()

				p.requestAutoApply()
				tt.end(p)
				if p.status != sdk.StatusError {
					t.Fatalf("status = %v after the replan ended, want Error", p.status)
				}

				apply := p.requestApply
				if request == "requestAutoApply" {
					apply = p.requestAutoApply
				}
				cmd := apply()
				if cmd == nil {
					t.Fatalf("%s() after a replan that produced no plan returned nil cmd, want a replan", request)
				}
				if p.status != sdk.StatusLoading {
					t.Errorf("status = %v, want Loading: the request must replan", p.status)
				}
				drainAndAssertNoApply(t, cmd)
			})
		}
	}
}

func TestListFrame_WhenEnterPressedWhileIdle_ShouldPlan(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})

	if cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter}); cmd == nil || p.Status() != sdk.StatusLoading {
		t.Errorf("cmd = %t, status = %v; want a plan to run", cmd != nil, p.Status())
	}
}

func TestPlugin_Reopen_ShouldPlanOnlyWithoutACurrentPlan(t *testing.T) {
	for name, tc := range map[string]struct {
		prepare func(p *Plugin, h *sdktest.PluginDepsHarness)
		plans   bool
	}{
		"current": {func(*Plugin, *sdktest.PluginDepsHarness) {}, false},
		"pinned":  {func(_ *Plugin, h *sdktest.PluginDepsHarness) { h.InvalidatePlan() }, false},
		"invalidated": {func(p *Plugin, h *sdktest.PluginDepsHarness) {
			h.InvalidatePlan()
			p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
		}, true},
		"failed": {func(p *Plugin, _ *sdktest.PluginDepsHarness) {
			p.Update(PlanResultMsg{Err: errors.New("plan failed")})
		}, true},
	} {
		t.Run(name, func(t *testing.T) {
			p, h := newTestPluginWithHarness(&sdktest.MockService{})
			p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{}})
			tc.prepare(p, h)

			cmd := p.Reopen()

			if cmd == nil {
				t.Fatal("Reopen() = nil, want an assessment or a plan")
			}
			if got := p.Status() == sdk.StatusLoading; got != tc.plans {
				t.Errorf("plan started = %t, want %t", got, tc.plans)
			}
		})
	}
}

const (
	failedPlanNotice = "Plan failed: terraform hit an error, so changes may be missing."
	failedPlanReason = "terraform cannot apply a plan that failed"
)

// erroredSummary is a loaded plan that failed, as terraform writes one: errored and incomplete.
func erroredSummary(addresses ...string) *sdk.PlanSummary {
	summary := &sdk.PlanSummary{Preseeded: true, Incomplete: true, Errored: true}
	for _, address := range addresses {
		summary.Changes = append(summary.Changes, sdk.PlanChange{Resource: sdk.Resource{Address: address}, Action: sdk.ActionCreate})
		summary.ToCreate++
	}
	return summary
}

func TestView_GivenALoadedPlanThatFailed_ShouldSaySoAndNeverCallItTargetedOrUpToDate(t *testing.T) {
	for _, tc := range []struct {
		name    string
		summary *sdk.PlanSummary
		typed   sdk.TypedFlags
		filter  string
		height  int
		shown   string
	}{
		{"no changes", erroredSummary(), nil, "", 40, ""},
		{"no changes, -target", erroredSummary(), typedTarget, "", 40, ""},
		{"one change", erroredSummary("aws_s3_bucket.a"), nil, "", 40, "aws_s3_bucket.a"},
		{"one change, -target", erroredSummary("aws_s3_bucket.a"), typedTarget, "", 40, "aws_s3_bucket.a"},
		{"filter hides the change", erroredSummary("aws_s3_bucket.a"), nil, "nomatch", 40, "No matching changes."},
		{"short pane", erroredSummary("aws_s3_bucket.a", "aws_s3_bucket.b"), nil, "", 3, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, h := newTestPluginWithHarness(&sdktest.MockService{})
			defer p.Shutdown()
			h.Ctx.Typed = tc.typed
			p.Activate(Input{})
			p.Update(PlanResultMsg{Summary: tc.summary})
			p.list.SetFilter(tc.filter)

			view := ansi.Strip(p.View(120, tc.height))

			for _, want := range []string{failedPlanNotice, tc.shown} {
				if !strings.Contains(view, want) {
					t.Errorf("view lacks %q:\n%s", want, view)
				}
			}
			for _, unwanted := range []string{"[targeted]", "targeted resources", "up-to-date"} {
				if strings.Contains(view, unwanted) {
					t.Errorf("view says %q:\n%s", unwanted, view)
				}
			}
		})
	}
}

func TestView_GivenALoadedPlanThatFailed_ShouldKeepTheRowBadgesWithoutAnOverallRisk(t *testing.T) {
	for _, tc := range []struct {
		filter, want string
	}{
		{"", "aws_db_instance.main [HIGH]"},
		{"nomatch", "No matching changes."},
	} {
		t.Run("filter "+tc.filter, func(t *testing.T) {
			p, _ := newTestPluginWithHarness(&sdktest.MockService{})
			defer p.Shutdown()
			p.Activate(Input{})
			p.Update(PlanResultMsg{Summary: erroredSummary("aws_db_instance.main")})
			assessment := classifiedAt(sdk.RiskHigh)
			p.assessing = false
			p.setAssessment(&assessment)
			p.list.SetFilter(tc.filter)

			view := ansi.Strip(p.View(120, 40))

			if !strings.Contains(view, tc.want) {
				t.Errorf("view lacks %q:\n%s", tc.want, view)
			}
			if strings.Contains(view, "Overall risk") {
				t.Errorf("view rates the whole plan:\n%s", view)
			}
		})
	}
}

func TestView_GivenAFailedPlanInAShortPane_ShouldKeepThatItFailed(t *testing.T) {
	const (
		failed = "Plan failed: "
		none   = "No matching changes."
	)
	for _, tc := range []struct {
		name          string
		width, height int
		filter        string
		want          []string
	}{
		{"filter matching nothing", 80, 3, "xyz", []string{failed, "ᗊ: xyz", none}},
		{"narrow, filter matching nothing", 40, 3, "xyz", []string{failed, "ᗊ: xyz", none}},
		{"filter matching", 80, 3, "terraform", []string{failed, "ᗊ: terraform", "terraform_data.a"}},
		{"narrow, filter matching", 40, 3, "terraform", []string{failed, "ᗊ: terraform", "terraform_data.a"}},
		{"narrow with room for the whole notice", 40, 4, "terraform", []string{failed, "changes may be missing.", "ᗊ: terraform", "terraform_data.a"}},
		{"2 rows, filter matching nothing", 40, 2, "xyz", []string{failed, "ᗊ: xyz"}},
		{"2 rows, no filter", 40, 2, "", []string{failed, "terraform_data.a"}},
		{"1 row, filter matching nothing", 80, 1, "xyz", []string{failed}},
		{"1 row, filter matching", 80, 1, "terraform", []string{failed}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := newTestPluginWithHarness(&sdktest.MockService{})
			defer p.Shutdown()
			p.Activate(Input{})
			p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Preseeded: true, Incomplete: true, Errored: true, ToCreate: 1,
				Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "terraform_data.a"}, Action: sdk.ActionCreate}}}})
			p.list.SetFilter(tc.filter)

			view := ansi.Strip(p.View(tc.width, tc.height))
			rows := strings.Split(view, "\n")

			if len(rows) != len(tc.want) {
				t.Fatalf("drew %d rows, want %d:\n%s", len(rows), len(tc.want), view)
			}
			for i, want := range tc.want {
				if !strings.Contains(rows[i], want) || ansi.StringWidth(rows[i]) > tc.width {
					t.Errorf("row %d = %q, want %q within %d cells", i+1, rows[i], want, tc.width)
				}
			}
		})
	}
}

func TestRunPlan_ShouldPlanThePinsAndThenTheTargetsOfTheCommandLine(t *testing.T) {
	svc := &sdktest.MockService{}
	p, h := newTestPluginWithHarness(svc)
	h.Ctx.Pins, h.Ctx.Typed = sdk.Pins{"aws_s3_bucket.logs"}, sdk.TypedFlags{"-target=aws_instance.web"}

	drainActivate(t, p, Input{})

	if len(svc.PlanCalls) != 1 {
		t.Fatalf("plans = %d, want 1", len(svc.PlanCalls))
	}
	assertTargets(t, svc.PlanCalls[0].Targets, []string{"aws_s3_bucket.logs", "aws_instance.web"})
}

func TestOutputPort_GivenTheResultOfARun_ShouldExitAsTerraformDoes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		summary *sdk.PlanSummary
		err     error
		code    int
		stderr  string
	}{
		{"changes", jsonSummary(), nil, 2, ""},
		{"no changes", &sdk.PlanSummary{}, nil, 0, ""},
		{"failed", nil, errors.New("plan failed"), 1, "plan failed\n"},
	} {
		for _, json := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s json=%t", tc.name, json), func(t *testing.T) {
				p := newTestPlugin(&sdktest.MockService{
					PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) { return tc.summary, tc.err },
					PlanJSONFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
						return tc.summary, nil, tc.err
					},
				})
				if code := p.ExitCode(); code != 0 {
					t.Errorf("ExitCode() before the run = %d, want 0", code)
				}
				assertStdout(t, p, "")

				drainActivate(t, p, Input{JSON: json})

				if code := p.ExitCode(); code != tc.code {
					t.Errorf("ExitCode() = %d, want %d", code, tc.code)
				}
				if got := string(p.Stderr()); got != tc.stderr {
					t.Errorf("Stderr() = %q, want %q", got, tc.stderr)
				}
			})
		}
	}
}

// The replan after a pin change shows a plan the user has not reviewed, so it must
// not apply until a fresh request on that plan.
func TestApplyRequest_GivenAStalePlan_ShouldReplanAndApplyOnlyOnAnotherRequest(t *testing.T) {
	for key, autoApprove := range map[string]bool{"a": false, "A": true} {
		t.Run(key, func(t *testing.T) {
			p := newStalePlugin()

			cmd := pressKeys(p, key)

			if cmd == nil || !p.Busy() {
				t.Fatalf("command = %t, Busy() = %t; want a replan", cmd != nil, p.Busy())
			}
			drainAndAssertNoApply(t, cmd)
			if calls := p.Svc.(*sdktest.MockService).PlanCalls; len(calls) != 1 {
				t.Errorf("plan calls = %d, want the replan", len(calls))
			}
			_, cmd = p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: twoChanges()}})
			if req := findApplyRequest(cmd); req != nil {
				t.Fatalf("request = %+v after the replan, want the new plan shown without applying", *req)
			}
			if view := p.View(80, 24); !strings.Contains(view, reviewNoticeText) {
				t.Errorf("want the review notice:\n%s", view)
			}

			assertAppliesSavedPlan(t, p, pressKeys(p, key), autoApprove)
		})
	}
}

func TestConfigure(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	if err := p.Configure(map[string]interface{}{"key": "value"}); err != nil {
		t.Errorf("Configure() = %v, want nil", err)
	}
}

func TestView_GivenAResultWithoutASummary_ShouldSayNothingChanges(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.Update(PlanResultMsg{})

	if view := p.View(80, 24); !strings.Contains(view, "No changes. Infrastructure is up-to-date.") {
		t.Errorf("View() = %q, want no changes", view)
	}
}

func TestViewDefaultStatus(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.Status(99) // invalid status

	view := p.View(80, 24)
	if view != "" {
		t.Errorf("View(invalid status) = %q, want empty", view)
	}
}

func TestView_GivenAnOpenFilter_ShouldOfferNoActions(t *testing.T) {
	p, _ := newPlanPluginWithChanges(twoChanges())
	pressKeys(p, "/")

	view := ansi.Strip(p.View(80, 20))

	if !strings.Contains(view, "aws_instance.a") || strings.Contains(view, "taint") || strings.Contains(view, "apply") {
		t.Errorf("want the list without the actions whose keys are text:\n%s", view)
	}
}

func TestNew(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)

	if p.ID() != "plan" {
		t.Errorf("ID() = %q, want %q", p.ID(), "plan")
	}
	if p.Name() != "Plan" {
		t.Errorf("Name() = %q, want %q", p.Name(), "Plan")
	}
	if p.Description() != "Review terraform plan changes" {
		t.Errorf("Description() = %q, want %q", p.Description(), "Review terraform plan changes")
	}
	if p.Ready() {
		t.Error("Ready() = true before data loads, want false")
	}
}

func TestCountable(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)

	var c sdk.Countable = p
	filtered, total := c.Count()
	if filtered != 0 || total != 0 {
		t.Errorf("Count() = (%d, %d), want (0, 0) when no summary", filtered, total)
	}

	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}}, {Resource: sdk.Resource{Address: "b"}}},
	}
	p.list.SetItems(p.summary.Changes, 0)
	filtered, total = c.Count()
	if filtered != 2 || total != 2 {
		t.Errorf("Count() = (%d, %d), want (2, 2)", filtered, total)
	}
}

func TestUpdatePlanResultError(t *testing.T) {
	svc := &sdktest.MockService{}
	p := newTestPlugin(svc)
	p.status = sdk.StatusLoading

	result, cmd := p.Update(PlanResultMsg{Summary: nil, Err: errors.New("terraform error")})
	if cmd != nil {
		t.Errorf("Update(PlanResultMsg) cmd = %v, want nil", cmd)
	}

	updated := result.(*Plugin)
	if updated.status != sdk.StatusError {
		t.Errorf("status = %v, want sdk.StatusError", updated.status)
	}
	if updated.errMsg != "terraform error" {
		t.Errorf("errMsg = %q, want %q", updated.errMsg, "terraform error")
	}
}

func TestActivate_GivenPlanRuns_ShouldPassPlanFileToService(t *testing.T) {
	svc := &sdktest.MockService{
		PlanFn: func(_ context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return &sdk.PlanSummary{}, nil
		},
	}
	p := newTestPlugin(svc)

	cmd := p.Activate(Input{})
	// Drain the batch so the underlying Plan call executes.
	if cmd == nil {
		t.Fatal("Activate() returned nil cmd")
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, sub := range batch {
			if sub != nil {
				_ = sub()
			}
		}
	}

	if len(svc.PlanCalls) == 0 {
		t.Fatal("expected at least one Plan call")
	}
	got := svc.PlanCalls[0]
	if got.PlanFile == "" {
		t.Error("PlanOptions.PlanFile = empty, want non-empty plan-file path")
	}
	if !strings.Contains(got.PlanFile, "tfui") || !strings.HasSuffix(got.PlanFile, ".tfplan") {
		t.Errorf("PlanOptions.PlanFile = %q, want path containing 'tfui' and ending in '.tfplan'", got.PlanFile)
	}
}

func TestUpdate_GivenAResetRun_WhenItsResultArrivesLate_ShouldIgnoreIt(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.Activate(Input{})
	late := PlanResultMsg{Summary: &sdk.PlanSummary{ToUpdate: 1}, run: p.run}
	p.reset()

	if _, cmd := p.Update(late); cmd != nil || p.Status() != sdk.StatusIdle {
		t.Errorf("cmd = %t, status = %v; want the old result dropped", cmd != nil, p.Status())
	}
}

func TestHandleContextChanged_GivenARunningPlan_ShouldDropItsResultAndKeepItsFolderUntilItEnds(t *testing.T) {
	for name, quits := range map[string]bool{"terraform ends": false, "tfui quits first": true} {
		t.Run(name, func(t *testing.T) {
			started, release := make(chan string), make(chan struct{})
			p, h := newTestPluginWithHarness(&sdktest.MockService{PlanFn: func(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
				started <- opts.PlanFile
				<-release
				return &sdk.PlanSummary{}, os.WriteFile(opts.PlanFile, []byte("plan"), 0o600)
			}})
			run := p.Activate(Input{})().(tea.BatchMsg)[0]
			result := make(chan tea.Msg, 1)
			go func() { result <- run() }()
			folder := filepath.Dir(<-started)
			gone := func() bool { _, err := os.Stat(folder); return errors.Is(err, os.ErrNotExist) }

			next := *h.Ctx
			next.Workspace = sdk.NewWorkspace("next")
			p.HandleContextChanged(sdk.ContextChangedEvent{Prev: h.Ctx, Next: &next, Reason: sdk.ContextSwitched})

			if gone() {
				t.Error("the folder is gone while terraform writes to it")
			}
			if quits {
				p.Shutdown()
				if !gone() {
					t.Error("the folder outlives tfui")
				}
			}
			close(release)
			late := (<-result).(PlanResultMsg)
			if !quits && late.Err != nil {
				t.Errorf("terraform failed: %v", late.Err)
			}
			for deadline := time.Now().Add(2 * time.Second); !gone(); time.Sleep(time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatal("the folder is still there after the run")
				}
			}
			if p.Update(late); p.Status() != sdk.StatusIdle {
				t.Errorf("status = %v, want the result dropped", p.Status())
			}
		})
	}
}

func TestHandleLockCleared_GivenARunningPlan_ShouldLetItGoOn(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.Activate(Input{})

	p.HandleLockCleared(sdk.LockClearedEvent{})

	if !p.Busy() {
		t.Error("the plan was dropped")
	}
}

func TestHandleContextChanged_GivenARunningPlan_WhenThePinsChange_ShouldShowItButNotApplyIt(t *testing.T) {
	summary := &sdk.PlanSummary{ToCreate: 1, Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate}}}
	p, _, h := newAssessedPlugin(t, summary, allHigh(summary))
	result := p.Activate(Input{})().(tea.BatchMsg)[0]()

	p.HandleContextChanged(sdk.ContextChangedEvent{Prev: h.Ctx, Next: h.Ctx.WithPins(sdk.Pins{"aws_instance.web"}), Reason: sdk.ContextPinsChanged})
	_, next := p.Update(result)

	var completed []sdk.PlanCompletedEvent
	drainAssessmentPlan(t, p, next, &completed)
	if p.Status() != sdk.StatusDone || len(completed) != 0 {
		t.Errorf("status = %v, %d completions; want the plan shown and not reviewed", p.Status(), len(completed))
	}
}

func TestPlanResultMsg_Ended_ShouldNameThePluginAndTheError(t *testing.T) {
	failure := errors.New("failed")

	if id, err := (PlanResultMsg{Err: failure}).Ended(); id != "plan" || !errors.Is(err, failure) {
		t.Errorf("Ended() = %q, %v; want plan and the error", id, err)
	}
}

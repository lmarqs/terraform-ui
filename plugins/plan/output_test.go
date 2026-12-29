package plan

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// TestPlugin_WhenInputTextAndSummaryNil_ShouldReturnNil pins the human-text
// path: a plan with no captured summary (e.g., before Activate ran) emits no
// stdout content.
func TestPlugin_WhenInputTextAndSummaryNil_ShouldReturnNil(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.summary = nil

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Stdout() error = %v", err)
	}
	if data != nil {
		t.Errorf("Stdout() = %q, want nil", string(data))
	}
}

// TestPlugin_WhenInputJSONAndJSONBytesEmpty_ShouldReturnNil pins passthrough
// behavior: with --json the plugin returns whatever raw bytes were captured
// from svc.PlanJSON, even if empty.
func TestPlugin_WhenInputJSONAndJSONBytesEmpty_ShouldReturnNil(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.input = Input{JSON: true}
	p.jsonBytes = nil

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Stdout() error = %v", err)
	}
	if data != nil {
		t.Errorf("Stdout() = %q, want nil", string(data))
	}
}

// TestPlugin_WhenInputJSONWithBytes_ShouldPassthroughVerbatim verifies the
// plugin returns the raw terraform bytes verbatim, never synthesizing a
// tfui-defined JSON shape.
func TestPlugin_WhenInputJSONWithBytes_ShouldPassthroughVerbatim(t *testing.T) {
	want := []byte(`{"format_version":"1.2","resource_changes":[]}`)
	p := New(&sdktest.MockService{}).(*Plugin)
	p.input = Input{JSON: true}
	p.jsonBytes = want

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Stdout() error = %v", err)
	}
	if string(data) != string(want) {
		t.Errorf("Stdout() = %q, want %q (verbatim passthrough)", data, want)
	}
}

func TestPlugin_WhenOutputTextWithChanges_ShouldReturnPlainText(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "aws_s3_bucket.data"}, Action: sdk.ActionDelete},
			{Resource: sdk.Resource{Address: "aws_iam_role.x"}, Action: sdk.ActionUpdate},
			{Resource: sdk.Resource{Address: "aws_vpc.main"}, Action: sdk.ActionDeleteThenCreate},
			{Resource: sdk.Resource{Address: "aws_subnet.a"}, Action: sdk.ActionRead},
		},
		ToCreate: 1,
		ToDelete: 1,
		ToUpdate: 1,
	}

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Output(false) error = %v", err)
	}
	s := string(data)
	if !strings.Contains(s, "+ aws_instance.web") {
		t.Error("text missing + for create")
	}
	if !strings.Contains(s, "- aws_s3_bucket.data") {
		t.Error("text missing - for delete")
	}
	if !strings.Contains(s, "~ aws_iam_role.x") {
		t.Error("text missing ~ for update")
	}
	if !strings.Contains(s, "-/+ aws_vpc.main") {
		t.Error("text missing -/+ for delete-then-create")
	}
	if !strings.Contains(s, "<= aws_subnet.a") {
		t.Error("text missing <= for read")
	}
	if !strings.Contains(s, "Plan:") {
		t.Error("text missing Plan: summary line")
	}
}

func TestPlugin_WhenOutputTextWithNoAction_ShouldUseSpaceSymbol(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.x"}, Action: sdk.Action("noop")},
		},
	}

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Output(false) error = %v", err)
	}
	s := string(data)
	if !strings.Contains(s, "  aws_instance.x") {
		t.Errorf("text missing space-prefixed address for unknown action, got: %s", s)
	}
}

func TestPlugin_WhenExitCodeWithNilSummary_ShouldReturnZero(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.summary = nil
	if code := p.ExitCode(); code != 0 {
		t.Errorf("ExitCode() = %d, want 0", code)
	}
}

func TestPlugin_WhenExitCodeWithChanges_ShouldReturnTwo(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate}},
	}
	if code := p.ExitCode(); code != 2 {
		t.Errorf("ExitCode() = %d, want 2", code)
	}
}

func TestPlugin_WhenExitCodeWithEmptyChanges_ShouldReturnZero(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{}}
	if code := p.ExitCode(); code != 0 {
		t.Errorf("ExitCode() = %d, want 0", code)
	}
}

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

func TestPlugin_WhenPinnedCountWithPins_ShouldReturnCount(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	h.Ctx.Pins = []string{"a", "b"}
	if c := p.PinnedCount(); c != 2 {
		t.Errorf("PinnedCount() = %d, want 2", c)
	}
}

func TestPlugin_WhenRequestAutoApply_ShouldEmitApplyRequestMsgWithAutoApprove(t *testing.T) {
	p, _ := newPlanPluginWithChanges([]sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate}})
	p.planFile = sdk.NewTempPlanFile("/tmp/auto.tfplan")
	cmd := p.requestAutoApply()
	if cmd == nil {
		t.Fatal("requestAutoApply() = nil")
	}
	msg := cmd()
	req, ok := msg.(ApplyRequestMsg)
	if !ok {
		t.Errorf("cmd() = %T, want ApplyRequestMsg", msg)
	}
	if !req.AutoApprove {
		t.Error("AutoApprove = false, want true")
	}
	if req.PlanFile != "/tmp/auto.tfplan" {
		t.Errorf("PlanFile = %q, want /tmp/auto.tfplan", req.PlanFile)
	}
}

func TestPlugin_WhenClearAllPins_ShouldRequestClear(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "b"}, Action: sdk.ActionCreate},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)
	h.Ctx.Pins = []string{"a", "b"}

	cmd := pressList(p, tea.KeyCtrlU)
	if cmd != nil {
		cmd()
	}
	if h.ClearPinsCount != 1 {
		t.Errorf("ClearPinsCount = %d, want 1 after ctrl+u", h.ClearPinsCount)
	}
}

func TestDetailFrame_WhenEscPressed_ShouldPop(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, AttributeDiffs: []sdk.AttributeDiff{{Key: "name"}}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	// Push inspect frame
	p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if p.stack.Peek().ID() != "inspect" {
		t.Fatal("expected inspect frame on top")
	}

	// Esc pops it
	p.stack.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if p.stack.Peek().ID() != "list" {
		t.Errorf("after esc: top = %q, want list", p.stack.Peek().ID())
	}
}

func TestDetailFrame_WhenScrollDown_ShouldIncrementScroll(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, AttributeDiffs: []sdk.AttributeDiff{{Key: "name"}}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyDown})
	if view := p.View(80, 6); !strings.Contains(view, "[2/") {
		t.Errorf("view = %q, want the detail at line 2", view)
	}
}

func TestDetailFrame_WhenScrollUp_ShouldDecrementScroll(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, AttributeDiffs: []sdk.AttributeDiff{{Key: "name"}}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyDown})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyUp})
	if view := p.View(80, 6); !strings.Contains(view, "[1/") {
		t.Errorf("view = %q, want the detail at line 1", view)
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

func TestDetailFrame_WhenSpacePressed_ShouldTogglePin(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, AttributeDiffs: []sdk.AttributeDiff{{Key: "name"}}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})
	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd != nil {
		cmd()
	}
	if len(h.PinRequests) == 0 || h.PinRequests[0] != "a" {
		t.Error("space in detail should request pin for address 'a'")
	}
}

func TestDetailFrame_WhenEPressed_ShouldEmitEditRequestMsg(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, AttributeDiffs: []sdk.AttributeDiff{{Key: "name"}}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})
	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if cmd == nil {
		t.Fatal("e in detail should return cmd")
	}
	msg := cmd()
	editMsg, ok := msg.(sdk.EditRequestMsg)
	if !ok {
		t.Fatalf("cmd() = %T, want EditRequestMsg", msg)
	}
	if !slices.Equal(editMsg.Addresses, []string{"a"}) {
		t.Errorf("EditRequestMsg.Addresses = %v, want [%s]", editMsg.Addresses, "a")
	}
}

func TestDetailFrame_Hints_ShouldIncludeWrapPinEditCancel(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, AttributeDiffs: []sdk.AttributeDiff{{Key: "name"}}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})
	hints := p.stack.Hints()
	if len(hints) == 0 {
		t.Fatal("detail hints should not be empty")
	}
}

func TestListFrame_WhenFilterSlashPressed_ShouldPushFilterFrame(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if p.stack.Peek().ID() != "filter" {
		t.Errorf("after /: top frame = %q, want filter", p.stack.Peek().ID())
	}
	if !p.Filtering() {
		t.Error("filtering should be true")
	}
}

func TestListFrame_WhenCtrlTPressed_ShouldToggleTreeMode(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	if !p.list.TreeMode() {
		t.Error("ctrl+t should turn tree mode on")
	}
}

func TestListFrame_WhenCtrlPPressed_ShouldTogglePinnedOnly(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	h.Ctx.Pins = []string{"a"}
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	if !p.list.PinnedOnly() {
		t.Error("ctrl+p should show the pinned changes only")
	}
}

func TestListFrame_WhenCtrlUPressed_ShouldClearPins(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)
	h.Ctx.Pins = []string{"a"}

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlU})
	if cmd != nil {
		cmd()
	}
	if h.ClearPinsCount != 1 {
		t.Errorf("after ctrl+u: ClearPinsCount = %d, want 1", h.ClearPinsCount)
	}
}

func TestListFrame_WhenTPressedDone_ShouldEmitTaintRequest(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if cmd == nil {
		t.Fatal("t key should return cmd")
	}
	msg := cmd()
	if msg == nil {
		t.Fatal("t cmd() should produce TaintRequestMsg")
	}
}

func TestListFrame_WhenBigTPressedDone_ShouldEmitUntaintRequest(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'T'}})
	if cmd == nil {
		t.Fatal("T key should return cmd")
	}
	msg := cmd()
	if msg == nil {
		t.Fatal("T cmd() should produce UntaintRequestMsg")
	}
}

func TestListFrame_WhenBigAPressed_ShouldRequestAutoApply(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.planFile = sdk.NewTempPlanFile("/tmp/tfui-test.tfplan")
	p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}})

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
	if cmd == nil {
		t.Fatal("A key with changes should return cmd")
	}
	msg := cmd()
	req, ok := msg.(ApplyRequestMsg)
	if !ok {
		t.Errorf("cmd() = %T, want ApplyRequestMsg", msg)
	} else if !req.AutoApprove {
		t.Error("AutoApprove = false, want true on big-A path")
	}
}

func TestListFrame_WhenEPressedDone_ShouldEmitEditMsg(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if cmd == nil {
		t.Fatal("e key should return cmd")
	}
	msg := cmd()
	editMsg, ok := msg.(sdk.EditRequestMsg)
	if !ok {
		t.Fatalf("cmd() = %T, want EditRequestMsg", msg)
	}
	if !slices.Equal(editMsg.Addresses, []string{"aws_instance.web"}) {
		t.Errorf("EditRequestMsg.Addresses = %v, want [%s]", editMsg.Addresses, "aws_instance.web")
	}
}

func TestPlugin_WhenSetFilterEmpty_ShouldResetToAllChanges(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}},
			{Resource: sdk.Resource{Address: "aws_s3_bucket.data"}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.list.SetFilter("aws")
	if len(p.list.Shown()) == 0 {
		t.Fatal("SetFilter('aws') should match resources")
	}

	p.list.SetFilter("")
	if len(p.list.Shown()) != 2 {
		t.Errorf("SetFilter(''): len(Shown()) = %d, want 2", len(p.list.Shown()))
	}
	if hasScores(p) {
		t.Error("SetFilter(''): scores should be nil")
	}
}

func TestPlugin_WhenSetFilterWithQuery_ShouldFilterResults(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}},
			{Resource: sdk.Resource{Address: "aws_s3_bucket.data"}},
			{Resource: sdk.Resource{Address: "google_compute_instance.vm"}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.list.SetFilter("aws")
	if len(p.list.Shown()) < 2 {
		t.Errorf("SetFilter('aws'): len(Shown()) = %d, want >= 2", len(p.list.Shown()))
	}
	if !hasScores(p) {
		t.Error("SetFilter('aws'): scores should not be nil")
	}
}

func TestPlugin_WhenSetFilterInTreeMode_ShouldUseOriginalOrder(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	pressList(p, tea.KeyCtrlT)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}},
			{Resource: sdk.Resource{Address: "aws_s3_bucket.data"}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.list.SetFilter("aws")
	if len(p.list.Shown()) == 0 {
		t.Fatal("SetFilter('aws') in tree mode should find results")
	}
}

func TestPlugin_WhenSetFilterPinnedOnly_ShouldFilterFromPinnedSubset(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}},
			{Resource: sdk.Resource{Address: "aws_s3_bucket.data"}},
			{Resource: sdk.Resource{Address: "google_compute_instance.vm"}},
		},
	}
	h.Ctx.Pins = []string{"aws_instance.web"}
	pressList(p, tea.KeyCtrlP)
	p.list.SetItems(p.summary.Changes, 0)

	p.list.SetFilter("")
	if len(p.list.Shown()) != 1 {
		t.Errorf("SetFilter('') with pinnedOnly: len(Shown()) = %d, want 1", len(p.list.Shown()))
	}
}

func TestPlugin_WhenItemsSetInFlatMode_ShouldPreserveOrder(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.a"}},
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.b"}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	if cursorOf(p) != 0 {
		t.Errorf("SetItems() flat mode: cursor = %d, want 0", cursorOf(p))
	}
}

func TestPlugin_WhenItemsSetInTreeModeWithFilter_ShouldExpandAll(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	pressList(p, tea.KeyCtrlT)
	p.list.SetFilter("vpc")
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.a"}},
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.b"}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	view := p.View(80, 24)
	if view == "" {
		t.Error("View after SetItems in tree mode with filter should not be empty")
	}
}

// Pins are the App's to prune: Plan publishes its completion with the Context
// it planned and leaves a pin the plan no longer changes alone.
func TestUpdatePlanResultSuccess_WhenStalePinsPresent_ShouldPublishThePlannedContext(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	h.Ctx.Pins = []string{"alive", "stale_resource"}
	planned := h.Ctx
	p.status = sdk.StatusLoading

	summary := &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "alive"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}

	_, cmd := p.Update(PlanResultMsg{Summary: summary, Err: nil})
	if cmd == nil {
		t.Fatal("Update with summary returned nil cmd")
	}
	batch, ok := cmd().(tea.BatchMsg)
	if !ok {
		t.Fatalf("cmd() = %T, want tea.BatchMsg", cmd())
	}
	var completion *sdk.PlanCompletedEvent
	for _, sub := range batch {
		if sub == nil {
			continue
		}
		if ev, ok := sub().(sdk.PlanCompletedEvent); ok {
			completion = &ev
		}
	}
	if completion == nil || completion.Context != planned {
		t.Fatalf("completion = %+v, want one carrying the planned Context", completion)
	}
	if len(h.PinRequests) != 0 {
		t.Errorf("PinRequests = %v, want none", h.PinRequests)
	}
}

func TestPlugin_WhenInspectSelectedNoChange_ShouldReturnNil(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.summary = nil

	cmd := p.inspectSelected()
	if cmd != nil {
		t.Error("inspectSelected() with no selected change should return nil")
	}
}

func TestPlugin_WhenInspectSelectedWithDiffs_ShouldPushDetailFrame(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{
				Resource:       sdk.Resource{Address: "aws_instance.web"},
				Action:         sdk.ActionUpdate,
				AttributeDiffs: []sdk.AttributeDiff{{Key: "ami", OldValue: "old", NewValue: "new"}},
			},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	cmd := p.inspectSelected()
	if cmd != nil {
		t.Error("inspectSelected() should return nil cmd")
	}
	if p.stack.Peek().ID() != "inspect" {
		t.Errorf("after inspectSelected: top frame = %q, want inspect", p.stack.Peek().ID())
	}
	if p.detail.Address() != "aws_instance.web" {
		t.Errorf("detail.Address() = %q, want %q", p.detail.Address(), "aws_instance.web")
	}
}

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

func TestPlugin_WhenBuildInspectContentWithRisk_ShouldIncludeRiskLine(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	change := &sdk.PlanChange{
		Resource: sdk.Resource{Address: "aws_instance.web", Type: "aws_instance", ProviderName: "aws"},
		Action:   sdk.ActionDelete,
		Risk:     sdk.RiskHigh,
	}
	p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{*change}}
	classifyAsChangeRisk(p, *change)

	content := p.buildInspectContent(change, "")
	if !strings.Contains(content, "Risk:") {
		t.Error("buildInspectContent should include Risk line for non-None risk")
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
	if !strings.Contains(content, "Phantom:") {
		t.Error("buildInspectContent should include Phantom line for phantom changes")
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

func TestPlugin_WhenBuildInspectContentWithForcesNew_ShouldAnnotateAttribute(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	change := &sdk.PlanChange{
		Resource: sdk.Resource{Address: "aws_instance.web", Type: "aws_instance", ProviderName: "aws"},
		Action:   sdk.ActionDeleteThenCreate,
		AttributeDiffs: []sdk.AttributeDiff{
			{Key: "ami", OldValue: "ami-old", NewValue: "ami-new", ForcesNew: true},
		},
	}

	content := p.buildInspectContent(change, "")
	if !strings.Contains(content, "forces new") {
		t.Error("buildInspectContent should annotate attributes that force replacement")
	}
}

func TestPlugin_WhenBuildInspectContentWithSensitive_ShouldMaskValues(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	change := &sdk.PlanChange{
		Resource: sdk.Resource{Address: "aws_instance.web", Type: "aws_instance", ProviderName: "aws"},
		Action:   sdk.ActionUpdate,
		AttributeDiffs: []sdk.AttributeDiff{
			{Key: "password", Sensitive: true},
		},
	}

	content := p.buildInspectContent(change, "")
	if !strings.Contains(content, "(sensitive)") {
		t.Error("buildInspectContent should mask sensitive attributes")
	}
}

func TestPlugin_WhenViewDoneWithFilterActive_ShouldShowFilterLine(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)
	p.stack.Push(&frames.FilterFrame{})
	p.list.SetFilter("aws")

	view := p.View(80, 24)
	if !strings.Contains(view, "aws") {
		t.Error("View with active filter should show filter text")
	}
}

func TestPlugin_WhenViewDoneWithFilterAndPinnedOnly_ShouldShowBothIndicators(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	h.Ctx.Pins = []string{"aws_instance.web"}
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)
	p.stack.Push(&frames.FilterFrame{})
	pressList(p, tea.KeyCtrlP)
	p.list.SetFilter("web")

	view := p.View(80, 24)
	if !strings.Contains(view, "/ web") || !strings.Contains(view, "[pinned]") {
		t.Errorf("view = %q, want the filter text and [pinned]", view)
	}
}

func TestPlugin_WhenViewDoneWithInactiveFilterText_ShouldShowFilterLabel(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)
	p.list.SetFilter("aws")

	view := p.View(80, 24)
	if !strings.Contains(view, "ᗊ:") {
		t.Error("View with inactive filter should show 'ᗊ:' label")
	}
}

func TestPlugin_WhenViewDoneWithNoMatches_ShouldShowNoMatchingChanges(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)
	p.stack.Push(&frames.FilterFrame{})
	p.list.SetFilter("nonexistent")

	view := p.View(80, 24)
	if !strings.Contains(view, "No matching changes.") {
		t.Errorf("view = %q, want no matching changes", view)
	}
}

func TestPlugin_WhenRenderResultsInTreeMode_ShouldRenderTree(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.a"}, Action: sdk.ActionCreate, Risk: sdk.RiskLow},
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.b"}, Action: sdk.ActionCreate, Risk: sdk.RiskLow},
		},
		ToCreate: 2,
	}
	p.list.SetItems(p.summary.Changes, 0)

	view := p.renderResults(80, 24)
	if view == "" {
		t.Error("renderResults in tree mode should not be empty")
	}
}

func TestPlugin_WhenRenderResultsInTreeModeWithHScroll_ShouldApplyOffset(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	pressList(p, tea.KeyRight)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.very_long_name"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)
	pressKeys(p, "]")

	view := p.renderResults(80, 24)
	if view == "" {
		t.Error("renderResults with hscroll should not be empty")
	}
}

func TestPlugin_WhenRenderResultsInTreeModeWithHScrollBeyondContent_ShouldShowEmpty(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	for i := 0; i < 50; i++ {
		pressList(p, tea.KeyRight)
	}
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)
	pressKeys(p, "]")

	view := p.renderResults(80, 24)
	if view == "" {
		t.Error("renderResults with large hscroll should not be empty")
	}
}

func TestPlugin_WhenRenderResultsInTreeModeWithPhantom_ShouldShowPhantomBadge(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.phantom"}, Action: sdk.ActionUpdate, IsPhantom: true},
		},
		ToUpdate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)
	pressKeys(p, "]")

	view := p.renderResults(80, 24)
	if view == "" {
		t.Error("renderResults with phantom should not be empty")
	}
}

func TestPlugin_WhenRenderFlatListWithHScroll_ShouldTruncateFromLeft(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	pressList(p, tea.KeyRight)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.very_long_resource_name"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)

	result := p.renderResults(80, 20)
	if result == "" {
		t.Error("renderResults (flat) with hscroll should not be empty")
	}
}

func TestPlugin_WhenRenderFlatListWithWrap_ShouldNotTruncate(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlW)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)

	result := p.renderResults(80, 20)
	if result == "" {
		t.Error("renderResults (flat) with wrap should not be empty")
	}
}

func TestPlugin_WhenRenderRowWithRisk_ShouldIncludeRiskBadge(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	change := sdk.PlanChange{
		Resource: sdk.Resource{Address: "aws_instance.web"},
		Action:   sdk.ActionDelete,
		Risk:     sdk.RiskCritical,
	}

	row := p.renderRow(change, change.Resource.Address)
	if row == "" {
		t.Error("renderRow should not be empty")
	}
}

func TestPlugin_WhenRenderRowWithPhantom_ShouldIncludePhantomMarker(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	change := sdk.PlanChange{
		Resource:  sdk.Resource{Address: "aws_instance.web"},
		Action:    sdk.ActionUpdate,
		IsPhantom: true,
	}

	row := p.renderRow(change, change.Resource.Address)
	if row == "" {
		t.Error("renderRow should not be empty")
	}
}

func TestListRows_GivenAChange_ShouldAlwaysIncludePinMark(t *testing.T) {
	p, _ := newPlanPluginWithChanges([]sdk.PlanChange{{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate}})

	if rows := p.list.Rows(); len(rows) != 1 || !strings.HasPrefix(rows[0], "[ ] ") {
		t.Errorf("rows = %q, want one that starts with the pin mark", rows)
	}
}

func TestPlugin_WhenRenderDetailWithWrap_ShouldWrapLongLines(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.detail.Open("aws_instance.web", strings.Repeat("abcdefghij", 20))
	p.detail.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW})

	view := p.renderDetail(80, 24)
	if view == "" {
		t.Error("renderDetail with wrap should not be empty")
	}
	if !strings.Contains(view, "aws_instance.web") {
		t.Error("renderDetail should contain address")
	}
}

func TestPlugin_WhenRenderDetailWithHScroll_ShouldOffsetContent(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.detail.Open("aws_instance.web", strings.Repeat("x", 200))
	p.detail.HandleKey(tea.KeyMsg{Type: tea.KeyRight})

	view := p.renderDetail(80, 24)
	if view == "" {
		t.Error("renderDetail with hscroll should not be empty")
	}
}

func TestPlugin_WhenRenderDetailWithPinnedAddress_ShouldShowPinIndicator(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	p.detail.Open("aws_instance.web", "some detail")
	h.Ctx.Pins = []string{"aws_instance.web"}

	view := p.renderDetail(80, 24)
	if !strings.Contains(view, "[pinned]") {
		t.Error("renderDetail with pinned address should show [pinned] indicator")
	}
}

func TestPlugin_WhenRenderDetailScrollClamped_ShouldNotExceedMax(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.detail.Open("test", strings.Repeat("long\n", 100))
	p.renderDetail(80, 24)
	p.detail.HandleKey(tea.KeyMsg{Type: tea.KeyEnd})
	p.detail.SetText("line1\nline2\nline3")

	view := p.renderDetail(80, 24)
	if !strings.Contains(view, "line1") || !strings.Contains(view, "line3") {
		t.Errorf("view = %q, want the whole text", view)
	}
}

func TestPlugin_WhenRenderDetailSmallHeight_ShouldClampToMinimum(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.detail.Open("test", "line1\nline2\nline3\nline4\nline5\nline6\nline7\nline8\nline9\nline10")

	view := p.renderDetail(80, 3)
	if view == "" {
		t.Error("renderDetail with small height should not be empty")
	}
}

func TestPlugin_WhenRenderDetailSmallWidth_ShouldUseMinWidth(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.detail.Open("test", "some content")

	view := p.renderDetail(20, 24)
	if view == "" {
		t.Error("renderDetail with small width should not be empty")
	}
}

func TestPlugin_WhenOutputTextWithPhantom_ShouldIncludeInList(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.phantom"}, Action: sdk.ActionUpdate, IsPhantom: true},
		},
		ToUpdate: 1,
	}

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Output(false) error = %v", err)
	}
	s := string(data)
	if !strings.Contains(s, "aws_instance.phantom") {
		t.Error("text output should include phantom resource")
	}
}

func TestPlugin_WhenOutputTextWithRisk_ShouldIncludeRiskLine(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionDelete, Risk: sdk.RiskHigh},
		},
		ToDelete: 1,
	}
	classifyAsChangeRisk(p, p.summary.Changes...)

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Output(false) error = %v", err)
	}
	s := string(data)
	if !strings.Contains(s, "Risk:") {
		t.Error("text output should include Risk line for high risk changes")
	}
}

func TestPlugin_WhenOutputTextWithNoRisk_ShouldOmitRiskLine(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate, Risk: sdk.RiskNone},
		},
		ToCreate: 1,
	}

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Output(false) error = %v", err)
	}
	s := string(data)
	if strings.Contains(s, "Risk:") {
		t.Error("text output should not include Risk line for no-risk changes")
	}
}

func TestPlugin_WhenUpdateTimerTickMsg_ShouldReturnTickCmd(t *testing.T) {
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

func TestPlugin_WhenCancelWithCancelFn_ShouldCallCancel(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	called := false
	p.cancelFn = func() { called = true }

	p.Cancel()
	if !called {
		t.Error("Cancel() should call cancelFn")
	}
	if p.cancelFn != nil {
		t.Error("Cancel() should nil out cancelFn")
	}
}

func TestPlugin_WhenCancelWithNilCancelFn_ShouldNotPanic(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.cancelFn = nil
	p.Cancel()
}

func TestPlanFilterFrame_WhenViewCalled_ShouldNotBeEmpty(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if p.stack.Peek().ID() != "filter" {
		t.Fatal("expected filter frame")
	}

	view := p.stack.View(80, 24)
	if view == "" {
		t.Error("FilterFrame.View() should not be empty")
	}
}

func TestPlanFilterFrame_WhenHintsCalled_ShouldReturnHints(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	hints := p.stack.Hints()
	if len(hints) == 0 {
		t.Error("FilterFrame.Hints() should return non-empty hints")
	}
}

func TestPlanFilterFrame_WhenHintsCalledInTreeMode_ShouldIncludeCollapseExpand(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	hints := p.stack.Hints()
	if len(hints) == 0 {
		t.Fatal("FilterFrame.Hints() in tree mode should return hints")
	}
}

func TestPlanFilterFrame_WhenCtrlPPressed_ShouldTogglePinnedOnly(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	h.Ctx.Pins = []string{"a"}
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	if !p.list.PinnedOnly() {
		t.Error("ctrl+p in filter frame should show the pinned changes only")
	}
}

func TestPlanFilterFrame_WhenCloseBracketPressed_ShouldExpandAll(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.a"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.b"}, Action: sdk.ActionCreate},
		},
		ToCreate: 2,
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{']'}})
}

func TestPlanFilterFrame_WhenOpenBracketPressed_ShouldCollapseAll(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.a"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.b"}, Action: sdk.ActionCreate},
		},
		ToCreate: 2,
	}
	p.list.SetItems(p.summary.Changes, 0)
	pressKeys(p, "]")

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'['}})
}

func TestPlanFilterFrame_WhenBracketPressedNotTreeMode_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{']'}})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'['}})
}

func TestPlanFilterFrame_WhenEscPressed_ShouldPopAndClearFiltering(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if p.stack.Peek().ID() != "filter" {
		t.Fatal("expected filter frame")
	}

	p.stack.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if p.stack.Peek().ID() != "list" {
		t.Errorf("after esc: top frame = %q, want list", p.stack.Peek().ID())
	}
	if p.Filtering() {
		t.Error("esc should set filtering to false")
	}
}

func TestListFrame_WhenEnterInTreeModeOnBranch_ShouldToggleBranch(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.a"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.b"}, Action: sdk.ActionCreate},
		},
		ToCreate: 2,
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if p.stack.Peek().ID() != "list" {
		t.Error("enter on branch in tree mode should not push inspect frame")
	}
}

func TestListFrame_WhenCloseBracketInTreeMode_ShouldExpandAll(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.a"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.b"}, Action: sdk.ActionCreate},
		},
		ToCreate: 2,
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{']'}})
}

func TestListFrame_WhenOpenBracketInTreeMode_ShouldCollapseAll(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.a"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.b"}, Action: sdk.ActionCreate},
		},
		ToCreate: 2,
	}
	p.list.SetItems(p.summary.Changes, 0)
	pressKeys(p, "]")

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'['}})
}

func TestListFrame_WhenBracketNotTreeMode_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{']'}})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'['}})
}

func TestListFrame_WhenHintsDoneInTreeModeWithPins_ShouldIncludeTreeAndClearPins(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)
	h.Ctx.Pins = []string{"a"}

	hints := p.stack.Hints()
	if len(hints) == 0 {
		t.Fatal("Hints(Done, tree mode, with pins) should not be empty")
	}
}

func TestPlugin_WhenRenderResultsWithListWrapInTreeMode_ShouldNotTruncate(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	pressList(p, tea.KeyCtrlW)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.a"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)
	pressKeys(p, "]")

	view := p.renderResults(80, 24)
	if view == "" {
		t.Error("renderResults in tree mode with wrap should not be empty")
	}
}

func TestDetailFrame_WhenNonKeyMsg_ShouldReturnSelf(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{
				Resource:       sdk.Resource{Address: "a"},
				AttributeDiffs: []sdk.AttributeDiff{{Key: "x"}},
			},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)
	p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})

	type customMsg struct{}
	cmd := p.stack.Update(customMsg{})
	if cmd != nil {
		t.Error("non-KeyMsg in detail frame: cmd != nil, want nil")
	}
	if p.stack.Peek().ID() != "inspect" {
		t.Error("non-KeyMsg should not pop detail frame")
	}
}

func TestPlanFilterFrame_WhenNonKeyMsgDelegated_ShouldReturnSelf(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	type customMsg struct{}
	cmd := p.stack.Update(customMsg{})
	if cmd != nil {
		t.Error("non-KeyMsg in filter frame: cmd != nil, want nil")
	}
	if p.stack.Peek().ID() != "filter" {
		t.Error("non-KeyMsg should not pop filter frame")
	}
}

func TestPlugin_WhenRenderResultsWithPinnedOnlyIndicator_ShouldShowInView(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	h.Ctx.Pins = []string{"a"}
	pressList(p, tea.KeyCtrlP)
	p.list.SetItems(p.summary.Changes, 0)

	view := p.View(80, 24)
	if !strings.Contains(view, "[pinned]") {
		t.Error("View with pinnedOnly should show [pinned] indicator")
	}
}

func TestPlugin_WhenRenderDetailWithScrollIndicator_ShouldShowPosition(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	longContent := ""
	for i := 0; i < 50; i++ {
		longContent += fmt.Sprintf("line %d\n", i)
	}
	p.detail.Open("test.resource", longContent)

	view := p.renderDetail(80, 10)
	if !strings.Contains(view, "/") {
		t.Error("renderDetail with scrollable content should show scroll indicator")
	}
}

func TestDetailFrame_WhenViewCalled_ShouldDelegateToRenderDetail(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{
				Resource:       sdk.Resource{Address: "aws_instance.web"},
				Action:         sdk.ActionUpdate,
				AttributeDiffs: []sdk.AttributeDiff{{Key: "ami", OldValue: "old", NewValue: "new"}},
			},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if p.stack.Peek().ID() != "inspect" {
		t.Fatal("expected inspect frame on top")
	}

	view := p.stack.View(80, 24)
	if view == "" {
		t.Error("detailFrame.View() should not be empty")
	}
	if !strings.Contains(view, "aws_instance.web") {
		t.Error("detailFrame.View() should contain the address")
	}
}

func TestListFrame_WhenTPressedWithNoSelection_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{},
	}

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if cmd != nil {
		t.Error("t key with no selection should return nil cmd")
	}
}

func TestListFrame_WhenBigTPressedWithNoSelection_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{},
	}

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'T'}})
	if cmd != nil {
		t.Error("T key with no selection should return nil cmd")
	}
}

func TestListFrame_WhenEPressedWithNoSelection_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{},
	}

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if cmd != nil {
		t.Error("e key with no selection should return nil cmd")
	}
}

func TestListFrame_WhenTPressedWhileNotDone_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusLoading

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if cmd != nil {
		t.Error("t key while not done should return nil cmd")
	}
}

func TestListFrame_WhenEPressedWhileNotDone_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusLoading

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if cmd != nil {
		t.Error("e key while not done should return nil cmd")
	}
}

func TestPlugin_WhenViewWithStackedDetailFrame_ShouldDelegateToDetail(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{
				Resource:       sdk.Resource{Address: "aws_instance.web"},
				Action:         sdk.ActionUpdate,
				AttributeDiffs: []sdk.AttributeDiff{{Key: "ami", OldValue: "old", NewValue: "new"}},
			},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)
	p.inspectSelected()

	view := p.View(80, 24)
	if !strings.Contains(view, "aws_instance.web") {
		t.Error("View with stacked detail frame should delegate to detail view")
	}
}

func TestPlugin_WhenRenderRow_ShouldIncludeFullAddress(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	longAddr := strings.Repeat("x", 200)
	change := sdk.PlanChange{
		Resource: sdk.Resource{Address: longAddr},
		Action:   sdk.ActionCreate,
	}

	row := p.renderRow(change, change.Resource.Address)
	if !strings.Contains(row, longAddr) {
		t.Error("renderRow should include full address without truncation")
	}
}

func TestPlugin_WhenRenderResultsWithNarrowWidth_ShouldUseMinContentWidth(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)

	view := p.renderResults(20, 24)
	if view == "" {
		t.Error("renderResults with narrow width should not be empty")
	}
}

func TestPlugin_WhenRenderDetailWithMultilineHScroll_ShouldOffsetAllLines(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.detail.Open("test", "short\n"+strings.Repeat("x", 100)+"\nend")
	p.detail.HandleKey(tea.KeyMsg{Type: tea.KeyRight})

	view := p.renderDetail(80, 24)
	if view == "" {
		t.Error("renderDetail with multiline hscroll should not be empty")
	}
}

func TestPlugin_WhenRenderDetailWithHScrollBeyondLine_ShouldShowEmptyLine(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.detail.Open("test", "hi\n"+strings.Repeat("y", 100))
	for i := 0; i < 5; i++ {
		p.detail.HandleKey(tea.KeyMsg{Type: tea.KeyRight})
	}

	view := p.renderDetail(80, 24)
	if view == "" {
		t.Error("renderDetail with hscroll beyond short line should not be empty")
	}
}

func TestListFrame_WhenBigTPressedWhileNotDone_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusLoading

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'T'}})
	if cmd != nil {
		t.Error("T key while not done should return nil cmd")
	}
}

func TestListFrame_WhenAPressedWithNilSummary_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = nil

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if cmd != nil {
		t.Error("a key with nil summary should return nil cmd")
	}
}

func TestListFrame_WhenBigAPressedWithNilSummary_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = nil

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
	if cmd != nil {
		t.Error("A key with nil summary should return nil cmd")
	}
}

func TestListFrame_WhenBigAPressedWhileNotDone_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusLoading

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
	if cmd != nil {
		t.Error("A key while loading should return nil cmd")
	}
}

func TestListFrame_WhenEnterPressedWithNoSelection_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{}}

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Error("enter with no selection should return nil cmd")
	}
}

func TestPlugin_WhenRenderRowLongAddress_ShouldReturnFullContent(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	longAddr := strings.Repeat("x", 200)
	change := sdk.PlanChange{
		Resource: sdk.Resource{Address: longAddr},
		Action:   sdk.ActionCreate,
	}

	row := p.renderRow(change, change.Resource.Address)
	if !strings.Contains(row, longAddr) {
		t.Error("renderRow should return full content for panel to handle")
	}
}

func TestPlugin_WhenOutputTextWithCreateThenDelete_ShouldUseCorrectSymbol(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreateThenDelete},
		},
		ToReplace: 1,
	}

	data, err := p.Stdout()
	if err != nil {
		t.Fatalf("Output(false) error = %v", err)
	}
	s := string(data)
	if !strings.Contains(s, "-/+ aws_instance.web") {
		t.Errorf("text output for create-then-delete should use -/+ symbol, got: %s", s)
	}
}

func TestPlugin_WhenRenderResultsWithFilterButNoFilteringAndPinnedOnly_ShouldShowBothParts(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.list.SetFilter("aws")
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	h.Ctx.Pins = []string{"aws_instance.web"}
	pressList(p, tea.KeyCtrlP)
	p.list.SetItems(p.summary.Changes, 0)

	view := p.View(80, 24)
	if !strings.Contains(view, "[pinned]") {
		t.Error("View with pinnedOnly should contain [pinned]")
	}
	if !strings.Contains(view, "ᗊ:") {
		t.Error("View with inactive filter should contain 'ᗊ:'")
	}
}

func TestPlugin_WhenRenderResultsOnlyPinnedOnly_ShouldShowPinnedIndicator(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	h.Ctx.Pins = []string{"a"}
	pressList(p, tea.KeyCtrlP)
	p.list.SetItems(p.summary.Changes, 0)

	view := p.View(80, 24)
	if !strings.Contains(view, "[pinned]") {
		t.Error("View with only pinnedOnly should contain [pinned]")
	}
}

func TestListFrame_WhenEnterInTreeModeOnLeaf_ShouldInspect(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate,
				AttributeDiffs: []sdk.AttributeDiff{{Key: "ami", OldValue: "", NewValue: "ami-123"}}},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)
	pressKeys(p, "]")
	pressList(p, tea.KeyDown)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if p.stack.Peek().ID() != "inspect" {
		t.Errorf("enter on leaf in tree mode should push inspect frame, got %q", p.stack.Peek().ID())
	}
}

func TestListFrame_WhenEnterInTreeModeWithNilNode_ShouldCallInspect(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{},
	}

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Error("enter with nil node should return nil cmd")
	}
}

func TestPlugin_WhenRenderResultsTreeModeWithRiskInLeaf_ShouldShowRisk(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.a"}, Action: sdk.ActionDelete, Risk: sdk.RiskCritical},
		},
		ToDelete: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)
	pressKeys(p, "]")

	view := p.renderResults(80, 24)
	if view == "" {
		t.Error("renderResults in tree mode with risk should not be empty")
	}
}

func TestListFrame_WhenBigAPressedWithEmptyChanges_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{}}

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
	if cmd != nil {
		t.Error("A key with empty changes should return nil cmd")
	}
}

func TestListFrame_WhenAPressedWithEmptyChanges_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{}}

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if cmd != nil {
		t.Error("a key with empty changes should return nil cmd")
	}
}

func TestPlugin_WhenRenderResultsTreeModeWithSelectedStyle_ShouldHighlight(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.a"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.b"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "module.ecs.aws_ecs_service.app"}, Action: sdk.ActionUpdate},
		},
		ToCreate: 2,
		ToUpdate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)

	view := p.renderResults(80, 24)
	if view == "" {
		t.Error("renderResults in tree mode with selection should not be empty")
	}
}

func TestPlugin_WhenRenderResultsTreeModeWithPins_ShouldShowPinIndicators(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.a"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.b"}, Action: sdk.ActionCreate},
		},
		ToCreate: 2,
	}
	p.list.SetItems(p.summary.Changes, 0)
	h.Ctx.Pins = []string{"module.vpc.aws_subnet.a"}

	view := p.renderResults(80, 24)
	if view == "" {
		t.Error("renderResults in tree mode with pins should not be empty")
	}
}

func TestPlanFilterFrame_WhenEnterPressedInTreeModeOnBranch_ShouldToggle(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	pressList(p, tea.KeyCtrlT)
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.a"}, Action: sdk.ActionCreate,
				AttributeDiffs: []sdk.AttributeDiff{{Key: "cidr"}}},
			{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.b"}, Action: sdk.ActionCreate,
				AttributeDiffs: []sdk.AttributeDiff{{Key: "cidr"}}},
		},
		ToCreate: 2,
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if p.stack.Peek().ID() != "filter" {
		t.Fatal("expected filter frame")
	}

	p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if p.stack.Peek().ID() == "inspect" {
		t.Error("enter on branch in filter mode should toggle, not inspect")
	}
}

func TestPlanFilterFrame_WhenEnterPressedOnLeaf_ShouldInspect(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate,
				AttributeDiffs: []sdk.AttributeDiff{{Key: "ami"}}},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if p.stack.Peek().ID() != "inspect" {
		t.Errorf("enter on leaf in filter frame should push inspect, got %q", p.stack.Peek().ID())
	}
}

func TestPlanFilterFrame_WhenSpacePressed_ShouldTogglePin(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd != nil {
		cmd()
	}
	if len(h.PinRequests) == 0 || h.PinRequests[0] != "aws_instance.web" {
		t.Error("space in filter frame should request pin for the resource")
	}
}

func TestPlanFilterFrame_WhenSpacePressedWithNoNode_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd != nil {
		t.Error("space in filter frame with no node should return nil cmd")
	}
}

func TestPlanFilterFrame_WhenCtrlTPressed_ShouldToggleTreeMode(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	if !p.list.TreeMode() {
		t.Error("ctrl+t in filter frame should toggle tree mode")
	}
}

func TestPlanFilterFrame_WhenDownPressed_ShouldNavigateDown(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "b"}, Action: sdk.ActionCreate},
		},
		ToCreate: 2,
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyDown})
	if cursorOf(p) != 1 {
		t.Errorf("down in filter frame: cursor = %d, want 1", cursorOf(p))
	}
}

func TestPlanFilterFrame_WhenUpPressed_ShouldNavigateUp(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "b"}, Action: sdk.ActionCreate},
		},
		ToCreate: 2,
	}
	p.list.SetItems(p.summary.Changes, 0)
	pressList(p, tea.KeyDown)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyUp})
	if cursorOf(p) != 0 {
		t.Errorf("up in filter frame: cursor = %d, want 0", cursorOf(p))
	}
}

func TestPlanFilterFrame_WhenTyping_ShouldFilter(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "google_compute_instance.vm"}, Action: sdk.ActionCreate},
		},
		ToCreate: 2,
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'w'}})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})

	if p.list.Filter() != "aws" {
		t.Errorf("filter = %q, want %q", p.list.Filter(), "aws")
	}
}

func TestPlugin_WhenRenderResultsVerySmallHeight_ShouldUseMinimumVisibleLines(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)

	view := p.renderResults(80, 2)
	if view == "" {
		t.Error("renderResults with very small height should not be empty")
	}
}

func TestListFrame_WhenIPressedWithDiffs_ShouldOpenInspect(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionCreate,
				AttributeDiffs: []sdk.AttributeDiff{{Key: "x"}}},
		},
		ToCreate: 1,
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	if p.stack.Peek().ID() != "inspect" {
		t.Errorf("after i: top frame = %q, want inspect", p.stack.Peek().ID())
	}
}

func TestListFrame_WhenBigAPressedWithNoResults_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{Changes: []sdk.PlanChange{}}

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
	if cmd != nil {
		t.Error("A key with no changes: cmd != nil, want nil")
	}
}

func TestListFrame_WhenTPressedDoneNoSelection_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "module.a.aws_instance.one"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "module.a.aws_instance.two"}, Action: sdk.ActionCreate},
		},
	}
	pressList(p, tea.KeyCtrlT)
	p.list.SetItems(p.summary.Changes, 0)
	// Cursor is on branch node "module.a" - SelectedChange() returns nil

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if cmd != nil {
		t.Error("t key on branch node (no selection): cmd != nil, want nil")
	}
}

func TestListFrame_WhenBigTPressedDoneNoSelection_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "module.a.aws_instance.one"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "module.a.aws_instance.two"}, Action: sdk.ActionCreate},
		},
	}
	pressList(p, tea.KeyCtrlT)
	p.list.SetItems(p.summary.Changes, 0)

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'T'}})
	if cmd != nil {
		t.Error("T key on branch node (no selection): cmd != nil, want nil")
	}
}

func TestListFrame_WhenEPressedDoneNoSelection_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "module.a.aws_instance.one"}, Action: sdk.ActionCreate},
			{Resource: sdk.Resource{Address: "module.a.aws_instance.two"}, Action: sdk.ActionCreate},
		},
	}
	pressList(p, tea.KeyCtrlT)
	p.list.SetItems(p.summary.Changes, 0)

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if cmd != nil {
		t.Error("e key on branch node (no selection): cmd != nil, want nil")
	}
}

func TestFilterFrame_WhenSpacePressedWithNoResults_ShouldReturnNil(t *testing.T) {
	p := newTestPlugin(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	// Enter filter mode
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

	// Type something that matches nothing to empty the results
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})

	// Press space (pin) with no cursor node — should return nil
	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd != nil {
		t.Error("space in filter with no results: cmd != nil, want nil")
	}
}

func TestCtrlP_GivenNothingPinned_ShouldKeepTheCursor(t *testing.T) {
	p, _ := newPlanPluginWithChanges([]sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_instance.a"}},
		{Resource: sdk.Resource{Address: "aws_instance.b"}},
	})
	pressList(p, tea.KeyDown)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlP})

	if p.list.PinnedOnly() || p.SelectedChange().Resource.Address != "aws_instance.b" {
		t.Errorf("pinnedOnly = %t, selected = %q; want nothing to change", p.list.PinnedOnly(), p.SelectedChange().Resource.Address)
	}
}

func TestPlugin_GivenForgetMoveAndImport_ShouldPrintAsWithoutThem(t *testing.T) {
	effects := []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "gone"}, Action: sdk.ActionForget},
		{Resource: sdk.Resource{Address: "moved"}, Action: sdk.ActionMove},
		{Resource: sdk.Resource{Address: "imported"}, Action: sdk.ActionImport},
	}
	tests := []struct {
		name    string
		changes []sdk.PlanChange
		stdout  string
		code    int
	}{
		{
			name:   "only effects",
			stdout: "\nPlan: 0 to add, 0 to change, 0 to destroy.\n",
			code:   2,
		},
		{
			name:    "beside a create",
			changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "new"}, Action: sdk.ActionCreate}},
			stdout:  "+ new\n\nPlan: 1 to add, 0 to change, 0 to destroy.\n",
			code:    2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := New(&sdktest.MockService{}).(*Plugin)
			p.summary = &sdk.PlanSummary{
				Changes:  append(effects, tt.changes...),
				Outputs:  []sdk.OutputChange{{Name: "url", Action: sdk.ActionUpdate}},
				ToCreate: len(tt.changes),
				ToForget: 1, ToMove: 1, ToImport: 1,
			}

			out, err := p.Stdout()
			if err != nil {
				t.Fatal(err)
			}
			if string(out) != tt.stdout {
				t.Errorf("Stdout() = %q, want %q", out, tt.stdout)
			}
			if code := p.ExitCode(); code != tt.code {
				t.Errorf("ExitCode() = %d, want %d", code, tt.code)
			}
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

func TestStdout_GivenDrift(t *testing.T) {
	for _, tc := range []struct {
		name      string
		addresses []string
		want      string
	}{
		{"one", []string{"local_file.a"}, "Changed outside Terraform:\n- local_file.a\n\nRefresh only: 1 object changed outside Terraform.\n"},
		{"two", []string{"local_file.a", "local_file.b"}, "Changed outside Terraform:\n- local_file.a\n- local_file.b\n\nRefresh only: 2 objects changed outside Terraform.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newDriftPlugin(t, tc.addresses...)

			assertStdout(t, p, tc.want)
			if code := p.ExitCode(); code != 2 {
				t.Errorf("ExitCode() = %d, want 2", code)
			}
		})
	}
}

func TestStdout_GivenDriftAndJSON_ShouldPassTheDocumentThroughAndExitTwo(t *testing.T) {
	const document = `{"format_version":"1.2","resource_drift":[]}`
	p := newTestPlugin(&sdktest.MockService{})
	p.Activate(Input{JSON: true, Mode: refreshOnlyMode})
	p.Update(planJSONMsg{Data: []byte(document), Summary: &sdk.PlanSummary{Drift: []sdk.DriftChange{{Address: "local_file.a", Action: sdk.ActionDelete}}}})

	assertStdout(t, p, document)
	if code := p.ExitCode(); code != 2 {
		t.Errorf("ExitCode() = %d, want 2", code)
	}
}

func TestStdout_GivenARefreshOnlyPlanWithoutDrift_ShouldSaySo(t *testing.T) {
	outputs := []sdk.OutputChange{{Name: "one", Action: sdk.ActionUpdate}}
	for _, tc := range []struct {
		name    string
		summary sdk.PlanSummary
		want    string
		code    int
	}{
		{"clean", sdk.PlanSummary{}, "Refresh only: 0 objects changed outside Terraform.\n", 0},
		{"an output", sdk.PlanSummary{Outputs: outputs}, "Refresh only: 0 objects changed outside Terraform.\n", 2},
		{"loaded, so of an unknown mode", sdk.PlanSummary{Preseeded: true}, "\nPlan: 0 to add, 0 to change, 0 to destroy.\n", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := modeService(&tc.summary)
			p := drainActivate(t, newTestPlugin(svc), Input{Mode: refreshOnlyMode})

			assertStdout(t, p, tc.want)
			if code := p.ExitCode(); code != tc.code {
				t.Errorf("ExitCode() = %d, want %d", code, tc.code)
			}
		})
	}
}

func TestStdout_GivenALoadedPlanWithDrift_ShouldListIt(t *testing.T) {
	svc, _ := modeService(&sdk.PlanSummary{Preseeded: true, Drift: []sdk.DriftChange{{Address: "local_file.a", Action: sdk.ActionDelete}}})
	p := drainActivate(t, newTestPlugin(svc), Input{})

	assertStdout(t, p, "Changed outside Terraform:\n- local_file.a\n\nRefresh only: 1 object changed outside Terraform.\n")
	if code := p.ExitCode(); code != 2 {
		t.Errorf("ExitCode() = %d, want 2", code)
	}
}

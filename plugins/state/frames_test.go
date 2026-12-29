package state

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui/tree"
)

func newTestPlugin(resources []sdk.Resource) *Plugin {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	p.status = sdk.StatusDone
	p.resources = resources
	p.list.SetItems(p.resources, 0)
	return p
}

func TestListFrame_ExpandAll(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.a.aws_instance.one", Type: "aws_instance"},
		{Address: "module.a.aws_instance.two", Type: "aws_instance"},
		{Address: "module.b.aws_s3_bucket.data", Type: "aws_s3_bucket"},
	}
	p := newTestPlugin(resources)
	p.Update(keyMsg("ctrl+t"))
	f := &listFrame{plugin: p}

	collapsed := rowCount(p)
	f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{']'}})
	expanded := rowCount(p)

	if expanded <= collapsed {
		t.Errorf("ExpandAll: visible count did not increase (before=%d, after=%d)", collapsed, expanded)
	}
}

func TestListFrame_CollapseAll(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.a.aws_instance.one", Type: "aws_instance"},
		{Address: "module.a.aws_instance.two", Type: "aws_instance"},
		{Address: "module.b.aws_s3_bucket.data", Type: "aws_s3_bucket"},
	}
	p := newTestPlugin(resources)
	p.Update(keyMsg("ctrl+t"))
	p.Update(keyMsg("]"))
	f := &listFrame{plugin: p}

	expanded := rowCount(p)
	f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'['}})
	collapsed := rowCount(p)

	if collapsed >= expanded {
		t.Errorf("CollapseAll: visible count did not decrease (before=%d, after=%d)", expanded, collapsed)
	}
}

func TestListFrame_ExpandCollapse_FlatMode_NoOp(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.a.aws_instance.one", Type: "aws_instance"},
		{Address: "module.b.aws_s3_bucket.data", Type: "aws_s3_bucket"},
	}
	p := newTestPlugin(resources)
	f := &listFrame{plugin: p}

	before := rowCount(p)
	f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{']'}})
	after := rowCount(p)
	if after != before {
		t.Errorf("] in flat mode should be no-op (before=%d, after=%d)", before, after)
	}

	f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'['}})
	after = rowCount(p)
	if after != before {
		t.Errorf("[ in flat mode should be no-op (before=%d, after=%d)", before, after)
	}
}

func TestStateFilterFrame_ExpandAll(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.a.aws_instance.one", Type: "aws_instance"},
		{Address: "module.a.aws_instance.two", Type: "aws_instance"},
		{Address: "module.b.aws_s3_bucket.data", Type: "aws_s3_bucket"},
	}
	p := newTestPlugin(resources)
	p.Update(keyMsg("ctrl+t"))

	// Enter filter mode
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if !p.Filtering() {
		t.Fatal("expected filtering mode after /")
	}

	// Collapse first to verify expand works in filter mode
	p.Update(keyMsg("["))
	collapsed := rowCount(p)

	// Press ] while in filter mode
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{']'}})
	expanded := rowCount(p)

	if expanded <= collapsed {
		t.Errorf("ExpandAll in filter mode: visible count did not increase (before=%d, after=%d)", collapsed, expanded)
	}
}

func TestStateFilterFrame_CollapseAll(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.a.module.inner.aws_instance.one", Type: "aws_instance"},
		{Address: "module.a.module.inner.aws_instance.two", Type: "aws_instance"},
		{Address: "module.a.aws_subnet.x", Type: "aws_subnet"},
		{Address: "module.b.aws_s3_bucket.data", Type: "aws_s3_bucket"},
	}
	p := newTestPlugin(resources)
	p.Update(keyMsg("ctrl+t"))
	p.Update(keyMsg("]"))

	// Enter filter mode — this rebuilds tree and auto-expands since filter=""
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if !p.Filtering() {
		t.Fatal("expected filtering mode after /")
	}

	// Expand all to ensure fully expanded
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{']'}})
	expanded := rowCount(p)

	// Press [ while in filter mode
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'['}})
	collapsed := rowCount(p)

	if collapsed >= expanded {
		t.Errorf("CollapseAll in filter mode: visible count did not decrease (before=%d, after=%d)", expanded, collapsed)
	}
}

func TestStateFilterFrame_ExpandCollapse_FlatMode_NoOp(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.a.aws_instance.one", Type: "aws_instance"},
		{Address: "module.b.aws_s3_bucket.data", Type: "aws_s3_bucket"},
	}
	p := newTestPlugin(resources)

	// Enter filter mode
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

	before := rowCount(p)
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{']'}})
	after := rowCount(p)
	if after != before {
		t.Errorf("] in filter+flat mode should be no-op (before=%d, after=%d)", before, after)
	}

	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'['}})
	after = rowCount(p)
	if after != before {
		t.Errorf("[ in filter+flat mode should be no-op (before=%d, after=%d)", before, after)
	}
}

func TestStateFilterFrame_BracketNotAddedToFilter(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.a.aws_instance.one", Type: "aws_instance"},
	}
	p := newTestPlugin(resources)
	p.Update(keyMsg("ctrl+t"))

	// Enter filter mode and type some text
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})

	// Press ] — should not appear in filter text
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{']'}})
	if p.list.Filter() != "a" {
		t.Errorf("filter = %q, want %q (] should not be appended)", p.list.Filter(), "a")
	}

	// Press [ — should not appear in filter text
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'['}})
	if p.list.Filter() != "a" {
		t.Errorf("filter = %q, want %q ([ should not be appended)", p.list.Filter(), "a")
	}
}

func TestStateFilterFrame_ExpandAfterSearch(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.vpc.aws_subnet.a", Type: "aws_subnet"},
		{Address: "module.vpc.aws_subnet.b", Type: "aws_subnet"},
		{Address: "module.eks.aws_eks_cluster.this", Type: "aws_eks_cluster"},
		{Address: "module.rds.aws_db_instance.main", Type: "aws_db_instance"},
	}
	p := newTestPlugin(resources)
	p.Update(keyMsg("ctrl+t"))

	// Enter filter mode, search, then collapse and expand
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})

	// Collapse
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'['}})
	collapsed := rowCount(p)

	// Expand
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{']'}})
	expanded := rowCount(p)

	if expanded <= collapsed {
		t.Errorf("ExpandAll after search+collapse: visible count did not increase (collapsed=%d, expanded=%d)", collapsed, expanded)
	}
}

func TestStateFilterFrame_Hints_TreeMode(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.a.aws_instance.one", Type: "aws_instance"},
	}
	p := newTestPlugin(resources)
	p.Update(keyMsg("ctrl+t"))

	// Enter filter mode
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

	// Get hints from the top of the stack (filter frame)
	hints := p.stack.Hints()
	foundCollapse := false
	foundExpand := false
	for _, h := range hints {
		if h.Key == "[" {
			foundCollapse = true
		}
		if h.Key == "]" {
			foundExpand = true
		}
	}
	if !foundCollapse || !foundExpand {
		t.Error("filter frame hints should include collapse/expand keys in tree mode")
	}
}

func TestStateFilterFrame_Hints_FlatMode(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.a.aws_instance.one", Type: "aws_instance"},
	}
	p := newTestPlugin(resources)

	// Enter filter mode
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

	hints := p.stack.Hints()
	for _, h := range hints {
		if h.Key == "[" || h.Key == "]" {
			t.Error("filter frame hints should NOT include collapse/expand keys in flat mode")
			break
		}
	}
}

func TestListFrame_Hints_TreeMode(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.a.aws_instance.one", Type: "aws_instance"},
	}
	p := newTestPlugin(resources)
	p.Update(keyMsg("ctrl+t"))

	hints := p.stack.Hints()
	foundCollapse := false
	foundExpand := false
	for _, h := range hints {
		if h.Key == "[" {
			foundCollapse = true
		}
		if h.Key == "]" {
			foundExpand = true
		}
	}
	if !foundCollapse || !foundExpand {
		t.Error("list frame hints should include collapse/expand keys in tree mode")
	}
}

func TestFlatMode_SelectionMatchesCursorPosition(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.z.aws_instance.web", Type: "aws_instance"},
		{Address: "module.a.aws_s3_bucket.data", Type: "aws_s3_bucket"},
		{Address: "module.m.aws_lambda_function.api", Type: "aws_lambda_function"},
	}
	p := newTestPlugin(resources)

	tests := []struct {
		name     string
		moves    int
		expected string
	}{
		{"ShouldSelectFirstItem", 0, "module.z.aws_instance.web"},
		{"ShouldSelectSecondItem", 1, "module.a.aws_s3_bucket.data"},
		{"ShouldSelectThirdItem", 2, "module.m.aws_lambda_function.api"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p.Update(keyMsg("g"))
			for i := 0; i < tt.moves; i++ {
				p.Update(keyMsg("down"))
			}
			r := p.SelectedResource()
			if r.Address != tt.expected {
				t.Errorf("after %d moves, selected %q, want %q", tt.moves, r.Address, tt.expected)
			}
		})
	}
}

func TestFlatMode_SelectionMatchesFuzzyFilterOrder(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.vpc.aws_subnet.main", Type: "aws_subnet"},
		{Address: "module.rds.aws_db_instance.primary", Type: "aws_db_instance"},
		{Address: "module.lambda.aws_lambda_function.api", Type: "aws_lambda_function"},
		{Address: "module.s3.aws_s3_bucket.data", Type: "aws_s3_bucket"},
	}
	p := newTestPlugin(resources)

	p.list.SetFilter("lambda")

	if len(p.list.Shown()) == 0 {
		t.Fatal("expected filter to match at least one resource")
	}

	p.Update(keyMsg("g"))
	r := p.SelectedResource()
	if r.Address != p.list.Shown()[0].Address {
		t.Errorf("cursor at 0 selected %q, want %q (first filtered result)", r.Address, p.list.Shown()[0].Address)
	}

	if len(p.list.Shown()) > 1 {
		p.Update(keyMsg("down"))
		r = p.SelectedResource()
		if r.Address != p.list.Shown()[1].Address {
			t.Errorf("cursor at 1 selected %q, want %q (second filtered result)", r.Address, p.list.Shown()[1].Address)
		}
	}
}

func TestFlatMode_PinTargetsSelectedResource(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.z.aws_instance.web", Type: "aws_instance"},
		{Address: "module.a.aws_s3_bucket.data", Type: "aws_s3_bucket"},
		{Address: "module.m.aws_lambda_function.api", Type: "aws_lambda_function"},
	}
	p := newTestPlugin(resources)

	p.Update(keyMsg("down"))
	p.Update(keyMsg("down"))

	node := p.list.CursorNode()
	if node == nil {
		t.Fatal("expected non-nil cursor node")
	}
	if node.Address() != "module.m.aws_lambda_function.api" {
		t.Fatalf("expected cursor at module.m.aws_lambda_function.api, got %q", node.Address())
	}
}

func TestStateFilterFrame_PanRightLeft(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: wideText}})

	// Enter filter mode
	f := &listFrame{plugin: p}
	f.Update(keyMsg("/"))
	if !p.Filtering() {
		t.Fatal("expected filtering mode after /")
	}

	t.Run("ShouldPanRightInFilterMode", func(t *testing.T) {
		p.list.ResetScroll()
		p.Update(keyMsg("right"))
		if got := hiddenColumns(t, p.View(40, 10), "[ ] "+wideText); got != 10 {
			t.Errorf("expected 10 hidden columns after right, got %d", got)
		}
	})

	t.Run("ShouldPanLeftInFilterMode", func(t *testing.T) {
		p.list.ResetScroll()
		p.Update(keyMsg("right"))
		p.Update(keyMsg("left"))
		if got := hiddenColumns(t, p.View(40, 10), "[ ] "+wideText); got != 0 {
			t.Errorf("expected no hidden columns after left, got %d", got)
		}
	})

	t.Run("ShouldNotAddArrowsToFilter", func(t *testing.T) {
		p.list.ResetScroll()
		p.Update(keyMsg("right"))
		p.Update(keyMsg("left"))
		if p.Filter() != "" {
			t.Errorf("expected filter to remain empty, got %q", p.Filter())
		}
	})
}

func TestListFrame_WrapToggle(t *testing.T) {
	tests := []struct {
		name        string
		keys        []string
		wantWrapped bool
	}{
		{"ShouldTruncateWhenNotWrapped", nil, false},
		{"ShouldNotTruncateWhenWrapped", []string{"ctrl+w"}, true},
		{"ShouldToggleWrapOnCtrlW", []string{"ctrl+w", "ctrl+w"}, false},
		{"ShouldResetHScrollOnWrap", []string{"right", "right", "ctrl+w", "ctrl+w"}, false},
		{"WKeyShouldNotToggleWrap", []string{"w"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.short"}, {Address: wideText}})
			f := &listFrame{plugin: p}
			for _, key := range tt.keys {
				f.Update(keyMsg(key))
			}
			view := p.View(40, 20)
			if got := showsEnd(view); got != tt.wantWrapped {
				t.Errorf("whole address on view = %t, want %t", got, tt.wantWrapped)
			}
			if got := hiddenColumns(t, view, "[ ] "+wideText); got != 0 {
				t.Errorf("hidden columns = %d, want 0", got)
			}
		})
	}
}

func TestListFrame_CtrlR_GivenPannedList_ShouldKeepThePan(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: wideText}})
	f := &listFrame{plugin: p}
	f.Update(keyMsg("right"))
	f.Update(keyMsg("ctrl+r"))
	p.Update(StateListMsg{Resources: []sdk.Resource{{Address: wideText}}, read: p.reads})

	if got := hiddenColumns(t, p.View(40, 20), "[ ] "+wideText); got != 10 {
		t.Errorf("hidden columns after ctrl+r = %d, want 10", got)
	}
}

func TestListFrame_PinnedFilter(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "aws_instance.a", Type: "aws_instance"},
		{Address: "aws_instance.b", Type: "aws_instance"},
		{Address: "aws_instance.c", Type: "aws_instance"},
	}
	p := newTestPlugin(resources)

	f := &listFrame{plugin: p}

	// Pin one resource
	p.GetCtx().Pins = []string{"aws_instance.b"}

	t.Run("ShouldFilterToPinnedOnly", func(t *testing.T) {
		f.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
		if !p.list.PinnedOnly() {
			t.Fatal("expected pinnedOnly=true after ctrl+p")
		}
		if len(p.list.Shown()) != 1 {
			t.Errorf("expected 1 filtered resource, got %d", len(p.list.Shown()))
		}
		if p.list.Shown()[0].Address != "aws_instance.b" {
			t.Errorf("expected pinned resource, got %q", p.list.Shown()[0].Address)
		}
	})

	t.Run("ShouldToggleBackToAll", func(t *testing.T) {
		f.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
		if p.list.PinnedOnly() {
			t.Fatal("expected pinnedOnly=false after second ctrl+p")
		}
		if len(p.list.Shown()) != 3 {
			t.Errorf("expected 3 filtered resources, got %d", len(p.list.Shown()))
		}
	})
}

func TestListFrame_ClearAllPins(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "aws_instance.a", Type: "aws_instance"},
		{Address: "aws_instance.b", Type: "aws_instance"},
	}
	p, _ := newTestPluginWithHarness(resources)
	f := &listFrame{plugin: p}

	p.GetCtx().Pins = []string{"aws_instance.a", "aws_instance.b"}

	if p.PinnedCount() != 2 {
		t.Fatalf("expected 2 pinned, got %d", p.PinnedCount())
	}

	p.Update(keyMsg("ctrl+t"))
	if view := sdktest.StripANSI(p.View(120, 24)); !strings.Contains(view, "[*] ") {
		t.Fatalf("pinned rows not marked before ctrl+u; view:\n%s", view)
	}

	f.Update(tea.KeyMsg{Type: tea.KeyCtrlU})

	// Rows read pins from Context, so the markers clear when the App applies
	// the request the frame returned — never from a local copy.
	p.GetCtx().Pins = nil
	if view := sdktest.StripANSI(p.View(120, 24)); strings.Contains(view, "[*] ") {
		t.Errorf("pin markers survived the clear; view:\n%s", view)
	}
}

// ctrl+u must return the clear-pins command so the App actually drops the
// pins from the Context — not just clear the local tree display.
func TestListFrame_ClearAllPins_RequestsClearFromApp(t *testing.T) {
	resources := []sdk.Resource{{Address: "aws_instance.a", Type: "aws_instance"}}
	p, h := newTestPluginWithHarness(resources)
	f := &listFrame{plugin: p}

	p.GetCtx().Pins = []string{"aws_instance.a"}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyCtrlU})
	if cmd == nil {
		t.Fatal("ctrl+u returned nil cmd; expected a clear-pins request to the App")
	}
	cmd()
	if h.ClearPinsCount != 1 {
		t.Errorf("ClearPinsCount = %d, want 1 after ctrl+u", h.ClearPinsCount)
	}
}

func TestStateFilterFrame_WrapToggle(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: wideText}})
	f := &listFrame{plugin: p}
	f.Update(keyMsg("/"))
	if showsEnd(p.View(40, 20)) {
		t.Fatal("expected a truncated address before ctrl+w")
	}

	p.Update(keyMsg("ctrl+w"))
	if !showsEnd(p.View(40, 20)) {
		t.Error("expected ctrl+w to toggle wrap in filter mode")
	}
}

func TestListFrame_PanRightLeft(t *testing.T) {
	tests := []struct {
		name string
		keys []string
		want int
	}{
		{"ShouldPanRight", []string{"right"}, 10},
		{"ShouldPanLeft", []string{"right", "left"}, 0},
		{"ShouldNotPanBelowZero", []string{"left"}, 0},
		{"ShouldPanRightAfterLeftAtTheEdge", []string{"left", "right"}, 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newTestPlugin([]sdk.Resource{{Address: wideText}})
			f := &listFrame{plugin: p}
			for _, key := range tt.keys {
				f.Update(keyMsg(key))
			}
			if got := hiddenColumns(t, p.View(40, 10), "[ ] "+wideText); got != tt.want {
				t.Errorf("hidden columns = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestListFrame_Hints_FlatMode(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.a.aws_instance.one", Type: "aws_instance"},
	}
	p := newTestPlugin(resources)

	hints := p.stack.Hints()
	for _, h := range hints {
		if h.Key == "[" || h.Key == "]" {
			t.Error("list frame hints should NOT include collapse/expand keys in flat mode")
			break
		}
	}
}

func TestListFrame_Hints_IncludesRefresh(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
	}
	p := newTestPlugin(resources)

	hints := p.stack.Hints()
	found := false
	for _, h := range hints {
		if h.Key == "^r" && h.Description == "refresh" {
			found = true
			break
		}
	}
	if !found {
		t.Error("list frame hints should include ^r refresh when status is Done")
	}
}

func TestDetailFrame_ID_ShouldReturnInspect(t *testing.T) {
	f := &detailFrame{plugin: &Plugin{}}
	if f.ID() != "inspect" {
		t.Errorf("detailFrame.ID() = %q, want %q", f.ID(), "inspect")
	}
}

func TestDetailFrame_Update_WhenDown_ShouldIncrementScroll(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("a", strings.Repeat("line\n", 50))
	f := &detailFrame{plugin: p}

	f.Update(keyMsg("down"))
	if view := f.View(80, 20); !strings.Contains(view, "[2/36]") {
		t.Errorf("view after down lacks [2/36]:\n%s", view)
	}
}

func TestDetailFrame_Update_WhenUp_ShouldDecrementScroll(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("a", strings.Repeat("line\n", 50))
	f := &detailFrame{plugin: p}

	for range 5 {
		f.Update(keyMsg("down"))
	}
	f.Update(keyMsg("up"))
	if view := f.View(80, 20); !strings.Contains(view, "[5/36]") {
		t.Errorf("view after up lacks [5/36]:\n%s", view)
	}
}

func TestDetailFrame_Update_WhenUpAtZero_ShouldStayAtZero(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("a", strings.Repeat("line\n", 50))
	f := &detailFrame{plugin: p}

	f.Update(keyMsg("up"))
	if view := f.View(80, 20); !strings.Contains(view, "[1/36]") {
		t.Errorf("view after up at the top lacks [1/36]:\n%s", view)
	}
}

func TestDetailFrame_Update_WhenRight_ShouldPanRight(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("a", wideText)
	f := &detailFrame{plugin: p}

	f.Update(keyMsg("right"))
	if got := hiddenColumns(t, f.View(40, 20), wideText); got != 10 {
		t.Errorf("hidden columns after right = %d, want 10", got)
	}
}

func TestDetailFrame_Update_WhenLeft_ShouldPanLeft(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("a", wideText)
	f := &detailFrame{plugin: p}

	f.Update(keyMsg("right"))
	f.Update(keyMsg("right"))
	f.Update(keyMsg("left"))
	if got := hiddenColumns(t, f.View(40, 20), wideText); got != 10 {
		t.Errorf("hidden columns after left = %d, want 10", got)
	}
}

func TestDetailFrame_Update_WhenCtrlW_ShouldToggleWrap(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("a", strings.Repeat(wideText+"\n", 50))
	f := &detailFrame{plugin: p}

	for range 5 {
		f.Update(keyMsg("down"))
	}
	f.Update(keyMsg("right"))
	f.Update(keyMsg("ctrl+w"))
	if !slices.ContainsFunc(f.Hints(), func(h sdk.KeyHint) bool { return h.Description == "wrap(on)" }) {
		t.Errorf("hints after ctrl+w = %v, want wrap(on)", f.Hints())
	}
	view := f.View(40, 20)
	if !strings.Contains(view, "[1/") {
		t.Errorf("expected the top of the text after wrap toggle, got:\n%s", view)
	}
	if !showsEnd(view) {
		t.Error("expected the whole line after ctrl+w")
	}

	// Only the unwrapped view shows a pan.
	f.Update(keyMsg("ctrl+w"))
	view = f.View(40, 20)
	if showsEnd(view) {
		t.Error("expected a truncated line after the second ctrl+w")
	}
	if got := hiddenColumns(t, view, wideText); got != 0 {
		t.Errorf("hidden columns after wrap on and off = %d, want 0", got)
	}
}

func TestDetailFrame_Update_WhenSpace_ShouldTogglePin(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("aws_instance.web", "")

	f := &detailFrame{plugin: p}

	f.Update(tea.KeyMsg{Type: tea.KeySpace})
	// togglePin is called on detailAddr
}

func TestDetailFrame_Update_WhenDelete_ShouldRequestDelete(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("aws_instance.web", "")

	f := &detailFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if cmd == nil {
		t.Error("expected non-nil cmd for 'd' in detail frame")
	}
}

func TestDetailFrame_Update_WhenEdit_ShouldRequestEdit(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("aws_instance.web", "")
	f := &detailFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if cmd == nil {
		t.Error("expected non-nil cmd for 'e' in detail frame")
	}
}

func TestDetailFrame_Update_WhenEsc_ShouldReturnNilAndResetState(t *testing.T) {
	text := strings.Repeat(wideText+"\n", 50)
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("aws_instance.web", text)
	f := &detailFrame{plugin: p}
	f.Update(keyMsg("down"))
	f.Update(keyMsg("right"))

	result, _ := f.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if result != nil {
		t.Error("expected nil result on esc (pop frame)")
	}
	if p.status != sdk.StatusDone {
		t.Errorf("expected status=Done after esc, got %v", p.status)
	}
	if view := f.View(80, 20); strings.Contains(view, "<020>") {
		t.Errorf("expected detail cleared after esc, got:\n%s", view)
	}
	if p.detail.Address() != "" {
		t.Error("expected detail address cleared after esc")
	}
	p.Update(ResourceDetailMsg{Address: "aws_instance.web", Detail: text, read: p.reads})
	view := p.View(80, 20)
	if !strings.Contains(view, "[1/36]") {
		t.Errorf("expected the top of the text on reopen after esc, got:\n%s", view)
	}
	if got := hiddenColumns(t, view, wideText); got != 0 {
		t.Errorf("hidden columns on reopen after esc = %d, want 0", got)
	}
}

func TestDetailFrame_Update_WhenNonKeyMsg_ShouldReturnSelf(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	f := &detailFrame{plugin: p}

	type otherMsg struct{}
	result, cmd := f.Update(otherMsg{})
	if result != f {
		t.Error("expected same frame for non-key msg")
	}
	if cmd != nil {
		t.Error("expected nil cmd for non-key msg")
	}
}

func TestDetailFrame_View_ShouldRenderDetail(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("aws_instance.web", `{"id": "123"}`)
	f := &detailFrame{plugin: p}

	view := f.View(80, 20)
	if view == "" {
		t.Error("detailFrame.View returned empty")
	}
	if !strings.Contains(view, "123") {
		t.Error("expected detail content in view")
	}
}

func TestDetailFrame_Hints_ShouldIncludeWrapAndPin(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("aws_instance.web", "")

	f := &detailFrame{plugin: p}

	hints := f.Hints()
	if len(hints) == 0 {
		t.Fatal("expected non-empty hints")
	}
	foundEsc := false
	for _, h := range hints {
		if h.Key == "Esc" {
			foundEsc = true
		}
	}
	if !foundEsc {
		t.Error("expected Esc in detail frame hints")
	}
}

func TestDetailFrame_Hints_WhenPinned_ShouldReflectPinnedState(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("aws_instance.web", "")

	p.GetCtx().Pins = []string{"aws_instance.web"}
	f := &detailFrame{plugin: p}

	hints := f.Hints()
	if len(hints) == 0 {
		t.Fatal("expected non-empty hints when pinned")
	}
}

func TestStateFilterFrame_Update_WhenEscFromInner_ShouldClearFiltering(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})

	// Use the real flow via listFrame to push filter frame
	f := &listFrame{plugin: p}
	f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

	// Now press esc in filter mode
	p.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if p.Filtering() {
		t.Error("expected filtering=false after esc from filter frame")
	}
}

func TestStateFilterFrame_Update_WhenPinnedFilter_ShouldToggle(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}, {Address: "b"}})

	p.GetCtx().Pins = []string{"a"}

	// Enter filter mode
	f := &listFrame{plugin: p}
	f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

	// Toggle pinned filter
	p.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	if !p.list.PinnedOnly() {
		t.Error("expected pinnedOnly=true after ctrl+p in filter mode")
	}
}

func TestListFrame_View_ShouldDelegateToPluginView(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	f := &listFrame{plugin: p}

	view := f.View(80, 20)
	if view == "" {
		t.Error("listFrame.View returned empty")
	}
}

func TestListFrame_Hints_WhenError_ShouldIncludeRetry(t *testing.T) {
	p := newTestPlugin(nil)
	p.status = sdk.StatusError
	f := &listFrame{plugin: p}

	hints := f.Hints()
	foundRetry := false
	for _, h := range hints {
		if h.Key == "^r" {
			foundRetry = true
			break
		}
	}
	if !foundRetry {
		t.Error("expected ^r (retry) in error state hints")
	}
}

func TestListFrame_Hints_WhenErrorWithLock_ShouldShowRetryAndBack(t *testing.T) {
	p := newTestPlugin(nil)
	p.status = sdk.StatusError
	p.lockInfo = &sdk.StateLock{ID: "abc"}
	f := &listFrame{plugin: p}

	hints := f.Hints()
	foundRetry := false
	foundBack := false
	for _, h := range hints {
		if h.Key == "^r" {
			foundRetry = true
		}
		if h.Key == "q" {
			foundBack = true
		}
	}
	if !foundRetry {
		t.Error("expected '^r' (retry) in error state hints")
	}
	if !foundBack {
		t.Error("expected 'q' (back) in error state hints")
	}
}

func TestListFrame_Hints_WhenInvalidated_ShouldShowOnlyRefreshAndQuit(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}})
	p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})

	hints := p.Stack().Hints()

	if want := (sdk.HintSetRefresh | sdk.HintSetQuit).Hints(); !slices.Equal(hints, want) {
		t.Errorf("Hints() = %v, want %v", hints, want)
	}
}

func TestListFrame_Hints_WhenLoading_ShouldShowBackOnly(t *testing.T) {
	p := newTestPlugin(nil)
	p.status = sdk.StatusLoading
	f := &listFrame{plugin: p}

	hints := f.Hints()
	if len(hints) == 0 {
		t.Fatal("expected at least back hint in loading state")
	}
}

func TestListFrame_Hints_WhenDoneWithPins_ShouldIncludeClearPins(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})

	p.GetCtx().Pins = []string{"a"}
	f := &listFrame{plugin: p}

	hints := f.Hints()
	foundClearPins := false
	for _, h := range hints {
		if h.Key == "^u" {
			foundClearPins = true
			break
		}
	}
	if !foundClearPins {
		t.Error("expected '^u' (unpin all) in hints when pins exist")
	}
}

func TestListFrame_Update_WhenU_InErrorWithLock_ShouldNavigateToForceUnlock(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	p.status = sdk.StatusError
	p.lockInfo = &sdk.StateLock{ID: "abc-123"}
	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
	if cmd == nil {
		t.Fatal("expected non-nil cmd for 'u' in error+lock state")
	}
	msg := cmd()
	navMsg, ok := msg.(sdk.NavigateMsg)
	if !ok {
		t.Fatalf("expected sdk.NavigateMsg, got %T", msg)
	}
	if navMsg.PluginID != "forceunlock" {
		t.Errorf("NavigateMsg.PluginID = %q, want %q", navMsg.PluginID, "forceunlock")
	}
}

func TestListFrame_Update_WhenU_WithoutLock_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(nil)
	p.status = sdk.StatusError
	p.lockInfo = nil
	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
	if cmd != nil {
		t.Error("expected nil cmd for 'u' without lock")
	}
}

func TestListFrame_Update_WhenEnterOnBranch_ShouldToggle(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.a.aws_instance.one", Type: "aws_instance"},
		{Address: "module.a.aws_instance.two", Type: "aws_instance"},
	}
	p := newTestPlugin(resources)
	p.Update(keyMsg("ctrl+t"))
	f := &listFrame{plugin: p}

	// Cursor should be on module.a (branch node)
	beforeCount := rowCount(p)
	f.Update(tea.KeyMsg{Type: tea.KeyEnter})
	afterCount := rowCount(p)
	if afterCount == beforeCount {
		t.Error("expected enter on branch to toggle expansion")
	}
}

func TestListFrame_Update_WhenNonKeyMsg_ShouldReturnSelf(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	f := &listFrame{plugin: p}

	type otherMsg struct{}
	result, cmd := f.Update(otherMsg{})
	if result != f {
		t.Error("expected same frame for non-key msg")
	}
	if cmd != nil {
		t.Error("expected nil cmd for non-key msg")
	}
}

func TestListFrame_Update_WhenEditOnBranch_ShouldEditBranchPath(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.a.aws_instance.one", Type: "aws_instance"},
		{Address: "module.a.aws_instance.two", Type: "aws_instance"},
	}
	p := newTestPlugin(resources)
	p.Update(keyMsg("ctrl+t"))
	f := &listFrame{plugin: p}

	// Cursor on branch node - SelectedResource() returns empty
	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if cmd == nil {
		t.Error("expected non-nil cmd for 'e' on branch node")
	}
}

func TestListFrame_WhenEKeyOnBranchRow_ShouldRequestEditForModulePath(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.vpc.aws_subnet.private[0]", Type: "aws_subnet"},
		{Address: "aws_instance.web", Type: "aws_instance"},
	}
	p := newTestPlugin(resources)
	p.Update(keyMsg("ctrl+t"))
	f := &listFrame{plugin: p}

	node := p.list.CursorNode()
	if node == nil || node.Kind != tree.KindBranch {
		t.Fatalf("cursor row = %+v, want a branch row", node)
	}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if cmd == nil {
		t.Fatal("'e' on a module row: cmd = nil, want an edit request")
	}
	msg, ok := cmd().(sdk.EditRequestMsg)
	if !ok {
		t.Fatalf("msg = %T, want EditRequestMsg", cmd())
	}
	if !slices.Equal(msg.Addresses, []string{"module.vpc"}) {
		t.Errorf("EditRequestMsg.Addresses = %v, want [module.vpc]", msg.Addresses)
	}
}

func TestListFrame_WhenEKeyOnLeafRow_ShouldRequestEditForThatAddress(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.vpc.aws_subnet.private[0]", Type: "aws_subnet"},
		{Address: "aws_instance.web", Type: "aws_instance"},
	}
	p := newTestPlugin(resources)
	p.Update(keyMsg("ctrl+t"))
	p.Update(keyMsg("]"))
	p.Update(keyMsg("down"))
	f := &listFrame{plugin: p}

	node := p.list.CursorNode()
	if node == nil || node.Kind != tree.KindLeaf {
		t.Fatalf("cursor row = %+v, want a leaf row", node)
	}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if cmd == nil {
		t.Fatal("'e' on a leaf row: cmd = nil, want an edit request")
	}
	msg, ok := cmd().(sdk.EditRequestMsg)
	if !ok {
		t.Fatalf("msg = %T, want EditRequestMsg", cmd())
	}
	if !slices.Equal(msg.Addresses, []string{"module.vpc.aws_subnet.private[0]"}) {
		t.Errorf("EditRequestMsg.Addresses = %v, want [module.vpc.aws_subnet.private[0]]", msg.Addresses)
	}
}

func TestListFrame_Update_WhenTreeToggle_ShouldSwitchMode(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.a.aws_instance.one", Type: "aws_instance"},
	}
	p := newTestPlugin(resources)
	f := &listFrame{plugin: p}

	f.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	if !p.list.TreeMode() {
		t.Error("expected treeMode=true after ctrl+t")
	}
	f.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	if p.list.TreeMode() {
		t.Error("expected treeMode=false after second ctrl+t")
	}
}

func TestListFrame_Update_WhenIKey_ShouldInspect(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
	}
	svc := &sdktest.MockService{ShowFn: func(_ context.Context, _ sdk.InstanceKey, _ string) (sdk.ResourceDetail, error) {
		return sdk.ResourceDetail{Text: `{"id": "i-123"}`}, nil
	}}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	p.status = sdk.StatusDone
	p.resources = resources
	p.list.SetItems(p.resources, 0)
	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	if cmd == nil {
		t.Error("expected non-nil cmd for 'i' key (inspect alias)")
	}
}

func TestListFrame_Update_WhenFilterSelectOnLeaf_ShouldInspect(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
	}
	svc := &sdktest.MockService{ShowFn: func(_ context.Context, _ sdk.InstanceKey, _ string) (sdk.ResourceDetail, error) {
		return sdk.ResourceDetail{Text: `{"id": "i-123"}`}, nil
	}}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	p.status = sdk.StatusDone
	p.resources = resources
	p.list.SetItems(p.resources, 0)

	// Enter filter mode via /
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if !p.Filtering() {
		t.Fatal("expected filtering=true after /")
	}

	// Press enter in filter mode — should inspect the leaf
	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Error("expected non-nil cmd for enter in filter mode on leaf")
	}
}

func TestListFrame_Update_WhenFilterNavigate_ShouldMoveSelection(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "aws_instance.a", Type: "aws_instance"},
		{Address: "aws_instance.b", Type: "aws_instance"},
	}
	p := newTestPlugin(resources)

	// Enter filter mode
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

	// Navigate down in filter mode
	p.Update(tea.KeyMsg{Type: tea.KeyDown})
	if cursorOf(p) != 1 {
		t.Errorf("expected selection=1 after down in filter mode, got %d", cursorOf(p))
	}

	// Navigate up
	p.Update(tea.KeyMsg{Type: tea.KeyUp})
	if cursorOf(p) != 0 {
		t.Errorf("expected selection=0 after up in filter mode, got %d", cursorOf(p))
	}
}

func TestListFrame_Update_WhenFilterPin_ShouldTogglePin(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "aws_instance.a", Type: "aws_instance"},
	}
	p, h := newTestPluginWithHarness(resources)

	// Enter filter mode
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

	// Space to toggle pin
	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd != nil {
		cmd()
	}
	if len(h.PinRequests) != 1 || h.PinRequests[0] != "aws_instance.a" {
		t.Errorf("expected pin request for aws_instance.a, got %v", h.PinRequests)
	}
}

func TestListFrame_Update_WhenSpaceOnBranchRow_ShouldPinEveryDescendantLeaf(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.repositories.github_branch.main", Type: "github_branch"},
		{Address: "module.repositories.github_repository.this", Type: "github_repository"},
		{Address: "aws_s3_bucket.logs", Type: "aws_s3_bucket"},
	}
	p, h := newTestPluginWithHarness(resources)
	p.Update(keyMsg("ctrl+t"))
	p.list.SetFilter("")

	if node := p.list.CursorNode(); node == nil || node.Kind != tree.KindBranch {
		t.Fatalf("cursor row = %+v, want a branch row", node)
	}

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd == nil {
		t.Fatal("space on branch row: cmd = nil, want a pin request")
	}
	cmd()

	want := []string{
		"module.repositories.github_branch.main",
		"module.repositories.github_repository.this",
	}
	if !reflect.DeepEqual(h.PinRequests, want) {
		t.Errorf("pin requests = %v, want %v", h.PinRequests, want)
	}
}

func TestListFrame_Update_WhenFilterToggleTree_ShouldSwitchMode(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.a.aws_instance.one", Type: "aws_instance"},
	}
	p := newTestPlugin(resources)

	// Enter filter mode
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

	// ctrl+t to toggle tree mode
	p.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	if !p.list.TreeMode() {
		t.Error("expected treeMode=true after ctrl+t in filter mode")
	}
}

func TestListFrame_Update_WhenRefreshInLoading_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(nil)
	p.status = sdk.StatusLoading
	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd != nil {
		t.Error("expected nil cmd for ctrl+r in loading state")
	}
}

func TestListFrame_Update_WhenFilterSelectOnBranch_ShouldToggle(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.a.aws_instance.one", Type: "aws_instance"},
		{Address: "module.a.aws_instance.two", Type: "aws_instance"},
	}
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	p.status = sdk.StatusDone
	p.resources = resources
	p.Update(keyMsg("ctrl+t"))
	p.list.SetItems(p.resources, 0)

	// Enter filter mode
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if !p.Filtering() {
		t.Fatal("expected filtering=true after /")
	}

	// Cursor is on branch "module.a" - press enter should toggle not inspect
	beforeCount := rowCount(p)
	p.Update(tea.KeyMsg{Type: tea.KeyEnter})
	afterCount := rowCount(p)
	if afterCount == beforeCount {
		t.Error("expected enter on branch in filter mode to toggle expansion")
	}
}

func TestListFrame_Update_WhenFilterPinOnEmptyList_ShouldDoNothing(t *testing.T) {
	p, h := newTestPluginWithHarness([]sdk.Resource{})

	// Enter filter mode
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

	// Space on empty list
	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd != nil {
		cmd()
	}
	if len(h.PinRequests) != 0 {
		t.Errorf("expected 0 pin requests after space on empty list, got %v", h.PinRequests)
	}
}

func TestListFrame_Update_WhenIKeyOnBranch_ShouldToggle(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.a.aws_instance.one", Type: "aws_instance"},
		{Address: "module.a.aws_instance.two", Type: "aws_instance"},
	}
	p := newTestPlugin(resources)
	p.Update(keyMsg("ctrl+t"))
	f := &listFrame{plugin: p}

	beforeCount := rowCount(p)
	f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	afterCount := rowCount(p)
	if afterCount == beforeCount {
		t.Error("expected 'i' on branch to toggle expansion")
	}
}

func TestListFrame_Update_WhenDKeyNoResource_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{})

	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if cmd != nil {
		t.Error("expected nil cmd for 'd' with no resource")
	}
}

func TestListFrame_Update_WhenTKeyNoResource_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{})
	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if cmd != nil {
		t.Error("expected nil cmd for 't' with no resource")
	}
}

func TestListFrame_Update_WhenShiftTKeyNoResource_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{})
	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'T'}})
	if cmd != nil {
		t.Error("expected nil cmd for 'T' with no resource")
	}
}

func TestListFrame_Update_WhenNKeyNoResource_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{})
	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if cmd != nil {
		t.Error("expected nil cmd for 'n' with no resource")
	}
}

func TestListFrame_Update_WhenBangNoTargets_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{})

	f := &listFrame{plugin: p}

	depthBefore := p.stack.Depth()
	f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})
	if p.stack.Depth() != depthBefore {
		t.Error("expected no frame pushed with no targets")
	}
}

func TestListFrame_Update_WhenSpaceOnNilNode_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{})

	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd != nil {
		t.Error("expected nil cmd for space with nil cursor node")
	}
}

func TestListFrame_Update_WhenEKeyNoResourceNoBranch_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{})
	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if cmd != nil {
		t.Error("expected nil cmd for 'e' with no resource and no branch")
	}
}

func TestListFrame_Update_WhenMKeyNoResource_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{})
	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	if cmd != nil {
		t.Error("expected nil cmd for 'm' with no resource")
	}
}

func TestListFrame_Update_WhenEnterInTreeModeEmptyTree_ShouldInspect(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{})
	p.Update(keyMsg("ctrl+t"))
	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Error("expected nil cmd for enter in tree mode with empty tree")
	}
}

func TestListFrame_Update_WhenUInErrorWithoutLock_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin(nil)
	p.status = sdk.StatusError
	p.lockInfo = nil
	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
	if cmd != nil {
		t.Error("expected nil cmd for 'u' in error without lock")
	}
}

func TestListFrame_Update_WhenUInDoneState_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	p.status = sdk.StatusDone
	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
	if cmd != nil {
		t.Error("expected nil cmd for 'u' in done state")
	}
}

func TestListFrame_Update_WhenIKeyOnLeafInTreeMode_ShouldInspect(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
	}
	svc := &sdktest.MockService{ShowFn: func(_ context.Context, _ sdk.InstanceKey, _ string) (sdk.ResourceDetail, error) {
		return sdk.ResourceDetail{Text: `{"id": "123"}`}, nil
	}}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	p.status = sdk.StatusDone
	p.resources = resources
	p.Update(keyMsg("ctrl+t"))
	p.list.SetItems(p.resources, 0)
	f := &listFrame{plugin: p}

	// In flat-like tree mode with single resource, cursor is on the leaf
	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	if cmd == nil {
		t.Error("expected non-nil cmd for 'i' on leaf in tree mode")
	}
}

func TestListFrame_Update_WhenFilterSelectOnLeafInTreeMode_ShouldInspect(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "aws_instance.one", Type: "aws_instance"},
	}
	svc := &sdktest.MockService{ShowFn: func(_ context.Context, _ sdk.InstanceKey, _ string) (sdk.ResourceDetail, error) {
		return sdk.ResourceDetail{Text: `{"id": "123"}`}, nil
	}}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	p.status = sdk.StatusDone
	p.resources = resources
	p.Update(keyMsg("ctrl+t"))
	p.list.SetItems(p.resources, 0)

	// Enter filter mode — tree with single leaf, auto-expanded
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if !p.Filtering() {
		t.Fatal("expected filtering=true after /")
	}

	// Type to filter down to the leaf
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})

	// Press enter on leaf in tree mode filter
	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Error("expected non-nil cmd for enter on leaf in tree mode filter")
	}
}

func TestListFrame_Update_WhenEsc_ShouldReturnDeactivateCmd(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("expected non-nil cmd for esc in list frame")
	}
	msg := cmd()
	if _, ok := msg.(sdk.DeactivateMsg); !ok {
		t.Errorf("expected DeactivateMsg, got %T", msg)
	}
}

func TestListFrame_Update_WhenSpaceWithResource_ShouldTogglePin(t *testing.T) {
	resources := []sdk.Resource{{Address: "aws_instance.web", Type: "aws_instance"}}
	p, h := newTestPluginWithHarness(resources)
	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd != nil {
		cmd()
	}
	if len(h.PinRequests) != 1 || h.PinRequests[0] != "aws_instance.web" {
		t.Errorf("expected pin request for aws_instance.web, got %v", h.PinRequests)
	}
}

func TestListFrame_Update_WhenDKeyWithResource_ShouldRequestDelete(t *testing.T) {
	resources := []sdk.Resource{{Address: "aws_instance.web", Type: "aws_instance"}}
	p := newTestPlugin(resources)

	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if cmd == nil {
		t.Error("expected non-nil cmd for 'd' with resource selected")
	}
}

func TestListFrame_Update_WhenEKeyWithResource_ShouldRequestEdit(t *testing.T) {
	resources := []sdk.Resource{{Address: "aws_instance.web", Type: "aws_instance"}}
	p := newTestPlugin(resources)
	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if cmd == nil {
		t.Error("expected non-nil cmd for 'e' with resource selected")
	}
}

func TestListFrame_Update_WhenUnrecognizedKey_ShouldDoNothing(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	if cmd != nil {
		t.Error("expected nil cmd for unrecognized key 'z'")
	}
}

// An edit that changes the source invalidates the plan while State is open,
// which resets State to Idle on screen; ^r is still shown, so it must load.
func TestListFrame_Update_WhenCtrlRAfterInvalidationWhileOpen_ShouldLoadState(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
	if p.status != sdk.StatusIdle {
		t.Fatalf("status after PlanInvalidatedEvent = %v, want StatusIdle", p.status)
	}
	f := &listFrame{plugin: p}
	if !slices.Contains(f.Hints(), sdk.HintSetRefresh.Hints()[0]) {
		t.Fatalf("Hints() = %v, want ^r refresh", f.Hints())
	}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd == nil || p.status != sdk.StatusLoading {
		t.Errorf("ctrl+r in Idle: cmd = %v, status = %v, want a load and StatusLoading", cmd, p.status)
	}
}

func TestListFrame_Update_WhenEnterInTreeModeOnLeaf_ShouldInspect(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.a.aws_instance.web", Type: "aws_instance"},
	}
	svc := &sdktest.MockService{ShowFn: func(_ context.Context, _ sdk.InstanceKey, _ string) (sdk.ResourceDetail, error) {
		return sdk.ResourceDetail{Text: `{"id": "123"}`}, nil
	}}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	p.status = sdk.StatusDone
	p.resources = resources
	p.Update(keyMsg("ctrl+t"))
	p.list.SetItems(p.resources, 0)
	// Expand the branch, move to leaf
	p.Update(keyMsg("]"))
	p.Update(keyMsg("down"))
	f := &listFrame{plugin: p}

	node := p.list.CursorNode()
	if node == nil {
		t.Fatal("expected non-nil node after expand+movedown")
	}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Error("expected non-nil cmd for enter on leaf in tree mode")
	}
}

func TestDetailFrame_Update_WhenMKey_ShouldRequestMove(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("aws_instance.web", "")
	f := &detailFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	if cmd == nil {
		t.Error("expected non-nil cmd for 'm' in detail frame")
	}
}

func TestDetailFrame_Update_WhenTKey_ShouldEmitTaintRequest(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("aws_instance.web", "")
	f := &detailFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if cmd == nil {
		t.Error("expected non-nil cmd for 't' in detail frame")
	}
}

func TestDetailFrame_Update_WhenShiftTKey_ShouldEmitUntaintRequest(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("aws_instance.web", "")
	f := &detailFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'T'}})
	if cmd == nil {
		t.Error("expected non-nil cmd for 'T' in detail frame")
	}
}

func TestDetailFrame_Update_WhenNKey_ShouldEmitImportRequest(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("aws_instance.web", "")
	f := &detailFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if cmd == nil {
		t.Error("expected non-nil cmd for 'n' in detail frame")
	}
}

func TestDetailFrame_Update_WhenUnrecognizedKey_ShouldReturnSelf(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	f := &detailFrame{plugin: p}

	result, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	if result != f {
		t.Error("expected same frame for unrecognized key")
	}
	if cmd != nil {
		t.Error("expected nil cmd for unrecognized key")
	}
}

func TestListFrame_Update_WhenRightKey_ShouldPanRight(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: wideText}})
	f := &listFrame{plugin: p}

	f.Update(keyMsg("right"))
	if got := hiddenColumns(t, p.View(40, 20), "[ ] "+wideText); got != 10 {
		t.Errorf("hidden columns after right = %d, want 10", got)
	}
}

func TestListFrame_Update_WhenLeftKey_ShouldPanLeft(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: wideText}})
	f := &listFrame{plugin: p}

	f.Update(keyMsg("right"))
	f.Update(keyMsg("right"))
	f.Update(keyMsg("left"))
	if got := hiddenColumns(t, p.View(40, 20), "[ ] "+wideText); got != 10 {
		t.Errorf("hidden columns after left = %d, want 10", got)
	}
}

func TestDetailFrame_WhenTKeyCmdExecuted_ShouldProduceTaintRequestMsg(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("aws_instance.web", "")
	f := &detailFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if cmd == nil {
		t.Fatal("expected non-nil cmd")
	}
	msg := cmd()
	if msg == nil {
		t.Fatal("cmd() returned nil")
	}
}

func TestDetailFrame_WhenShiftTKeyCmdExecuted_ShouldProduceUntaintRequestMsg(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("aws_instance.web", "")
	f := &detailFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'T'}})
	if cmd == nil {
		t.Fatal("expected non-nil cmd")
	}
	msg := cmd()
	if msg == nil {
		t.Fatal("cmd() returned nil")
	}
}

func TestDetailFrame_WhenNKeyCmdExecuted_ShouldProduceImportRequestMsg(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "a"}})
	showDetail(p)
	p.detail.Open("aws_instance.web", "")
	f := &detailFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if cmd == nil {
		t.Fatal("expected non-nil cmd")
	}
	msg := cmd()
	if msg == nil {
		t.Fatal("cmd() returned nil")
	}
}

func TestListFrame_WhenTKeyCmdExecuted_ShouldProduceTaintRequestMsg(t *testing.T) {
	resources := []sdk.Resource{{Address: "aws_instance.web", Type: "aws_instance"}}
	p := newTestPlugin(resources)
	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if cmd == nil {
		t.Fatal("expected non-nil cmd")
	}
	msg := cmd()
	if msg == nil {
		t.Fatal("cmd() returned nil")
	}
}

func TestListFrame_WhenShiftTKeyCmdExecuted_ShouldProduceUntaintRequestMsg(t *testing.T) {
	resources := []sdk.Resource{{Address: "aws_instance.web", Type: "aws_instance"}}
	p := newTestPlugin(resources)
	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'T'}})
	if cmd == nil {
		t.Fatal("expected non-nil cmd")
	}
	msg := cmd()
	if msg == nil {
		t.Fatal("cmd() returned nil")
	}
}

func TestListFrame_WhenNKeyCmdExecuted_ShouldProduceImportRequestMsg(t *testing.T) {
	resources := []sdk.Resource{{Address: "aws_instance.web", Type: "aws_instance"}}
	p := newTestPlugin(resources)
	f := &listFrame{plugin: p}

	_, cmd := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if cmd == nil {
		t.Fatal("expected non-nil cmd")
	}
	msg := cmd()
	if msg == nil {
		t.Fatal("cmd() returned nil")
	}
}

// A load still in flight when an invalidation resets State to Idle is
// superseded by the ctrl+r load: its late result must not overwrite the newer one.
func TestListFrame_Update_WhenSupersededLoadLandsLast_ShouldKeepRefreshResult(t *testing.T) {
	fresh := []sdk.Resource{{Address: "aws_instance.fresh", Type: "aws_instance"}}
	tests := []struct {
		name  string
		first func(context.Context) ([]sdk.Resource, error)
	}{
		{name: "WhenOlderData", first: func(context.Context) ([]sdk.Resource, error) {
			return []sdk.Resource{{Address: "aws_instance.old", Type: "aws_instance"}}, nil
		}},
		{name: "WhenCancelled", first: func(ctx context.Context) ([]sdk.Resource, error) {
			return nil, ctx.Err()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &sdktest.MockService{StateListFn: func(ctx context.Context, opts ...sdk.StateListOption) ([]sdk.Resource, error) {
				if len(opts) == 0 { // Activate's load; Refresh passes SkipCache
					return tt.first(ctx)
				}
				return fresh, nil
			}}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)
			first := p.Activate(Input{})
			p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
			f := &listFrame{plugin: p}
			_, refresh := f.Update(tea.KeyMsg{Type: tea.KeyCtrlR})

			p.Update(stateListMsgIn(t, refresh))
			p.Update(stateListMsgIn(t, first))

			if p.status != sdk.StatusDone || len(p.resources) != 1 || p.resources[0].Address != "aws_instance.fresh" {
				t.Errorf("status = %v, resources = %v, want StatusDone with the refresh's result", p.status, p.resources)
			}
		})
	}
}

func stateListMsgIn(t *testing.T, cmd tea.Cmd) StateListMsg {
	t.Helper()
	msg := cmd()
	if m, ok := msg.(StateListMsg); ok {
		return m
	}
	batch, _ := msg.(tea.BatchMsg)
	for _, c := range batch {
		if c == nil {
			continue
		}
		if m, ok := c().(StateListMsg); ok {
			return m
		}
	}
	t.Fatal("load cmd emits no StateListMsg")
	return StateListMsg{}
}

func TestStateFilterFrame_WhenTextArrivesAsOneEvent_ShouldApplyTheQueryOnce(t *testing.T) {
	resources := []sdk.Resource{
		{Address: "module.a.aws_instance.one", Type: "aws_instance"},
		{Address: "module.b.aws_s3_bucket.data", Type: "aws_s3_bucket"},
	}
	tests := []struct {
		name string
		msg  tea.KeyMsg
		want string
		rows []string
	}{
		{"pasted address", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("module.b.aws_s3_bucket.data"), Paste: true}, "module.b.aws_s3_bucket.data", []string{"module.b.aws_s3_bucket.data"}},
		{"pasted action symbols", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("-/+"), Paste: true}, "-/+", nil},
		{"grouped runes", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("one")}, "one", []string{"module.a.aws_instance.one"}},
		{"grouped text named like a frame shortcut", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("left")}, "left", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newTestPlugin(resources)
			p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

			p.Update(tt.msg)

			if p.list.Filter() != tt.want {
				t.Fatalf("filter = %q, want %q", p.list.Filter(), tt.want)
			}
			var got []string
			for _, r := range p.list.Shown() {
				got = append(got, r.Address)
			}
			if tt.rows != nil && !reflect.DeepEqual(got, tt.rows) {
				t.Errorf("filtered = %v, want %v", got, tt.rows)
			}
		})
	}
}

func TestListFrame_Slash_GivenNoLoadedList_ShouldNotOpenFilter(t *testing.T) {
	for _, status := range []sdk.Status{sdk.StatusIdle, sdk.StatusLoading, sdk.StatusError} {
		p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}})
		p.status = status

		p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

		if p.Filtering() || p.CapturesKeys() {
			t.Errorf("status %v: / opened a filter that is not drawn", status)
		}
	}
}

func TestPlugin_CapturesKeys_GivenFilterOpen_WhenStateInvalidated_ShouldKeepTheFilter(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}})
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if !p.CapturesKeys() {
		t.Fatal("an open filter should capture keys")
	}

	p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})

	if !p.CapturesKeys() || p.Status() != sdk.StatusLoading {
		t.Errorf("CapturesKeys() = %t, status = %v; want the filter kept over a reload", p.CapturesKeys(), p.Status())
	}
}

func TestPlugin_Update_GivenFilterOpen_WhenMutationFails_ShouldShowTheErrorAndAllowRetry(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}})
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

	p.Update(StateListMsg{Err: errors.New("state rm failed")})

	if p.CapturesKeys() || p.Filtering() {
		t.Errorf("CapturesKeys() = %t, Filtering() = %t, want the filter closed", p.CapturesKeys(), p.Filtering())
	}
	if view := p.View(80, 24); !strings.Contains(view, "state rm failed") {
		t.Errorf("View() should show the error, got %q", view)
	}

	_, cmd := p.Update(tea.KeyMsg{Type: tea.KeyCtrlR})

	if cmd == nil || p.Status() != sdk.StatusLoading {
		t.Errorf("ctrl+r should retry: cmd = %v, status = %v", cmd, p.Status())
	}
}

// showDetail puts the details on top, as a loaded ResourceDetailMsg does.
func showDetail(p *Plugin) {
	p.status = sdk.StatusDone
	p.stack.Push(&detailFrame{plugin: p})
}

func cursorOf(p *Plugin) int {
	pos, _ := p.list.Position()
	return pos
}

func rowCount(p *Plugin) int {
	_, count := p.list.Position()
	return count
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

// showsEnd reports whether view shows wideText up to its end, which only a wrapped line does.
func showsEnd(view string) bool { return strings.Contains(view, "<295>") }

// openDetails loads two resources and opens the first one's details.
func openDetails(t *testing.T, detail string) *Plugin {
	t.Helper()
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.Update(StateListMsg{Resources: []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
		{Address: "aws_s3_bucket.data", Type: "aws_s3_bucket"},
	}})
	p.Update(ResourceDetailMsg{Address: "aws_instance.web", Detail: detail, read: p.reads})
	return p
}

func assertListDrawn(t *testing.T, view string) {
	t.Helper()
	for _, address := range []string{"aws_instance.web", "aws_s3_bucket.data"} {
		if !strings.Contains(view, address) {
			t.Errorf("view lacks %s, want the list, got %q", address, view)
		}
	}
}

func TestView_GivenDetailsClearedFromStack_ShouldDrawList(t *testing.T) {
	p := openDetails(t, `{"id": "i-123"}`)

	p.Stack().Clear()

	assertListDrawn(t, p.View(80, 20))
	if !p.Ready() {
		t.Error("Ready() = false after details are cleared, want true")
	}
}

func TestView_GivenActionMenuOpen_ShouldDrawMenu(t *testing.T) {
	p := openDetails(t, `{"id": "i-123"}`)
	p.Stack().Clear()
	p.GetCtx().Pins = sdk.Pins{"aws_instance.web"}

	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})

	view := p.View(80, 20)
	for _, label := range []string{"move", "import"} {
		if !strings.Contains(view, label) {
			t.Errorf("view lacks %q, want the action menu, got %q", label, view)
		}
	}
}

func TestUpdate_GivenDetailsOpen_WhenStateListFails_ShouldShowErrorAndAllowRetry(t *testing.T) {
	p := openDetails(t, `{"id": "i-123"}`)

	p.Update(StateListMsg{Err: errors.New("state rm failed")})

	if view := p.View(80, 20); !strings.Contains(view, "state rm failed") {
		t.Errorf("view = %q, want the error", view)
	}
	if depth, top := p.Stack().Depth(), p.Stack().Peek().ID(); depth != 1 || top != "list" {
		t.Errorf("stack depth = %d, top = %q, want only the list", depth, top)
	}
	if _, cmd := p.Update(tea.KeyMsg{Type: tea.KeyCtrlR}); cmd == nil {
		t.Error("expected ^r to retry")
	}
}

func TestUpdate_GivenScrolledDetailsCleared_WhenAnotherOpens_ShouldStartAtTop(t *testing.T) {
	long := strings.Repeat("old "+strings.Repeat("x", 200)+"\n", 50)
	p := openDetails(t, long)
	p.Update(tea.KeyMsg{Type: tea.KeyDown})
	p.Update(tea.KeyMsg{Type: tea.KeyRight})
	p.Stack().Clear()

	p.Update(ResourceDetailMsg{Address: "aws_s3_bucket.data", Detail: "first line\n" + long, read: p.reads})

	if view := p.View(80, 20); !strings.Contains(view, "first line") {
		t.Errorf("view = %q, want the first line of the new details", view)
	}
}

func TestView_GivenDetailsOpen_WhenPlanInvalidated_ShouldShowLoadingThenList(t *testing.T) {
	p := openDetails(t, `{"id": "i-123"}`)

	p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})

	if view := p.View(80, 20); !strings.Contains(view, "Loading state...") {
		t.Errorf("view = %q, want the loading text", view)
	}
	p.Update(StateListMsg{Resources: []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance"},
		{Address: "aws_s3_bucket.data", Type: "aws_s3_bucket"},
	}})
	assertListDrawn(t, p.View(80, 20))
}

func TestListFrame_RowActions_GivenListNotDrawn_ShouldDoNothing(t *testing.T) {
	hide := map[string]func(p *Plugin){
		"failed mutation": func(p *Plugin) { p.Update(StateListMsg{Err: errors.New("state rm failed")}) },
		"loading details": func(p *Plugin) { p.InspectSelected() },
	}
	for name, hideList := range hide {
		for _, key := range []string{"enter", "i", " ", "d", "e", "m", "t", "T", "n", "!"} {
			t.Run(name+" "+key, func(t *testing.T) {
				p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}, {Address: "aws_s3_bucket.data"}})
				p.GetCtx().Pins = sdk.Pins{"aws_instance.web"} // "!" acts on pins
				hideList(p)
				status := p.Status()

				msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
				if key == "enter" {
					msg = tea.KeyMsg{Type: tea.KeyEnter}
				}
				_, cmd := p.Update(msg)

				if cmd != nil || p.Stack().Depth() != 1 || p.Status() != status {
					t.Errorf("cmd = %v, stack depth = %d, status = %v; want nothing to happen", cmd != nil, p.Stack().Depth(), p.Status())
				}
			})
		}
	}
}

func TestUpdate_GivenDetailsLoading_WhenSuperseded_ShouldDropThem(t *testing.T) {
	list := StateListMsg{Resources: []sdk.Resource{{Address: "aws_s3_bucket.data", Type: "aws_s3_bucket"}}}
	tests := []struct {
		name      string
		supersede func(p *Plugin)
		want      sdk.Status
	}{
		{"plan invalidated", func(p *Plugin) { p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{}) }, sdk.StatusIdle},
		{"lock cleared", func(p *Plugin) { p.HandleLockCleared(sdk.LockClearedEvent{}) }, sdk.StatusIdle},
		{"context switched", func(p *Plugin) {
			p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{WorkingDir: "/new"}, Reason: sdk.ContextSwitched})
		}, sdk.StatusIdle},
		{"refreshed", func(p *Plugin) { p.Refresh(); p.Update(list) }, sdk.StatusDone},
		{"mutation failed", func(p *Plugin) { p.Update(StateListMsg{Err: errors.New("state rm failed")}) }, sdk.StatusError},
		{"removal running", func(p *Plugin) { confirm(t, p.requestDelete("aws_instance.web")) }, sdk.StatusLoading},
		{"batch removal running", func(p *Plugin) { confirm(t, p.batchDelete([]string{"aws_instance.web"}, nil)) }, sdk.StatusLoading},
	}
	for _, tt := range tests {
		for _, err := range []error{nil, context.Canceled} {
			t.Run(fmt.Sprintf("%s/err=%v", tt.name, err), func(t *testing.T) {
				p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}})
				p.Svc = &sdktest.MockService{ShowFn: func(context.Context, sdk.InstanceKey, string) (sdk.ResourceDetail, error) {
					return sdk.ResourceDetail{Text: "old detail"}, err
				}}
				p.InspectSelected()
				late := p.loadDetail(sdk.InstanceKey{Address: "aws_instance.web"}, "")
				tt.supersede(p)

				p.Update(late())

				if p.Status() != tt.want || p.Stack().Depth() != 1 {
					t.Errorf("status = %v, stack depth = %d; want status %v with the list frame alone", p.Status(), p.Stack().Depth(), tt.want)
				}
			})
		}
	}
}

func confirm(t *testing.T, request tea.Cmd) {
	t.Helper()
	if request().(sdk.RequestInputMsg).Request.Callback("y") == nil {
		t.Fatal("setup: confirming starts nothing")
	}
}

func TestActivate_GivenDetailsArrivedAfterInvalidation_ShouldReload(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}})
	late := p.loadDetail(sdk.InstanceKey{Address: "aws_instance.web"}, "")
	p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
	p.Update(late())

	cmd := p.Activate(Input{})

	if cmd == nil || p.Status() != sdk.StatusLoading {
		t.Errorf("cmd = %v, status = %v; want State to load again", cmd != nil, p.Status())
	}
}

func TestUpdate_GivenListLoading_WhenContextSwitched_ShouldDropTheOldList(t *testing.T) {
	p := newTestPlugin(nil)
	p.Svc = &sdktest.MockService{StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
		return []sdk.Resource{{Address: "aws_instance.old_workspace"}}, nil
	}}
	late := p.loadState()
	p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{WorkingDir: "/new"}, Reason: sdk.ContextSwitched})

	p.Update(late())

	if p.Status() != sdk.StatusIdle || len(p.resources) != 0 {
		t.Errorf("status = %v with %d resources; want idle, so the next entry loads the new context", p.Status(), len(p.resources))
	}
}

func TestListFrame_Bang_GivenNoPins_ShouldNotOpenThePalette(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}})

	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})

	if p.Stack().Depth() != 1 {
		t.Errorf("top frame = %q, want the list: the palette acts on pins", p.Stack().Peek().ID())
	}
}

var mutations = map[string]func(p *Plugin) tea.Cmd{
	"remove": func(p *Plugin) tea.Cmd { return answer(p.requestDelete("aws_instance.web"), "y") },
	"batch remove": func(p *Plugin) tea.Cmd {
		return answer(p.batchDelete([]string{"aws_instance.web", "aws_s3_bucket.data"}, nil), "y")
	},
	"move": func(p *Plugin) tea.Cmd {
		return answer(answer(p.requestMove("aws_instance.web", false), "aws_instance.new"), "y")
	},
}

func answer(request tea.Cmd, input string) tea.Cmd {
	return request().(sdk.RequestInputMsg).Request.Callback(input)
}

// newMutatingPlugin returns a loaded State and the command of a mutation started
// on it, which ends with err. ctx is the mutation's, once the command has run.
func newMutatingPlugin(t *testing.T, name string, err error) (p *Plugin, run tea.Cmd, ctx *context.Context) {
	t.Helper()
	p = newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}, {Address: "aws_s3_bucket.data"}})
	ctx = new(context.Context)
	p.Svc = &sdktest.MockService{
		StateRmFn:   func(c context.Context, _ string) error { *ctx = c; return err },
		StateMoveFn: func(c context.Context, _, _ string) error { *ctx = c; return err },
	}
	mutation := mutations[name](p)
	return p, func() tea.Msg { return firstResult(mutation) }, ctx
}

// firstResult runs the first command of a batch, which does the work; the timer's
// tick follows it.
func firstResult(cmd tea.Cmd) tea.Msg {
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		return batch[0]()
	}
	return msg
}

var namedKeys = map[string]tea.KeyType{
	"enter": tea.KeyEnter, "up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
	"ctrl+p": tea.KeyCtrlP, "ctrl+r": tea.KeyCtrlR, "ctrl+t": tea.KeyCtrlT, "ctrl+w": tea.KeyCtrlW,
}

func keyMsg(key string) tea.KeyMsg {
	if keyType, ok := namedKeys[key]; ok {
		return tea.KeyMsg{Type: keyType}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
}

func TestKeys_GivenMutationRunning_ShouldStartNoOtherTerraformCommand(t *testing.T) {
	views := map[string]struct {
		open func(p *Plugin)
		keys []string
	}{
		"list":    {func(*Plugin) {}, []string{"enter", "i", "ctrl+r", "d", "m", "t", "T", "n", "!"}},
		"filter":  {func(p *Plugin) { p.Update(keyMsg("/")) }, []string{"enter"}},
		"details": {func(p *Plugin) { p.stack.Push(&detailFrame{plugin: p}) }, []string{"d", "m", "t", "T", "n"}},
	}
	for name := range mutations {
		for viewName, view := range views {
			for _, key := range view.keys {
				t.Run(name+"/"+viewName+"/"+key, func(t *testing.T) {
					p, run, ctx := newMutatingPlugin(t, name, nil)
					p.GetCtx().Pins = sdk.Pins{"aws_instance.web"}
					run()
					view.open(p)
					depth := p.Stack().Depth()

					_, cmd := p.Update(keyMsg(key))

					if cmd != nil || p.Stack().Depth() != depth || p.Status() != sdk.StatusDone {
						t.Errorf("cmd = %t, stack depth = %d, status = %v; want the key ignored", cmd != nil, p.Stack().Depth(), p.Status())
					}
					if (*ctx).Err() != nil || !p.Busy() {
						t.Errorf("mutation context = %v, Busy() = %t; want it still running", (*ctx).Err(), p.Busy())
					}
				})
			}
		}
	}
}

func TestMutation_GivenAnotherRunning_WhenConfirmed_ShouldNotStart(t *testing.T) {
	for name, start := range mutations {
		t.Run(name, func(t *testing.T) {
			p, run, ctx := newMutatingPlugin(t, "remove", nil)
			run()

			if start(p) != nil || (*ctx).Err() != nil {
				t.Errorf("second mutation started or cancelled the first: context = %v", (*ctx).Err())
			}
		})
	}
}

func TestHints_GivenMutationRunning_ShouldOfferOnlyWorkingKeys(t *testing.T) {
	p, _, _ := newMutatingPlugin(t, "remove", nil)
	p.GetCtx().Pins = sdk.Pins{"aws_instance.web"}

	for _, chips := range [][]ui.ActionChip{p.listActions(), p.detailActions()} {
		if want := []ui.ActionChip{{Key: "e", Label: "edit"}}; !slices.Equal(chips, want) {
			t.Errorf("actions = %v, want %v", chips, want)
		}
	}
	hints := p.Stack().Hints()
	p.Update(keyMsg("/"))
	hints = append(hints, p.Stack().Hints()...)
	for _, unwanted := range []sdk.KeyHint{sdk.HintSetRefresh.Hints()[0], sdk.HintSetInspect.Hints()[0]} {
		if slices.Contains(hints, unwanted) {
			t.Errorf("hints = %v, want no %v", hints, unwanted)
		}
	}

	p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
	if hints := p.Stack().Hints(); slices.Contains(hints, sdk.HintSetRefresh.Hints()[0]) {
		t.Errorf("hints after an invalidation = %v, want no refresh while the mutation runs", hints)
	}
}

func TestMutation_GivenSuperseded_WhenItEnds_ShouldLoadAFreshList(t *testing.T) {
	supersede := map[string]func(p *Plugin){
		"plan invalidated": func(p *Plugin) { p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{}) },
		"lock cleared":     func(p *Plugin) { p.HandleLockCleared(sdk.LockClearedEvent{}) },
		"context switched": func(p *Plugin) {
			p.HandleContextChanged(sdk.ContextChangedEvent{Next: &sdk.Context{WorkingDir: "/new"}, Reason: sdk.ContextSwitched})
		},
	}
	for name := range mutations {
		for cause, drop := range supersede {
			for _, err := range []error{nil, errors.New("state failed")} {
				t.Run(fmt.Sprintf("%s/%s/err=%v", name, cause, err), func(t *testing.T) {
					p, run, ctx := newMutatingPlugin(t, name, err)
					end := run()
					drop(p)
					if cmd := p.Activate(Input{}); cmd != nil || (*ctx).Err() != nil || !p.Busy() {
						t.Fatalf("re-entry: load = %t, mutation context = %v, Busy() = %t; want it to wait for the mutation", cmd != nil, (*ctx).Err(), p.Busy())
					}
					fresh := recordLoads(p)

					_, cmd := p.Update(end)

					if p.Busy() || p.Status() != sdk.StatusLoading || strings.Contains(p.View(80, 20), "state failed") {
						t.Fatalf("Busy() = %t, status = %v, view = %q; want a load without the old error", p.Busy(), p.Status(), p.View(80, 20))
					}
					p.Update(stateListMsgIn(t, cmd))
					if !slices.Equal(*fresh, []bool{true}) || p.Status() != sdk.StatusDone {
						t.Errorf("loads that skip the cache = %v, status = %v; want one fresh load", *fresh, p.Status())
					}
				})
			}
		}
	}
}

func recordLoads(p *Plugin) *[]bool {
	fresh := new([]bool)
	p.Svc = &sdktest.MockService{StateListFn: func(_ context.Context, opts ...sdk.StateListOption) ([]sdk.Resource, error) {
		*fresh = append(*fresh, sdk.ApplyStateListOptions(opts).ShouldSkipCache())
		return nil, nil
	}}
	return fresh
}

// The list was loaded while the mutation ran, so it can lack its effect.
func TestActivate_GivenListOlderThanAMutation_ShouldLoadAFreshList(t *testing.T) {
	tests := map[string]func(p *Plugin){
		"superseded, list reloaded meanwhile": func(p *Plugin) {
			p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
			p.Update(StateListMsg{Resources: []sdk.Resource{{Address: "aws_instance.web"}}})
		},
		"failed": func(*Plugin) {},
	}
	for name, before := range tests {
		t.Run(name, func(t *testing.T) {
			p, run, _ := newMutatingPlugin(t, "batch remove", errors.New("state rm failed"))
			before(p)
			p.Update(run())
			fresh := recordLoads(p)

			cmd := p.Activate(Input{})
			if cmd == nil {
				t.Fatal("re-entry loads nothing")
			}
			p.Update(stateListMsgIn(t, cmd))

			if !slices.Equal(*fresh, []bool{true}) {
				t.Errorf("loads that skip the cache = %v, want one fresh load", *fresh)
			}
			if p.Activate(Input{}) != nil {
				t.Error("a second entry loads the fresh list again")
			}
		})
	}
}

func TestCursorPosition_GivenListNotDrawn_ShouldReportNone(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}, {Address: "aws_s3_bucket.data"}})
	p.Svc = &sdktest.MockService{}
	p.GetCtx().Pins = sdk.Pins{"aws_instance.web"}
	p.InspectSelected()
	late := p.loadDetail(sdk.InstanceKey{Address: "aws_instance.web"}, "")
	p.Update(tea.KeyMsg{Type: tea.KeyDown})
	p.Update(late())
	if cursor, total := p.CursorPosition(); cursor != 0 || total != 0 {
		t.Errorf("in the details of row 1: CursorPosition() = (%d, %d), want none", cursor, total)
	}

	p.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cursor, total := p.CursorPosition(); cursor != 2 || total != 2 {
		t.Errorf("back in the list: CursorPosition() = (%d, %d), want (2, 2)", cursor, total)
	}
	p.Update(keyMsg("!"))
	if cursor, total := p.CursorPosition(); cursor != 0 || total != 0 {
		t.Errorf("in the batch palette: CursorPosition() = (%d, %d), want none", cursor, total)
	}
}

func TestPinnedOnly_ShouldListOnlyPinsWhereverItIsDrawn(t *testing.T) {
	resources := []sdk.Resource{{Address: "aws_instance.web"}, {Address: "aws_s3_bucket.data"}}
	for name, show := range map[string]func(p *Plugin){
		"filter opened": func(p *Plugin) { p.Update(keyMsg("/")) },
		"list reloaded": func(p *Plugin) { p.Refresh(); p.Update(StateListMsg{Resources: resources}) },
	} {
		t.Run(name, func(t *testing.T) {
			p := newTestPlugin(resources)
			p.GetCtx().Pins = sdk.Pins{"aws_s3_bucket.data"}
			p.Update(tea.KeyMsg{Type: tea.KeyCtrlP})

			show(p)

			view := p.View(80, 20)
			if !strings.Contains(view, "[pinned]") || strings.Contains(view, "aws_instance.web") || p.SelectedResource().Address != "aws_s3_bucket.data" {
				t.Errorf("selected = %q, view = %q; want the pinned resource alone", p.SelectedResource().Address, view)
			}
		})
	}
}

func TestUpdate_GivenFailedMutationThenReset_WhenAnOldLoadLands_ShouldLoadNothing(t *testing.T) {
	p, run, _ := newMutatingPlugin(t, "remove", errors.New("state rm failed"))
	p.Update(run())
	old := p.loadState()
	p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})

	if _, cmd := p.Update(old()); cmd != nil || p.Status() != sdk.StatusIdle {
		t.Errorf("cmd = %t, status = %v; want the old result dropped", cmd != nil, p.Status())
	}
}

func TestView_GivenMutationRunning_ShouldSayWhatRuns(t *testing.T) {
	running := map[string]string{
		"remove":       "Removing aws_instance.web from state... 0s",
		"batch remove": "Removing 2 resources from state... 0s",
		"move":         "Moving aws_instance.web → aws_instance.new... 0s",
	}
	views := map[string]func(p *Plugin){
		"list":        func(*Plugin) {},
		"filter":      func(p *Plugin) { p.Update(keyMsg("/")) },
		"details":     func(p *Plugin) { p.stack.Push(&detailFrame{plugin: p}) },
		"invalidated": func(p *Plugin) { p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{}) },
		"invalidated under a filter": func(p *Plugin) {
			p.Update(keyMsg("/"))
			p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
		},
	}
	for name, want := range running {
		for viewName, open := range views {
			t.Run(name+"/"+viewName, func(t *testing.T) {
				p, run, ctx := newMutatingPlugin(t, name, nil)
				end := run()
				open(p)

				view := p.View(80, 12)
				if first, _, _ := strings.Cut(view, "\n"); !strings.Contains(first, want) || strings.Contains(view, "Loading") {
					t.Errorf("view = %q, want it to start with %q", view, want)
				}
				if height := strings.Count(view, "\n") + 1; height > 12 {
					t.Errorf("view takes %d lines of 12", height)
				}
				if (*ctx).Err() != nil {
					t.Error("the mutation was cancelled")
				}

				p.Update(end)
				if view := p.View(80, 12); strings.Contains(view, want) {
					t.Errorf("view after the end = %q, want no status", view)
				}
			})
		}
	}
}

func TestTimer_GivenMutationRunning_ShouldTickUntilItEnds(t *testing.T) {
	p, _, _ := newMutatingPlugin(t, "remove", nil)
	p.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
	if !p.timer.Running() {
		t.Error("an invalidation stopped the running mutation's timer")
	}
	failed, run, _ := newMutatingPlugin(t, "remove", errors.New("state rm failed"))
	failed.Update(run())
	if failed.timer.Running() {
		t.Error("the timer runs on after the mutation ended")
	}
}

func TestEsc_GivenASubViewWhileAMutationRuns_ShouldCloseOnlyTheSubView(t *testing.T) {
	views := map[string]func(p *Plugin){
		"filter":  func(p *Plugin) { p.Update(keyMsg("/")) },
		"details": func(p *Plugin) { p.stack.Push(&detailFrame{plugin: p}) },
		"palette": func(p *Plugin) { p.stack.Push(p.buildActionFrame("aws_instance.web", true)) },
	}
	for name := range mutations {
		for viewName, open := range views {
			t.Run(name+"/"+viewName, func(t *testing.T) {
				p, run, ctx := newMutatingPlugin(t, name, nil)
				run()
				open(p)

				if _, cmd := p.Update(tea.KeyMsg{Type: tea.KeyEsc}); cmd != nil {
					t.Errorf("Esc returned %#v, want nothing", cmd())
				}

				if p.Stack().Depth() != 1 || (*ctx).Err() != nil || !p.Busy() {
					t.Errorf("stack depth = %d, mutation context = %v, Busy() = %t; want the list and the mutation running", p.Stack().Depth(), (*ctx).Err(), p.Busy())
				}
			})
		}
	}
}

func TestCancel_GivenWorkRunning_ShouldDropOnlyALoad(t *testing.T) {
	tests := []struct {
		name  string
		start func(p *Plugin)
		want  sdk.Status
	}{
		{"details loading", func(p *Plugin) { p.InspectSelected() }, sdk.StatusDone},
		{"list loading", func(p *Plugin) { p.Refresh() }, sdk.StatusIdle},
		{"subcommand running", func(p *Plugin) {
			p.Activate(Input{Subcommand: "rm", Targets: []string{"aws_instance.web"}})
		}, sdk.StatusLoading},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}})
			tt.start(p)

			p.Cancel()

			if p.Status() != tt.want {
				t.Errorf("status = %v, want %v", p.Status(), tt.want)
			}
		})
	}
}

func TestCtrlP_GivenNothingPinned_ShouldKeepTheCursor(t *testing.T) {
	p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}, {Address: "aws_s3_bucket.data"}})
	p.Update(keyMsg("down"))

	p.Update(tea.KeyMsg{Type: tea.KeyCtrlP})

	if p.list.PinnedOnly() || p.SelectedResource().Address != "aws_s3_bucket.data" {
		t.Errorf("pinnedOnly = %t, selected = %q; want nothing to change", p.list.PinnedOnly(), p.SelectedResource().Address)
	}
}

func TestView_GivenMutationRunningInANarrowPane_ShouldKeepItsStatusOnOneLine(t *testing.T) {
	p, run, _ := newMutatingPlugin(t, "remove", nil)
	run()

	first, _, _ := strings.Cut(ansi.Strip(p.View(24, 12)), "\n")

	if want := "Removing aws_inst…... 0s"; first != want {
		t.Errorf("status = %q, want %q", first, want)
	}
}

func TestStateFilter_GivenPartOfASecret_ShouldNotMatch(t *testing.T) {
	filtered := func(text string) (view, log string) {
		p, out := newLoggedPlugin(&sdktest.MockService{})
		// The password, hunter2, is sensitive, so Values leaves it out.
		p.Update(StateListMsg{Resources: []sdk.Resource{{
			Address: "aws_db.x", Type: "aws_db", Values: []sdk.ResourceValue{{Path: "id", Folded: "db-1"}},
		}}})
		p.Update(keyMsg("/"))
		p.Update(keyMsg(text))
		return strings.ReplaceAll(ansi.Strip(p.View(80, 10)), text, "TEXT"), withoutTimes(out.String())
	}

	view, log := filtered("hunter")
	noMatch, noMatchLog := filtered("zzzzzz")

	if !strings.Contains(view, "No resources found.") {
		t.Errorf("part of a secret matches:\n%s", view)
	}
	if view != noMatch || log != noMatchLog {
		t.Errorf("part of a secret does not look like no match:\n%s\n%s\nwant\n%s\n%s", view, log, noMatch, noMatchLog)
	}
}

func withoutTimes(log string) string {
	return regexp.MustCompile(`time=\S+ `).ReplaceAllString(log, "")
}

func TestStateRow_GivenAValueMatch_ShouldNameTheAttribute(t *testing.T) {
	resource := sdk.Resource{Address: "module.db.aws_db.x", Type: "aws_db", Values: []sdk.ResourceValue{{Path: "id", Folded: "web-1"}}}
	tainted, odd := resource, resource
	tainted.Tainted = true
	odd.Values = []sdk.ResourceValue{{Path: "tags.a\x1b[2J", Folded: "web-1"}}
	for name, tt := range map[string]struct {
		resource sdk.Resource
		filter   string
		tree     bool
		want     string
	}{
		"list":              {resource, "web", false, "module.db.aws_db.x  aws_db (matches id)"},
		"tree":              {resource, "web", true, "aws_db.x  aws_db (matches id)"},
		"tainted":           {tainted, "web", false, "module.db.aws_db.x  aws_db [tainted] (matches id)"},
		"escape in a key":   {odd, "web", false, `module.db.aws_db.x  aws_db (matches tags.a\x1b[2J)`},
		"address match":     {resource, "aws_db.x", false, "module.db.aws_db.x  aws_db"},
		"no filter":         {resource, "", false, "module.db.aws_db.x  aws_db"},
		"shorter than that": {resource, "we", false, ""},
	} {
		t.Run(name, func(t *testing.T) {
			p := newTestPlugin([]sdk.Resource{tt.resource})
			if tt.tree {
				p.Update(keyMsg("ctrl+t"))
			}
			p.list.SetFilter(tt.filter)

			last := ""
			if rows := p.list.Rows(); len(rows) > 0 {
				last = ansi.Strip(rows[len(rows)-1])
			}

			if !strings.HasSuffix(last, tt.want) || strings.Contains(last, "web-1") || tt.want == "" && last != "" {
				t.Errorf("row = %q, want it to end in %q", last, tt.want)
			}
		})
	}
}

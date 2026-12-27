package chdir

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func TestPlugin_Lifecycle(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)

	if p.ID() != "chdir" {
		t.Errorf("ID() = %q, want %q", p.ID(), "chdir")
	}
	if p.Name() != "Chdir" {
		t.Errorf("Name() = %q, want %q", p.Name(), "Chdir")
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
		t.Error("Ready() should be false before activation")
	}
}

func TestPlugin_WhenUpdated_ShouldReturnSelfAndNil(t *testing.T) {
	p := New(nil)
	result, cmd := p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if result != p {
		t.Error("Update() returned different plugin reference")
	}
	if cmd != nil {
		t.Error("Update() returned non-nil cmd, want nil")
	}
}

func TestPlugin_WhenNoMembers_ShouldBeReadyImmediately(t *testing.T) {
	p := New(nil).(*Plugin)
	p.Activate()
	if !p.Ready() {
		t.Error("Ready() = false, want true when no members")
	}
}

func TestPlugin_WhenMembers_ShouldNotBeReadyUntilSelection(t *testing.T) {
	p := New(nil).(*Plugin)
	p.SetMembers([]string{"modules/vpc", "modules/ecs"})
	p.Activate()
	if p.Ready() {
		t.Error("Ready() = true before selection, want false")
	}
}

func TestPlugin_WhenSingleMember_ShouldAutoSelect(t *testing.T) {
	p := New(nil).(*Plugin)
	p.SetMembers([]string{"modules/vpc"})
	cmd := p.Activate()

	if p.stack.Depth() != 0 {
		t.Errorf("stack depth = %d, want 0 (no picker for a single member)", p.stack.Depth())
	}
	if !p.Ready() {
		t.Error("Ready() = false, want true after auto-selecting the lone member")
	}
	if cmd == nil {
		t.Fatal("Activate() returned nil cmd, want ContextSwitchRequestMsg")
	}

	msg := cmd()
	req, ok := msg.(sdk.ContextSwitchRequestMsg)
	if !ok {
		t.Fatalf("cmd() returned %T, want sdk.ContextSwitchRequestMsg", msg)
	}
	if req.Chdir != "modules/vpc" {
		t.Errorf("req.Chdir = %q, want modules/vpc", req.Chdir)
	}
	if req.Workspace != "" {
		t.Errorf("req.Workspace = %q, want the one terraform has selected", req.Workspace)
	}
	if req.Closes != "chdir" {
		t.Errorf("req.Closes = %q, want chdir", req.Closes)
	}
}

func TestPlugin_WhenEnterPressed_ShouldEmitContextSwitchRequest(t *testing.T) {
	p := New(nil).(*Plugin)
	p.SetMembers([]string{"modules/vpc", "modules/ecs"})
	p.Activate()

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if !p.Ready() {
		t.Error("Ready() = false after enter, want true")
	}
	if cmd == nil {
		t.Fatal("expected ContextSwitchRequestMsg cmd")
	}

	msg := cmd()
	req, ok := msg.(sdk.ContextSwitchRequestMsg)
	if !ok {
		t.Fatalf("cmd() returned %T, want sdk.ContextSwitchRequestMsg", msg)
	}
	if req.Chdir != "modules/vpc" {
		t.Errorf("req.Chdir = %q, want modules/vpc", req.Chdir)
	}
	if req.Workspace != "" {
		t.Errorf("req.Workspace = %q, want the one terraform has selected", req.Workspace)
	}
	if req.Closes != "chdir" {
		t.Errorf("req.Closes = %q, want chdir", req.Closes)
	}
}

func TestPlugin_WhenNavigateDown_ShouldSelectSecondMember(t *testing.T) {
	p := New(nil).(*Plugin)
	p.SetMembers([]string{"modules/vpc", "modules/ecs"})
	p.Activate()

	p.stack.Update(tea.KeyMsg{Type: tea.KeyDown})
	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if cmd == nil {
		t.Fatal("expected ContextSwitchRequestMsg cmd")
	}
	msg := cmd()
	req, ok := msg.(sdk.ContextSwitchRequestMsg)
	if !ok {
		t.Fatalf("cmd() returned %T, want sdk.ContextSwitchRequestMsg", msg)
	}
	if req.Chdir != "modules/ecs" {
		t.Errorf("req.Chdir = %q, want modules/ecs", req.Chdir)
	}
}

func TestPlugin_WhenNavigateWithJK_ShouldMoveCursor(t *testing.T) {
	p := New(nil).(*Plugin)
	p.SetMembers([]string{"modules/vpc", "modules/ecs", "modules/rds"})
	p.Activate()

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if p.cursor.Pos() != 1 {
		t.Errorf("after j: cursor.Pos() = %d, want 1", p.cursor.Pos())
	}

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if p.cursor.Pos() != 2 {
		t.Errorf("after second j: cursor.Pos() = %d, want 2", p.cursor.Pos())
	}

	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
	if p.cursor.Pos() != 1 {
		t.Errorf("after k: cursor.Pos() = %d, want 1", p.cursor.Pos())
	}
}

func TestPlugin_WhenNavigateWithUpKey_ShouldMoveCursorUp(t *testing.T) {
	p := New(nil).(*Plugin)
	p.SetMembers([]string{"modules/vpc", "modules/ecs"})
	p.Activate()

	p.stack.Update(tea.KeyMsg{Type: tea.KeyDown})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyUp})
	if p.cursor.Pos() != 0 {
		t.Errorf("after up: cursor.Pos() = %d, want 0", p.cursor.Pos())
	}
}

func TestPlugin_GivenAKeyWithNoMeaning_ShouldKeepThePickerAndItsCursor(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.SetMembers([]string{"modules/vpc", "modules/ecs"})
	p.Activate()
	p.stack.Update(tea.KeyMsg{Type: tea.KeyDown})

	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})

	if cmd != nil || p.stack.IsEmpty() || p.cursor.Pos() != 1 {
		t.Errorf("cmd = %v, closed = %v, cursor = %d, want an open picker on 1", cmd != nil, p.stack.IsEmpty(), p.cursor.Pos())
	}
}

func TestPlugin_EscPopsFrame(t *testing.T) {
	p := New(nil).(*Plugin)
	p.SetMembers([]string{"modules/vpc", "modules/ecs"})
	p.Activate()

	if p.stack.Depth() != 1 {
		t.Fatalf("stack depth = %d, want 1", p.stack.Depth())
	}

	p.stack.Update(tea.KeyMsg{Type: tea.KeyEsc})

	if p.stack.Depth() != 0 {
		t.Errorf("stack depth = %d, want 0 after esc", p.stack.Depth())
	}
}

// TestPlugin_WhenActivatedAgain_ShouldLeaveWithOneEsc guards the one-key-leaves
// contract: a leftover root frame under the new list makes the first esc a
// no-op that only drops the duplicate.
func TestPlugin_WhenActivatedAgain_ShouldLeaveWithOneEsc(t *testing.T) {
	for _, activations := range []int{1, 2, 3} {
		t.Run(fmt.Sprintf("%d activations", activations), func(t *testing.T) {
			p := New(nil).(*Plugin)
			p.SetMembers([]string{"modules/vpc", "modules/ecs"})
			for i := 0; i < activations; i++ {
				p.Activate()
			}

			if got := p.stack.Depth(); got != 1 {
				t.Errorf("stack depth = %d, want 1", got)
			}
			p.stack.Update(tea.KeyMsg{Type: tea.KeyEsc})
			if !p.stack.IsEmpty() {
				t.Errorf("stack depth = %d after one esc, want 0", p.stack.Depth())
			}
		})
	}
}

func TestPlugin_WhenNonKeyMsg_ShouldReturnFrameUnchanged(t *testing.T) {
	p := New(nil).(*Plugin)
	p.SetMembers([]string{"modules/vpc", "modules/ecs"})
	p.Activate()

	type customMsg struct{}
	cmd := p.stack.Update(customMsg{})
	if cmd != nil {
		t.Error("Update(non-key msg) returned non-nil cmd, want nil")
	}
	if p.stack.Depth() != 1 {
		t.Errorf("stack depth = %d, want 1 (frame unchanged)", p.stack.Depth())
	}
}

func TestPlugin_View_WhenNoMembers_ShouldShowMessage(t *testing.T) {
	p := New(nil).(*Plugin)
	p.Activate()
	view := p.View(80, 24)
	if view != "" {
		t.Error("View() should be empty when no members (stack is empty)")
	}
}

func TestPlugin_View_WhenMembers_ShouldRenderList(t *testing.T) {
	p := New(nil).(*Plugin)
	p.SetMembers([]string{"modules/vpc", "modules/ecs"})
	p.Activate()
	view := p.View(80, 24)
	if view == "" {
		t.Error("View() should not be empty with members")
	}
}

func TestPlugin_View_WhenMembersEmpty_ShouldRenderEmptyMessage(t *testing.T) {
	p := New(nil).(*Plugin)
	p.SetMembers([]string{})
	p.stack = sdk.NewStack()
	p.stack.Push(newListFrame(p))
	view := p.View(80, 24)
	if view == "" {
		t.Error("View() should show empty message when members is empty but frame is present")
	}
}

func TestPlugin_View_GivenAPathThatBeginsWithTheMarker_ShouldMarkOnlyTheSelectedMember(t *testing.T) {
	tests := []struct {
		name string
		down int
		want []string
	}{
		{name: "cursor on the plain path", down: 0, want: []string{"▸ modules/a", "  ▸ modules/b"}},
		{name: "cursor on the path with the marker", down: 1, want: []string{"  modules/a", "▸ ▸ modules/b"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := New(nil).(*Plugin)
			p.SetMembers([]string{"modules/a", "▸ modules/b"})
			p.Activate()
			for range tc.down {
				p.stack.Update(tea.KeyMsg{Type: tea.KeyDown})
			}

			view := p.View(80, 24)

			if got := strings.Split(ansi.Strip(view), "\n"); !slices.Equal(got, tc.want) {
				t.Errorf("View() lines = %q, want %q", got, tc.want)
			}
			if strings.Contains(view, "\x00") {
				t.Errorf("View() = %q, want no NUL", view)
			}
		})
	}
}

func TestPlugin_View_GivenLongPathsThatOverflow_ShouldMarkOnlyTheSelectedFirstLine(t *testing.T) {
	p := New(nil).(*Plugin)
	p.SetMembers([]string{
		"▸ modules/" + strings.Repeat("a", 30),
		"▸ modules/" + strings.Repeat("b", 30),
		"▸ modules/" + strings.Repeat("c", 30),
	})
	p.Activate()
	p.stack.Update(tea.KeyMsg{Type: tea.KeyDown})

	view := p.View(20, 8)

	var marked []string
	for _, line := range strings.Split(ansi.Strip(view), "\n") {
		if strings.HasPrefix(line, selectedMark) {
			marked = append(marked, line)
		} else if !strings.HasPrefix(line, "  ") {
			t.Errorf("line %q should be indented", line)
		}
	}
	if len(marked) != 1 || !strings.HasPrefix(marked[0], selectedMark+"▸ modules/b") {
		t.Errorf("marked lines = %q, want only the first line of the selected member, in:\n%s", marked, view)
	}
	if !strings.Contains(view, "▼") {
		t.Errorf("View() should overflow and show the gutter, got:\n%s", view)
	}
	if strings.Contains(view, "\x00") {
		t.Errorf("View() = %q, want no NUL", view)
	}
}

func TestPlugin_Hints_ShouldIncludeEnterAndBack(t *testing.T) {
	p := New(nil).(*Plugin)
	p.SetMembers([]string{"modules/vpc", "modules/ecs"})
	p.Activate()

	hints := p.stack.Hints()
	if len(hints) != 2 {
		t.Fatalf("Hints() length = %d, want 2", len(hints))
	}
	if hints[0].Key != "enter" {
		t.Errorf("Hints()[0].Key = %q, want enter", hints[0].Key)
	}
	if hints[1].Key != "esc" {
		t.Errorf("Hints()[1].Key = %q, want esc", hints[1].Key)
	}
}

func TestPlugin_Stackable(t *testing.T) {
	p := New(nil).(*Plugin)
	if p.Stack() == nil {
		t.Error("Stack() should not be nil")
	}
}

func TestListFrame_WhenCreated_ShouldHaveCorrectID(t *testing.T) {
	p := New(nil).(*Plugin)
	f := newListFrame(p)
	if f.ID() != "list" {
		t.Errorf("ID() = %q, want list", f.ID())
	}
}

func TestSelectMember_WhenCursorBeyondMembers_ShouldReturnNil(t *testing.T) {
	p := New(nil).(*Plugin)
	p.SetMembers([]string{"modules/vpc"})
	p.cursor.SetCount(1)
	// Manually force cursor beyond bounds by setting count to a higher value then back
	p.cursor.SetCount(5)
	// Move cursor to position 4
	p.cursor.MoveDown()
	p.cursor.MoveDown()
	p.cursor.MoveDown()
	p.cursor.MoveDown()
	// Now set members to fewer than cursor position
	p.members = []string{"modules/vpc"}

	cmd := p.selectMember()
	if cmd != nil {
		t.Error("selectMember() with cursor beyond members should return nil")
	}
}

func TestSelectMember_WhenNoMembers_ShouldReturnNil(t *testing.T) {
	p := New(nil).(*Plugin)
	p.members = nil
	cmd := p.selectMember()
	if cmd != nil {
		t.Error("selectMember() with no members should return nil")
	}
}

func TestPlugin_WhenHandleContextChanged_ShouldMarkSelectedWhenWorkingDirSet(t *testing.T) {
	p := New(nil).(*Plugin)
	p.selected = false

	next := &sdk.Context{WorkingDir: "/projects/vpc", Workspace: "default"}
	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{Next: next})
	if cmd != nil {
		t.Error("HandleContextChanged() should return nil")
	}
	if !p.selected {
		t.Error("selected should be true after HandleContextChanged with non-empty WorkingDir")
	}
}

func TestPlugin_WhenHandleContextChanged_ShouldNotMarkSelectedWhenNextNil(t *testing.T) {
	p := New(nil).(*Plugin)
	p.selected = false

	cmd := p.HandleContextChanged(sdk.ContextChangedEvent{Next: nil})
	if cmd != nil {
		t.Error("HandleContextChanged() should return nil")
	}
	if p.selected {
		t.Error("selected should remain false when Next is nil")
	}
}

func TestPlugin_LoneMember_ShouldNameOnlyAMemberWithoutAnAlternative(t *testing.T) {
	for _, tc := range []struct {
		members []string
		want    string
	}{{nil, ""}, {[]string{"a"}, "a"}, {[]string{"a", "b"}, ""}} {
		p := New(&sdktest.MockService{}).(*Plugin)
		p.SetMembers(tc.members)

		if got, ok := p.LoneMember(); got != tc.want || ok != (tc.want != "") {
			t.Errorf("LoneMember() of %q = %q, %v, want %q", tc.members, got, ok, tc.want)
		}
	}
}

package frames

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestInspectFrame_EscPops(t *testing.T) {
	f := NewInspectFrame(InspectOpts{
		Title:   "Detail",
		Address: "aws_instance.foo",
		Content: "some content",
	})

	result, _ := f.Update(keyMsg("esc"))
	if result != nil {
		t.Fatal("esc should pop inspect frame")
	}
}

func TestInspectFrame_ScrollKeys(t *testing.T) {
	content := "line1\nline2\nline3\nline4\nline5\nline6\nline7\nline8\nline9\nline10"
	f := NewInspectFrame(InspectOpts{
		Content: content,
	})

	f.View(80, 3) // initialize scroll clamping

	f.Update(keyMsg("down"))
	if f.ScrollY() != 1 {
		t.Fatalf("expected scroll 1, got %d", f.ScrollY())
	}

	f.Update(keyMsg("up"))
	if f.ScrollY() != 0 {
		t.Fatalf("expected scroll 0, got %d", f.ScrollY())
	}
}

func TestInspectFrame_ActionKeys(t *testing.T) {
	pinCalled := false
	deleteCalled := false

	f := NewInspectFrame(InspectOpts{
		Content: "details",
		Actions: []InspectAction{
			{Key: " ", Label: "pin", Handler: func() tea.Cmd { pinCalled = true; return nil }},
			{Key: "d", Label: "delete", Handler: func() tea.Cmd { deleteCalled = true; return nil }},
		},
	})

	result, _ := f.Update(keyMsg(" "))
	if result == nil {
		t.Fatal("action should not pop frame")
	}
	if !pinCalled {
		t.Fatal("space should trigger pin action")
	}

	result, _ = f.Update(keyMsg("d"))
	if result == nil {
		t.Fatal("action should not pop frame")
	}
	if !deleteCalled {
		t.Fatal("d should trigger delete action")
	}
}

func TestInspectFrame_UnknownKeysIgnored(t *testing.T) {
	f := NewInspectFrame(InspectOpts{Content: "details"})

	result, _ := f.Update(keyMsg("x"))
	if result == nil {
		t.Fatal("unknown key should not pop frame")
	}
}

func TestInspectFrame_HintsIncludeActions(t *testing.T) {
	f := NewInspectFrame(InspectOpts{
		Content: "details",
		Actions: []InspectAction{
			{Key: " ", Label: "pin"},
			{Key: "d", Label: "delete"},
		},
	})

	hints := f.Hints()
	// Base hints (Esc, ↑↓) + 2 actions = 4
	if len(hints) != 4 {
		t.Fatalf("expected 4 hints, got %d: %v", len(hints), hints)
	}
}

func TestInspectFrame_HintsPinnedIndicator(t *testing.T) {
	f := NewInspectFrame(InspectOpts{
		Content:  "details",
		IsPinned: func() bool { return true },
	})

	hints := f.Hints()
	found := false
	for _, h := range hints {
		if h.Description == "[pinned]" {
			found = true
		}
	}
	if !found {
		t.Fatal("should show [pinned] indicator when pinned")
	}
}

func TestInspectFrame_HintsNotPinned(t *testing.T) {
	f := NewInspectFrame(InspectOpts{
		Content:  "details",
		IsPinned: func() bool { return false },
	})

	hints := f.Hints()
	for _, h := range hints {
		if h.Description == "[pinned]" {
			t.Fatal("should not show [pinned] when not pinned")
		}
	}
}

func TestInspectFrame_ID(t *testing.T) {
	f := NewInspectFrame(InspectOpts{})
	if f.ID() != "inspect" {
		t.Fatalf("expected ID 'inspect', got %q", f.ID())
	}
}

func TestInspectFrame_ActionWithNilHandler(t *testing.T) {
	f := NewInspectFrame(InspectOpts{
		Content: "details",
		Actions: []InspectAction{
			{Key: "d", Label: "delete", Handler: nil},
		},
	})

	result, cmd := f.Update(keyMsg("d"))
	if result == nil {
		t.Fatal("action with nil handler should not pop frame")
	}
	if cmd != nil {
		t.Fatal("action with nil handler should not produce cmd")
	}
}

func TestInspectFrame_NonKeyMsgIgnored(t *testing.T) {
	f := NewInspectFrame(InspectOpts{Content: "details"})

	result, cmd := f.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if result != f {
		t.Fatal("non-key msg should return same frame")
	}
	if cmd != nil {
		t.Fatal("non-key msg should not produce cmd")
	}
}

func TestInspectFrame_HintsWithNilIsPinned(t *testing.T) {
	f := NewInspectFrame(InspectOpts{
		Content:  "details",
		IsPinned: nil,
	})

	hints := f.Hints()
	for _, h := range hints {
		if h.Description == "[pinned]" {
			t.Fatal("should not show [pinned] when IsPinned is nil")
		}
	}
}

func TestInspectFrame_View(t *testing.T) {
	f := NewInspectFrame(InspectOpts{
		Content: "line1\nline2",
	})

	view := f.View(80, 24)
	if view == "" {
		t.Fatal("view should not be empty")
	}
}

func TestInspectFrame_WhenGoToTopPressed_ShouldResetScrollToZero(t *testing.T) {
	content := "line1\nline2\nline3\nline4\nline5\nline6\nline7\nline8\nline9\nline10"
	f := NewInspectFrame(InspectOpts{Content: content})

	f.View(80, 3)
	f.Update(keyMsg("down"))
	f.Update(keyMsg("down"))
	if f.ScrollY() != 2 {
		t.Fatalf("expected scroll 2, got %d", f.ScrollY())
	}

	f.Update(keyMsg("g"))
	if f.ScrollY() != 0 {
		t.Fatalf("expected scroll 0 after 'g', got %d", f.ScrollY())
	}
}

func TestInspectFrame_WhenGoToBottomPressed_ShouldScrollToEnd(t *testing.T) {
	content := "line1\nline2\nline3\nline4\nline5\nline6\nline7\nline8\nline9\nline10"
	f := NewInspectFrame(InspectOpts{Content: content})

	result, cmd := f.Update(keyMsg("G"))
	if result == nil {
		t.Fatal("G should not pop frame")
	}
	if cmd != nil {
		t.Fatal("G should not produce cmd")
	}
	if f.ScrollY() != 9 {
		t.Fatalf("expected scroll 9 after 'G', got %d", f.ScrollY())
	}
}

func TestInspectFrame_WhenPanelKeyPressed_ShouldBeConsumedByPanel(t *testing.T) {
	f := NewInspectFrame(InspectOpts{Content: "line1\nline2\nline3"})

	result, cmd := f.Update(tea.KeyMsg{Type: tea.KeyLeft})
	if result == nil {
		t.Fatal("left key should not pop frame")
	}
	if cmd != nil {
		t.Fatal("left key should not produce cmd")
	}

	result, cmd = f.Update(tea.KeyMsg{Type: tea.KeyRight})
	if result == nil {
		t.Fatal("right key should not pop frame")
	}
	if cmd != nil {
		t.Fatal("right key should not produce cmd")
	}

	result, cmd = f.Update(tea.KeyMsg{Type: tea.KeyCtrlW})
	if result == nil {
		t.Fatal("ctrl+w key should not pop frame")
	}
	if cmd != nil {
		t.Fatal("ctrl+w key should not produce cmd")
	}
}

func TestInspectFrame_WhenHeightIsZero_ShouldUseDefaultHeight(t *testing.T) {
	content := "line1\nline2\nline3"
	f := NewInspectFrame(InspectOpts{Content: content})

	view := f.View(80, 0)
	if view == "" {
		t.Fatal("view with zero height should use default and not be empty")
	}
}

func TestInspectFrame_WhenHeightIsNegative_ShouldUseDefaultHeight(t *testing.T) {
	content := "line1\nline2\nline3"
	f := NewInspectFrame(InspectOpts{Content: content})

	view := f.View(80, -5)
	if view == "" {
		t.Fatal("view with negative height should use default and not be empty")
	}
}

func TestInspectFrame_WhenScrollExceedsMax_ShouldClampToMaxScroll(t *testing.T) {
	content := "line1\nline2\nline3"
	f := NewInspectFrame(InspectOpts{Content: content})

	f.Update(keyMsg("G"))
	if f.ScrollY() != 2 {
		t.Fatalf("expected scroll 2 after G, got %d", f.ScrollY())
	}

	view := f.View(80, 5)
	if view == "" {
		t.Fatal("view should not be empty after clamping")
	}
	if f.ScrollY() != 0 {
		t.Fatalf("expected scroll clamped to 0 (3 lines, height 5), got %d", f.ScrollY())
	}
}

func TestInspectFrame_WhenEndIdxExceedsLines_ShouldClampToLineCount(t *testing.T) {
	content := "line1\nline2\nline3"
	f := NewInspectFrame(InspectOpts{Content: content})

	view := f.View(80, 10)
	if view == "" {
		t.Fatal("view should not be empty when height exceeds line count")
	}
}

func TestInspectFrame_WhenActionHandlerReturnsCmd_ShouldReturnCmd(t *testing.T) {
	expectedMsg := "test-action-result"
	f := NewInspectFrame(InspectOpts{
		Content: "details",
		Actions: []InspectAction{
			{Key: "t", Label: "taint", Handler: func() tea.Cmd {
				return func() tea.Msg { return expectedMsg }
			}},
		},
	})

	result, cmd := f.Update(keyMsg("t"))
	if result == nil {
		t.Fatal("action should not pop frame")
	}
	if cmd == nil {
		t.Fatal("action handler returning cmd should propagate")
	}
}

// Verify InspectFrame satisfies the Frame interface at compile time.
var _ sdk.Frame = (*InspectFrame)(nil)

func TestInspectFrame_GivenWrapOnAndLinesPastHeight_ShouldReachTheLastLine(t *testing.T) {
	f := NewInspectFrame(InspectOpts{Content: "12345678\nsecond-long"})
	f.Update(tea.KeyMsg{Type: tea.KeyCtrlW})

	if got, want := f.View(8, 2), "123456 ▲\n78     ▼"; got != want {
		t.Errorf("first screen = %q, want %q", got, want)
	}
	f.Update(keyMsg("end"))
	if got, want := f.View(8, 2), "second ▲\n-long  ▼"; got != want {
		t.Errorf("last screen = %q, want %q", got, want)
	}
}

func TestInspectFrame_WhenWrapIsToggled_ShouldKeepTheTopRow(t *testing.T) {
	rows := make([]string, 12)
	for i := range rows {
		rows[i] = fmt.Sprintf("row%02d%s", i, strings.Repeat(".", 11))
	}
	f := NewInspectFrame(InspectOpts{Content: strings.Join(rows, "\n")})
	f.View(12, 4)
	for range 5 {
		f.Update(keyMsg("down"))
	}
	for _, wrap := range []string{"on", "off"} {
		f.Update(tea.KeyMsg{Type: tea.KeyCtrlW})
		if view := f.View(12, 4); !strings.HasPrefix(view, "row05") {
			t.Errorf("wrap %s starts at another row:\n%s", wrap, view)
		}
	}
}

func TestInspectFrame_GivenAnActionOnAMovementKey_ShouldRunItExceptOnTheKeysThatAlwaysScroll(t *testing.T) {
	tests := []struct {
		key     string
		wantRan int
		wantY   int
	}{
		{"up", 0, 0},
		{"down", 0, 2},
		{"g", 0, 0},
		{"G", 0, 26},
		{"j", 1, 1},
		{"k", 1, 1},
		{"home", 1, 1},
		{"end", 1, 1},
		{"pgup", 1, 1},
		{"pgdown", 1, 1},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			ran := 0
			f := NewInspectFrame(InspectOpts{
				Content: strings.Repeat("line\n", 30),
				Actions: []InspectAction{{Key: tt.key, Label: "act", Handler: func() tea.Cmd { ran++; return nil }}},
			})
			f.View(80, 5)
			f.Update(keyMsg("down"))
			f.Update(keyMsg(tt.key))
			f.View(80, 5)
			if ran != tt.wantRan || f.ScrollY() != tt.wantY {
				t.Errorf("ran = %d, ScrollY() = %d, want %d and %d", ran, f.ScrollY(), tt.wantRan, tt.wantY)
			}
		})
	}
}

func TestInspectFrame_WhenMovementKeyPressed_ShouldScrollByTheRowsLastDrawn(t *testing.T) {
	content := strings.Repeat("line\n", 29) + "line"
	tests := []struct {
		name    string
		heights []int // the frames drawn before the last key
		keys    []string
		want    int
	}{
		{"j", []int{5}, []string{"j"}, 1},
		{"k", []int{5}, []string{"j", "j", "k"}, 1},
		{"pgdown", []int{5}, []string{"pgdown"}, 5},
		{"pgdown twice", []int{5}, []string{"pgdown", "pgdown"}, 10},
		{"pgdown stops at the last page", []int{20}, []string{"pgdown"}, 10},
		{"pgup", []int{5}, []string{"end", "pgup"}, 20},
		{"pgup stops at the first line", []int{5}, []string{"j", "pgup"}, 0},
		{"home", []int{5}, []string{"end", "home"}, 0},
		{"end", []int{5}, []string{"end"}, 25},
		{"pgdown after a shorter frame", []int{20, 5}, []string{"pgdown"}, 5},
		{"pgdown after a taller frame", []int{5, 12}, []string{"pgdown"}, 12},
		{"end after a shorter frame", []int{20, 5}, []string{"end"}, 25},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := NewInspectFrame(InspectOpts{Content: content})
			for _, height := range tt.heights {
				f.View(80, height)
			}
			last := tt.heights[len(tt.heights)-1]
			for _, key := range tt.keys {
				f.Update(keyMsg(key))
				f.View(80, last)
			}
			if f.ScrollY() != tt.want {
				t.Errorf("ScrollY() = %d, want %d", f.ScrollY(), tt.want)
			}
		})
	}
}

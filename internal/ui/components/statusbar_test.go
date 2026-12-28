package components

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestNewStatusBar(t *testing.T) {
	sb := NewStatusBar()
	// StatusBar is a zero-value struct, just verify it doesn't panic
	_ = sb
}

func TestStatusBar_Render_ReturnsNonEmpty(t *testing.T) {
	sb := NewStatusBar()

	output := sb.Render(80)
	if output == "" {
		t.Fatal("Render(80) returned empty string")
	}
}

func TestStatusBar_Render_ContainsKeyBindings(t *testing.T) {
	sb := NewStatusBar()

	output := sb.Render(120)

	expectedBindings := []string{"q", "esc", "^w", "/"}
	for _, key := range expectedBindings {
		if !strings.Contains(output, key) {
			t.Errorf("Render() should contain key binding %q", key)
		}
	}
}

func TestStatusBar_Render_ContainsLabels(t *testing.T) {
	sb := NewStatusBar()

	output := sb.Render(120)

	expectedLabels := []string{"quit", "back", "wrap", "search"}
	for _, label := range expectedLabels {
		if !strings.Contains(output, label) {
			t.Errorf("Render() should contain label %q", label)
		}
	}
	// There is no help view; the fallback bar must not advertise one.
	if strings.Contains(output, "help") {
		t.Error("Render() should not contain a dead 'help' hint")
	}
}

func TestStatusBar_Render_NeverWrapsToTwoLines(t *testing.T) {
	// A hint set wider than the terminal must be clamped to a single line;
	// the footer is budgeted at exactly one row (app.go), so wrapping overflows it.
	sb := NewStatusBar().WithBinaryName("terraform")

	for _, w := range []int{10, 20, 30, 40} {
		output := sb.Render(w)
		if strings.Count(output, "\n") != 0 {
			t.Errorf("Render(%d) wrapped to %d lines; hint bar must be one line", w, strings.Count(output, "\n")+1)
		}
	}
}

func TestStatusBar_RenderHints_NeverWrapsToTwoLines(t *testing.T) {
	sb := NewStatusBar().WithBinaryName("terraform")
	hints := []sdk.KeyHint{
		{Key: "enter", Description: "inspect"},
		{Key: "/", Description: "filter"},
		{Key: "space", Description: "pin"},
		{Key: "^t", Description: "tree"},
		{Key: "^r", Description: "refresh"},
		{Key: "^p", Description: "pinned"},
		{Key: "^u", Description: "unpin all"},
		{Key: ":", Description: "command"},
		{Key: "q", Description: "quit"},
	}
	for _, w := range []int{10, 20, 40, 60} {
		output := sb.RenderHints(hints, w)
		if strings.Count(output, "\n") != 0 {
			t.Errorf("RenderHints(%d) wrapped to %d lines; hint bar must be one line", w, strings.Count(output, "\n")+1)
		}
	}
}

func TestStatusBar_Render_VariousWidths(t *testing.T) {
	sb := NewStatusBar()

	widths := []int{20, 40, 80, 120, 200}
	for _, w := range widths {
		output := sb.Render(w)
		if output == "" {
			t.Errorf("Render(%d) returned empty string", w)
		}
	}
}

func TestStatusBar_WithBinaryName_Render(t *testing.T) {
	sb := NewStatusBar().WithBinaryName("terraform")
	output := sb.Render(120)
	if !strings.Contains(output, "terraform") {
		t.Error("Render() should contain the binary name")
	}
}

func TestStatusBar_WithBinaryName_RenderHints(t *testing.T) {
	sb := NewStatusBar().WithBinaryName("tofu")
	hints := []sdk.KeyHint{
		{Key: "q", Description: "quit"},
		{Key: "?", Description: "help"},
	}
	output := sb.RenderHints(hints, 120)
	if !strings.Contains(output, "tofu") {
		t.Error("RenderHints() with binary name should contain 'tofu'")
	}
}

func TestStatusBar_WithBinaryName_Empty(t *testing.T) {
	sb := NewStatusBar().WithBinaryName("")
	output := sb.Render(80)
	// Should still render normally without binary name
	if output == "" {
		t.Error("Render() should not be empty even with no binary name")
	}
}

func TestStatusBar_WithBinaryName_NarrowWidth(t *testing.T) {
	sb := NewStatusBar().WithBinaryName("terraform")
	// With a very narrow width, binary name should be omitted (not enough gap)
	output := sb.Render(20)
	if output == "" {
		t.Error("Render() should not be empty even with narrow width")
	}
}

func TestStatusBar_WithShortcuts_Render(t *testing.T) {
	sb := NewStatusBar().WithShortcuts("custom shortcuts")
	output := sb.Render(80)
	if !strings.Contains(output, "custom shortcuts") {
		t.Error("Render() should display custom shortcuts")
	}
	if strings.Contains(output, "quit") {
		t.Error("Render() should not show default bindings when custom shortcuts are set")
	}
}

func TestStatusBar_RenderHints_WithSeparatorHint(t *testing.T) {
	sb := NewStatusBar()
	hints := []sdk.KeyHint{
		{Key: "q", Description: "quit"},
		{Key: "", Description: "│"},
		{Key: "r", Description: "refresh"},
	}
	output := sb.RenderHints(hints, 80)
	if !strings.Contains(output, "quit") {
		t.Error("RenderHints() should contain 'quit'")
	}
	if !strings.Contains(output, "refresh") {
		t.Error("RenderHints() should contain 'refresh'")
	}
	if !strings.Contains(output, "│") {
		t.Error("RenderHints() should contain separator")
	}
}

func TestStatusBar_RenderHints_GivenTooManyHints_ShouldDropWholeHintsButNoWayOut(t *testing.T) {
	hints := []sdk.KeyHint{
		{Key: "Enter", Description: "inspect"},
		{Key: "^r", Description: "refresh"},
		{Key: "Esc", Description: "back"},
		{Key: "q", Description: "home"},
		{Key: "l", Description: "log"},
	}
	for width, want := range map[int]string{
		80: "Enter inspect  ^r refresh  Esc back  q home  l log",
		50: "Enter inspect  ^r refresh  Esc back  q home  l log",
		49: "Enter inspect  ^r refresh  Esc back  q home",
		42: "Enter inspect  Esc back  q home",
		30: "Esc back  q home",
		10: "Esc back",
		8:  "Esc back",
		5:  "",
	} {
		if got := strings.TrimSpace(ansi.Strip(NewStatusBar().RenderHints(hints, width))); got != want {
			t.Errorf("width %d: hints = %q, want %q", width, got, want)
		}
	}
	if hints[1].Key != "^r" {
		t.Errorf("RenderHints changed its argument to %v", hints)
	}
}

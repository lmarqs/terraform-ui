package components

import (
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

type StatusBar struct {
	shortcuts  string
	binaryName string
}

func NewStatusBar() StatusBar { return StatusBar{} }

// WithShortcuts returns a StatusBar that displays the given shortcut hints.
func (s StatusBar) WithShortcuts(shortcuts string) StatusBar {
	s.shortcuts = shortcuts
	return s
}

// WithBinaryName returns a StatusBar that displays the binary name right-aligned.
func (s StatusBar) WithBinaryName(name string) StatusBar {
	s.binaryName = name
	return s
}

var statusStyle = lipgloss.NewStyle().
	Foreground(sdk.ColorText).
	MaxHeight(1)

func (s StatusBar) Render(width int) string {
	var bindings string
	if s.shortcuts != "" {
		bindings = s.shortcuts
	} else {
		bindings = sdk.StyleKey.Render("q") + " quit  " +
			sdk.StyleKey.Render("esc") + " back  " +
			sdk.StyleKey.Render("^w") + " wrap  " +
			sdk.StyleKey.Render("/") + " search"
	}

	return s.renderLine(bindings, width)
}

// RenderHints formats a slice of KeyHint into a styled status bar string. Hints that do not
// fit go whole, from the right, but Esc and q go last: they are the way out.
func (s StatusBar) RenderHints(hints []sdk.KeyHint, width int) string {
	bindings := joinHints(hints)
	for len(hints) > 0 && lipgloss.Width(bindings) > width {
		drop := len(hints) - 1
		for i, h := range hints {
			if h.Key != "Esc" && h.Key != "q" {
				drop = i
			}
		}
		hints = slices.Concat(hints[:drop], hints[drop+1:])
		bindings = joinHints(hints)
	}
	return s.renderLine(bindings, width)
}

func joinHints(hints []sdk.KeyHint) string {
	var parts []string
	for _, h := range hints {
		if h.Key == "" {
			parts = append(parts, sdk.StyleFaint.Render(h.Description))
		} else {
			parts = append(parts, sdk.StyleKey.Render(h.Key)+" "+h.Description)
		}
	}
	return strings.Join(parts, "  ")
}

// renderLine composes the final status bar: appends the binary name, clamps the
// result to a single row no wider than width (the footer is budgeted at one
// line), and applies the base style. Truncation is ANSI-aware so styled hints
// are never cut mid-escape-sequence.
func (s StatusBar) renderLine(bindings string, width int) string {
	content := ansi.Truncate(s.appendBinaryName(bindings, width), width, "")
	return statusStyle.Width(width).Render(content)
}

// appendBinaryName appends the binary name right-aligned if set.
func (s StatusBar) appendBinaryName(bindings string, width int) string {
	if s.binaryName == "" {
		return bindings
	}
	binaryLabel := sdk.StyleFaint.Render(s.binaryName)
	bindingsWidth := lipgloss.Width(bindings)
	binaryWidth := lipgloss.Width(binaryLabel)
	gap := width - bindingsWidth - binaryWidth
	if gap < 2 {
		return bindings
	}
	return bindings + strings.Repeat(" ", gap) + binaryLabel
}

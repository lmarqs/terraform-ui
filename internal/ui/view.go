package ui

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	sdkui "github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// labelQAsHome relabels the plugins' shared "q quit" hint for the full TUI,
// where q goes home; only a standalone run and the home screen quit on q.
func labelQAsHome(hints []sdk.KeyHint) []sdk.KeyHint {
	out := make([]sdk.KeyHint, len(hints))
	for i, h := range hints {
		if h == sdk.HintQuit {
			h.Description = "home"
		}
		out[i] = h
	}
	return out
}

// activeHints returns the frame stack's hints, falling back to the plugin's own
// when the stack has none (an empty stack, as on apply's confirmation screen).
func activeHints(p sdk.Plugin) []sdk.KeyHint {
	if stackable, ok := p.(sdk.Stackable); ok {
		if hints := stackable.Stack().Hints(); hints != nil {
			return hints
		}
	}
	if hintable, ok := p.(sdk.Hintable); ok {
		return hintable.Hints()
	}
	return nil
}

// pluginHints returns the active plugin's hints as the status bar shows them, or
// nil when it has none.
func (a App) pluginHints() []sdk.KeyHint {
	hints := activeHints(a.activePlugin)
	switch {
	case hints == nil:
		return nil
	case a.standalone == nil:
		return labelQAsHome(hints)
	case a.busyPlugin() != nil:
		// Standalone, q quits, which the busy guard refuses.
		return slices.DeleteFunc(slices.Clone(hints), func(h sdk.KeyHint) bool { return h == sdk.HintQuit })
	}
	return hints
}

// homeHints are the status bar's hints on the home screen.
var homeHints = []sdk.KeyHint{
	{Key: "Enter", Description: "select"},
	{Key: ":", Description: "command"},
	{Key: "q", Description: "quit"},
}

// renderStatusBar renders the bottom rows: the input prompt under any command
// error, a command error, the active plugin's hints, or idleHints when no plugin
// is active (nothing when idleHints is nil). A prompt takes as many rows as it
// needs, up to sdk.Screen.PromptRows; anything else takes one row, except a wrapped error.
func (a App) renderStatusBar(idleHints []sdk.KeyHint) string {
	switch {
	case a.input.isOpen():
		return a.renderPrompt()
	case a.commandError != "":
		return a.renderCommandError()
	case a.activePlugin != nil:
		if hints := a.pluginHints(); hints != nil {
			return a.statusBar.RenderHints(hints, a.width)
		}
		return a.statusBar.Render(a.width)
	case idleHints != nil:
		return a.statusBar.RenderHints(idleHints, a.width)
	}
	return ""
}

func (a App) renderCommandError() string {
	return lipgloss.NewStyle().
		Background(sdk.ColorBg).
		Foreground(sdk.ColorDanger).
		Padding(0, 1).
		Width(a.width).
		Render(a.commandError)
}

// renderPrompt keeps the prompt drawn under a command error, since it still
// takes the keys.
func (a App) renderPrompt() string {
	style := lipgloss.NewStyle().
		Background(sdk.ColorBg).
		Foreground(sdk.ColorText).
		Bold(true).
		Padding(0, 1).
		Width(a.width)
	promptRows := strings.Split(style.Render(a.input.view()), "\n")
	var rows []string
	if a.commandError != "" {
		rows = strings.Split(a.renderCommandError(), "\n")
	}
	fitted := sdkui.FitRows(promptRows, a.holder.screen.PromptRows()-len(rows))
	if len(fitted) < len(promptRows) {
		// FitRows adds its "…" row unstyled.
		elision := len(fitted) - 2
		fitted[elision] = style.Render(fitted[elision])
	}
	return strings.Join(append(rows, fitted...), "\n")
}

// clipsContent reports whether the content has to be held to its height: under
// a prompt, and under a status bar that takes more than its usual row.
func (a App) clipsContent(statusBar string) bool {
	return a.input.isOpen() || lipgloss.Height(statusBar) > 1
}

// renderOverlay renders the active overlay centered over the screen, above
// statusBar or the overlay's own hints.
func (a App) renderOverlay(statusBar string) string {
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(sdk.ColorPrimary).
		Padding(1, 2).
		Width(a.width / 2).
		MaxHeight(a.height - 4).
		Render(a.activeOverlay.View(a.width, a.height))
	overlayView := lipgloss.Place(a.width, a.height-1, lipgloss.Center, lipgloss.Center, box)
	if hints := a.activeOverlay.Hints(); hints != nil {
		statusBar = a.statusBar.RenderHints(hints, a.width)
	}
	return overlayView + "\n" + statusBar
}

func (a App) View() string {
	// Only before the first WindowSizeMsg arrives: an unusable size reported by
	// the terminal is substituted, never left at zero.
	if a.width == 0 || a.height == 0 {
		return "Loading..."
	}

	// Standalone mode: minimal chrome (single header line + hint bar)
	if a.standalone != nil {
		return a.viewStandalone()
	}

	headerHeight := 3
	borderChrome := 2
	commandBarHeight := 0
	if a.commandMode {
		commandBarHeight = 3
	}
	rowsBelowHeader := a.height - headerHeight - commandBarHeight - borderChrome
	statusBar := a.renderStatusBar(homeHints)
	contentHeight := rowsBelowHeader - lipgloss.Height(statusBar)
	promptTakesFrame := a.input.isOpen() && contentHeight < 1
	if a.clipsContent(statusBar) {
		// lipgloss treats MaxHeight(0) as no limit.
		contentHeight = max(contentHeight, 1)
	}

	title := "Home"
	filtered, total, pinned := 0, 0, 0
	cursor, navigable := 0, 0
	if a.activePlugin != nil {
		title = a.activePlugin.Name()
		if c, ok := a.activePlugin.(sdk.Countable); ok {
			filtered, total = c.Count()
		}
		if p, ok := a.activePlugin.(sdk.Pinnable); ok {
			pinned = p.PinnedCount()
		}
		if pos, ok := a.activePlugin.(sdk.Positionable); ok {
			cursor, navigable = pos.CursorPosition()
		}
	}

	var content string
	innerWidth := a.width - 2
	if a.activePlugin != nil {
		content = a.activePlugin.View(innerWidth, contentHeight)
	} else {
		content = a.homeView.Render(innerWidth, contentHeight)
	}

	header := a.header.Render(a.width)
	bordered := a.contentBorder.Render(content, title, filtered, total, pinned, cursor, navigable, a.width, contentHeight+borderChrome)

	if a.activeOverlay != nil {
		return a.renderOverlay(statusBar)
	}

	var parts []string
	parts = append(parts, header)
	if a.commandMode {
		parts = append(parts, a.commandBar.Render(a.commandInput, a.commandMatches(), a.width))
	}
	if !promptTakesFrame {
		parts = append(parts, bordered)
	} else if gap := rowsBelowHeader + borderChrome - lipgloss.Height(statusBar); gap > 0 {
		parts = append(parts, strings.Repeat("\n", gap-1))
	}
	parts = append(parts, statusBar)
	return strings.Join(parts, "\n")
}

func (a App) viewStandalone() string {
	headerHeight := 1
	padding := 2 // blank row after header + blank row before footer
	rowsForContentAndFooter := a.height - headerHeight - padding
	statusBar := a.renderStatusBar(nil)
	contentHeight := rowsForContentAndFooter - lipgloss.Height(statusBar)
	if a.clipsContent(statusBar) {
		contentHeight = max(contentHeight, 1)
	}

	// Minimal header: context info on left, tfui on right
	headerStyle := lipgloss.NewStyle().
		Width(a.width)
	sep := sdk.StyleFaint.Render(" › ")
	projectStyle := lipgloss.NewStyle().Foreground(sdk.ColorPrimary).Bold(true)
	valueStyle := lipgloss.NewStyle().Foreground(sdk.ColorText)

	var leftParts []string
	leftParts = append(leftParts, projectStyle.Render(filepath.Base(a.cfg.WorkingDir())))
	if !a.activeChdir.IsZero() {
		leftParts = append(leftParts, valueStyle.Render(a.activeChdir.String()))
	}
	if !a.activeWorkspace.IsZero() {
		leftParts = append(leftParts, valueStyle.Render(a.activeWorkspace.String()))
	}
	if a.lockInfo != nil {
		leftParts = append(leftParts, sdk.StyleError.Render("[locked]"))
	}
	left := strings.Join(leftParts, sep)
	right := sdk.StyleFaint.Render("tfui")
	gap := a.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	header := headerStyle.Render(left + strings.Repeat(" ", gap) + right)

	// Content
	var content string
	if a.activePlugin != nil {
		content = a.activePlugin.View(a.width, contentHeight)
	}

	if a.clipsContent(statusBar) {
		// Views may draw more rows than they are given, and nothing else clips
		// them here.
		content = lipgloss.NewStyle().MaxHeight(contentHeight).Render(content)
	}
	if a.activeOverlay != nil {
		return a.renderOverlay(statusBar)
	}

	return header + "\n\n" + content + "\n\n" + statusBar
}

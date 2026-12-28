package ui

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/internal/plugin"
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
	hints := activeHints(a.nav.Active())
	switch {
	case hints == nil:
		return nil
	case a.standalone == nil:
		return labelQAsHome(a.hintBackToCovered(hints))
	case a.busyPlugin() != nil:
		// Standalone, q quits, which the busy guard refuses.
		return slices.DeleteFunc(slices.Clone(hints), func(h sdk.KeyHint) bool { return h == sdk.HintQuit })
	}
	return hints
}

// hintBackToCovered adds Esc before q on an analysis view that covers a view: the
// plugin does not know whether there is one to return to.
func (a App) hintBackToCovered(hints []sdk.KeyHint) []sdk.KeyHint {
	quit := slices.Index(hints, sdk.HintQuit)
	if quit < 0 || len(a.nav.Below()) == 0 || a.navOf(a.nav.Active()) != plugin.NavSwitch {
		return hints
	}
	return slices.Insert(slices.Clone(hints), quit, sdk.HintBack)
}

// homeHints are the status bar's hints on the home screen.
var homeHints = []sdk.KeyHint{
	{Key: "Enter", Description: "select"},
	{Key: ":", Description: "command"},
	{Key: "q", Description: "quit"},
}

// renderStatusBar renders the bottom row: the input prompt, a command error, the
// active plugin's hints, or idleHints when no plugin is active (nothing when
// idleHints is nil). The prompt stays under a command error, since it still takes
// the keys.
func (a App) renderStatusBar(idleHints []sdk.KeyHint) string {
	switch {
	case a.input.isOpen():
		prompt := a.renderPrompt()
		if a.commandError != "" {
			return a.renderCommandError() + "\n" + prompt
		}
		return prompt
	case a.commandError != "":
		return a.renderCommandError()
	case a.holder.reading != nil:
		return sdk.StyleFaint.Padding(0, 1).MaxWidth(a.width).Render("Reading the selected workspace…")
	case a.nav.Active() != nil:
		if hints := a.pluginHints(); hints != nil {
			return a.statusBar.RenderHints(hints, a.width)
		}
		return a.statusBar.Render(a.width)
	case idleHints != nil:
		return a.statusBar.RenderHints(idleHints, a.width)
	}
	return ""
}

// renderPrompt pads the rows itself: lipgloss wraps at a set Width, which leaves
// blank rows in a long word of wide characters and drops spaces.
func (a App) renderPrompt() string {
	style := lipgloss.NewStyle().
		Background(sdk.ColorBg).
		Foreground(sdk.ColorText).
		Bold(true)
	width := a.promptWidth()
	rows := a.input.rows(width)
	for i, row := range rows {
		rows[i] = style.Render(" " + row + strings.Repeat(" ", max(0, width-ansi.StringWidth(row))) + " ")
	}
	return strings.Join(rows, "\n")
}

func (a App) promptWidth() int { return a.width - 2 }

// sizeKnown is false only before the first WindowSizeMsg arrives: an unusable size
// reported by the terminal is substituted, never left at zero.
func (a App) sizeKnown() bool { return a.width > 0 && a.height > 0 }

// questionFits reports whether the terminal shows an open y/n question whole and leaves
// a row for its lines. A text prompt always fits: were it closed, the typing would go on
// as keys.
func (a App) questionFits() bool {
	if !a.sizeKnown() || a.input.mode != sdk.InputRequestBool {
		return true
	}
	width := a.promptWidth()
	rows := a.input.rows(width)
	if slices.ContainsFunc(rows, func(row string) bool { return ansi.StringWidth(row) > width }) {
		return false
	}
	if a.input.hasLines() {
		height := a.contentHeight(len(rows))
		return height >= 1 && a.input.lines.fit(a.contentWidth(), height)
	}
	return len(rows) <= a.height
}

const tooSmallForQuestion = "The terminal is too small for this question: make it larger"

// viewAsks reports whether the next key answers a y/n question that the view draws
// itself, such as Apply's confirmation.
func (a App) viewAsks() bool {
	if a.activeOverlay != nil || a.input.isOpen() || a.commandMode {
		return false
	}
	var asker any = a.nav.Active()
	if top := topFrame(a.nav.Active()); top != nil {
		asker = top
	}
	question, ok := asker.(interface{ IsConfirming() bool })
	return ok && question.IsConfirming()
}

// asksUnseen reports whether the next key answers a y/n question that is not on the
// terminal whole.
func (a App) asksUnseen() bool {
	statusBarAsks := a.input.isOpen() && a.input.mode == sdk.InputRequestBool
	if !a.sizeKnown() {
		return statusBarAsks || a.viewAsks()
	}
	return a.viewQuestionHidden()
}

func (a App) viewQuestionHidden() bool {
	return a.viewAsks() && !a.viewFits(a.width, a.height)
}

// viewFits reports whether the view shows whole in width and height. A view that asks
// draws past them rather than leave out what the question needs.
func (a App) viewFits(width, height int) bool {
	drawnWidth, drawnHeight := lipgloss.Size(a.nav.Active().View(width, height))
	return drawnWidth <= width && drawnHeight <= height
}

// viewQuestionAlone draws the question of a view without the rest of the screen.
func (a App) viewQuestionAlone() string {
	if a.viewQuestionHidden() {
		message := strings.Join(sdkui.WrapStyled(tooSmallForQuestion, a.width), "\n")
		return sdkui.ClipHeight(message, a.height)
	}
	return a.nav.Active().View(a.width, a.height)
}

func (a App) renderCommandError() string {
	return lipgloss.NewStyle().
		Background(sdk.ColorBg).
		Foreground(sdk.ColorDanger).
		Padding(0, 1).
		Width(a.width).
		Render(a.commandError)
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
	if hints := a.activeOverlay.Hints(); hints != nil {
		statusBar = a.statusBar.RenderHints(hints, a.width)
	}
	overlayView := lipgloss.Place(a.width, a.height-lipgloss.Height(statusBar), lipgloss.Center, lipgloss.Center, box)
	return overlayView + "\n" + statusBar
}

const (
	headerHeight     = 3
	commandBarHeight = 3
	borderHeight     = 2

	standaloneHeaderHeight = 1
	blankRowsAroundContent = 2
)

// contentHeight is how many rows are left for the view above a status bar of
// statusRows: none, or less, in a terminal too short for one.
func (a App) contentHeight(statusRows int) int {
	if a.standalone != nil {
		return a.height - standaloneHeaderHeight - blankRowsAroundContent - statusRows
	}
	height := a.height - headerHeight - borderHeight - statusRows
	if a.commandMode {
		height -= commandBarHeight
	}
	return height
}

// rowUnderContent is the frame's bottom border, or the blank row of a standalone run.
const rowUnderContent = 1

// viewWithoutChrome draws the first row of content over statusBar, for a terminal that
// would lose it to the chrome. Where only one of them fits, hints give way and a prompt
// or an error does not. ok is false in a terminal with room for more.
func (a App) viewWithoutChrome(content, statusBar string) (view string, ok bool) {
	statusRows := lipgloss.Height(statusBar)
	row := sdkui.ClipHeight(content, 1)
	switch {
	case a.height > statusRows+rowUnderContent:
		return "", false
	case a.height > statusRows:
		return row + "\n" + statusBar, true
	case a.input.isOpen() || a.commandError != "":
		return statusBar, true
	}
	return row, true
}

func (a App) contentWidth() int {
	if a.standalone != nil {
		return a.width
	}
	return a.width - 2
}

func (a App) View() string {
	if !a.sizeKnown() {
		return "Loading..."
	}

	// Standalone mode: minimal chrome (single header line + hint bar)
	if a.standalone != nil {
		return a.viewStandalone()
	}

	statusBar := a.renderStatusBar(homeHints)
	contentHeight := a.contentHeight(lipgloss.Height(statusBar))
	innerWidth := a.contentWidth()
	if a.viewAsks() && !a.viewFits(innerWidth, contentHeight) {
		return a.viewQuestionAlone()
	}

	title := "Home"
	filtered, total, pinned := 0, 0, 0
	cursor, navigable := 0, 0
	active := a.nav.Active()
	if active != nil {
		title = active.Name()
	}

	var content string
	switch {
	case a.input.hasLines():
		filtered, total = len(a.input.lines.rows), len(a.input.lines.rows)
		content = a.input.lines.view(innerWidth, contentHeight)
	case active != nil:
		if c, ok := active.(sdk.Countable); ok {
			filtered, total = c.Count()
		}
		if p, ok := active.(sdk.Pinnable); ok {
			pinned = p.PinnedCount()
		}
		if pos, ok := active.(sdk.Positionable); ok {
			cursor, navigable = pos.CursorPosition()
		}
		content = active.View(innerWidth, contentHeight)
	default:
		home := a.homeView
		if a.holder.reading != nil {
			home = home.Waiting()
		}
		content = home.Render(innerWidth, contentHeight)
	}

	header := a.header.Render(a.width)
	bordered := a.contentBorder.Render(content, title, filtered, total, pinned, cursor, navigable, a.width, contentHeight+borderHeight)

	if a.activeOverlay != nil {
		return a.renderOverlay(statusBar)
	}

	if view, ok := a.viewWithoutChrome(content, statusBar); ok {
		return view
	}

	var parts []string
	parts = append(parts, header)
	if a.commandMode {
		parts = append(parts, a.commandBar.Render(a.commandInput, a.commandMatches(), a.width))
	}
	parts = append(parts, bordered)
	parts = append(parts, statusBar)
	return strings.Join(parts, "\n")
}

func (a App) viewStandalone() string {
	statusBar := a.renderStatusBar(nil)
	contentHeight := a.contentHeight(lipgloss.Height(statusBar))
	if a.viewAsks() && !a.viewFits(a.width, contentHeight) {
		return a.viewQuestionAlone()
	}

	// Minimal header: context info on left, tfui on right
	headerStyle := lipgloss.NewStyle().
		Width(a.width)
	sep := sdk.StyleFaint.Render(" › ")
	projectStyle := lipgloss.NewStyle().Foreground(sdk.ColorPrimary).Bold(true)
	valueStyle := lipgloss.NewStyle().Foreground(sdk.ColorText)

	var leftParts []string
	leftParts = append(leftParts, projectStyle.Render(filepath.Base(a.cfg.Dir)))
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
	if a.input.hasLines() {
		content = a.input.lines.view(a.width, contentHeight)
	} else if active := a.nav.Active(); active != nil {
		content = sdkui.ClipHeight(active.View(a.width, contentHeight), max(1, contentHeight))
	}

	if a.activeOverlay != nil {
		return a.renderOverlay(statusBar)
	}

	if view, ok := a.viewWithoutChrome(content, statusBar); ok {
		return view
	}

	return header + "\n\n" + content + "\n\n" + statusBar
}

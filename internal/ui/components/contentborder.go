package components

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// ContentBorder renders content in a rounded border box with a title
// and optional item count embedded in the top border line.
type ContentBorder struct{}

// NewContentBorder creates a new content border component.
func NewContentBorder() ContentBorder {
	return ContentBorder{}
}

// Render wraps content in a bordered box with title in the top border.
// If filtered != total, shows "(filtered/total)". If equal and > 0, shows "(total)".
// If pinned > 0, appends a pin icon with count.
// If navigable > 0, appends "[cursor/navigable]" position counter.
// Width is the outer box width. Height is the outer box height (including borders).
func (c ContentBorder) Render(content, title string, filtered, total, pinned, cursor, navigable, width, height int) string {
	innerWidth := width - 2
	if innerWidth < 1 {
		innerWidth = 1
	}

	titleStr := formatBorderTitle(title, filtered, total, pinned, cursor, navigable)

	topBorder := buildTopBorder(titleStr, width)
	bottomBorder := "└" + strings.Repeat("─", innerWidth) + "┘"

	borderFg := lipgloss.NewStyle().Foreground(sdk.ColorPrimary)
	topBorder = borderFg.Render(topBorder)
	bottomBorder = borderFg.Render(bottomBorder)

	// lipgloss reads MaxHeight(0) as no limit.
	rows := max(1, height-2)
	rendered := lipgloss.NewStyle().
		Width(innerWidth).
		Height(rows).
		MaxHeight(rows).
		Render(content)

	lines := []string{topBorder}
	for _, line := range strings.Split(rendered, "\n") {
		lines = append(lines, borderFg.Render("│")+line+strings.Repeat(" ", max(0, innerWidth-lipgloss.Width(line)))+borderFg.Render("│"))
	}

	return strings.Join(append(lines, bottomBorder), "\n")
}

func formatBorderTitle(title string, filtered, total, pinned, cursor, navigable int) string {
	var s string
	if total <= 0 {
		s = title
	} else if filtered == total {
		s = fmt.Sprintf("%s (%d)", title, total)
	} else {
		s = fmt.Sprintf("%s (%d/%d)", title, filtered, total)
	}
	if pinned > 0 {
		s += fmt.Sprintf(" ⌖%d", pinned)
	}
	if navigable > 0 {
		s += fmt.Sprintf(" [%d/%d]", cursor, navigable)
	}
	return s
}

func buildTopBorder(title string, width int) string {
	innerWidth := width - 2
	if innerWidth < 1 {
		innerWidth = 1
	}

	if title == "" {
		return "┌" + strings.Repeat("─", innerWidth) + "┐"
	}

	decorated := " " + title + " "
	decoratedWidth := runewidth.StringWidth(decorated)

	if decoratedWidth >= innerWidth {
		return "┌" + decorated[:innerWidth] + "┐"
	}

	leftPad := (innerWidth - decoratedWidth) / 2
	rightPad := innerWidth - decoratedWidth - leftPad

	return "┌" + strings.Repeat("─", leftPad) + decorated + strings.Repeat("─", rightPad) + "┐"
}

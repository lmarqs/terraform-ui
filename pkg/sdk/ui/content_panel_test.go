package ui_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

func TestContentPanel_RendersRowsWithGutter(t *testing.T) {
	panel := ui.NewContentPanel()

	output := panel.Render(ui.RenderParams{
		Rows:         []string{"alpha", "bravo", "charlie"},
		Width:        20,
		Height:       3,
		TotalItems:   10,
		ScrollOffset: 0,
	})
	lines := strings.Split(output, "\n")

	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}
	if !strings.HasSuffix(lines[0], "▲") {
		t.Errorf("first line should end with ▲, got %q", lines[0])
	}
	if !strings.HasSuffix(lines[len(lines)-1], "▼") {
		t.Errorf("last line should end with ▼, got %q", lines[len(lines)-1])
	}
}

func TestContentPanel_NoGutterWhenNoOverflow(t *testing.T) {
	panel := ui.NewContentPanel()

	output := panel.Render(ui.RenderParams{
		Rows:       []string{"alpha", "bravo"},
		Width:      20,
		Height:     5,
		TotalItems: 2,
	})
	lines := strings.Split(output, "\n")

	for i, line := range lines {
		if strings.ContainsAny(line, "▲▼┃│") {
			t.Errorf("line %d should have no gutter, got %q", i, line)
		}
	}
}

func TestContentPanel_TruncatesStyledContent(t *testing.T) {
	panel := ui.NewContentPanel()
	styled := lipgloss.NewStyle().Foreground(lipgloss.Color("#ff0000")).Render("very-long-resource-address-that-exceeds-width")

	output := panel.Render(ui.RenderParams{
		Rows:       []string{styled},
		Width:      20,
		Height:     5,
		TotalItems: 1,
	})
	lines := strings.Split(output, "\n")
	visWidth := lipgloss.Width(lines[0])

	if visWidth > 20 {
		t.Errorf("expected visual width <= 20, got %d", visWidth)
	}
}

func TestContentPanel_DoesNotBreakAnsiSequences(t *testing.T) {
	panel := ui.NewContentPanel()
	styled := lipgloss.NewStyle().Foreground(lipgloss.Color("#ff0000")).Render("styled-content-that-is-long-enough-to-be-truncated")

	output := panel.Render(ui.RenderParams{
		Rows:       []string{styled},
		Width:      15,
		Height:     5,
		TotalItems: 1,
	})
	stripped := ansi.Strip(output)
	if len(stripped) == 0 {
		t.Error("stripped output should not be empty")
	}
	if lipgloss.Width(output) > 15 {
		t.Errorf("visual width should not exceed panel width")
	}
}

func TestContentPanel_HorizontalScrollDropsLeadingChars(t *testing.T) {
	panel := ui.NewContentPanel()
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyRight}) // hscroll = 10

	output := panel.Render(ui.RenderParams{
		Rows:       []string{"0123456789abcdefghij"},
		Width:      10,
		Height:     5,
		TotalItems: 1,
	})
	stripped := ansi.Strip(output)
	if !strings.HasPrefix(stripped, "abcdefghij") {
		t.Errorf("expected content scrolled by 10, got %q", stripped)
	}
}

func TestContentPanel_HorizontalScrollWithStyledContent(t *testing.T) {
	panel := ui.NewContentPanel()
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyRight}) // hscroll = 10

	styled := lipgloss.NewStyle().Foreground(lipgloss.Color("#ff0000")).Render("0123456789abcdefghij")
	output := panel.Render(ui.RenderParams{
		Rows:       []string{styled},
		Width:      10,
		Height:     5,
		TotalItems: 1,
	})
	stripped := ansi.Strip(output)
	if !strings.HasPrefix(stripped, "abcdefghij") {
		t.Errorf("expected styled content scrolled by 10, got %q", stripped)
	}
	if lipgloss.Width(output) > 10 {
		t.Errorf("visual width should not exceed panel width, got %d", lipgloss.Width(output))
	}
}

func TestContentPanel_RenderWindow_GivenCursor_ShouldHighlightCursorRow(t *testing.T) {
	panel := ui.NewContentPanel()
	panel.SelectedStyle = func(s string, w int) string {
		return "[SEL]" + s
	}

	output, _ := panel.RenderWindow(ui.RenderWindowParams{
		Rows:   []string{"first", "second", "third"},
		Width:  20,
		Height: 5,
		Cursor: 1,
	})
	lines := strings.Split(output, "\n")

	if !strings.Contains(lines[1], "[SEL]") {
		t.Errorf("cursor row should have selected style applied, got %q", lines[1])
	}
	if strings.Contains(lines[0], "[SEL]") {
		t.Error("non-cursor row should not have selected style")
	}
}

func TestContentPanel_Render_GivenASelectedStyle_ShouldDrawNoSelectedRow(t *testing.T) {
	tests := []struct {
		name string
		wrap bool
	}{
		{"wrap off", false},
		{"wrap on", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			panel := ui.NewContentPanel()
			panel.SelectedStyle = func(s string, w int) string { return "[SEL]" + s }
			if tt.wrap {
				panel.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW})
			}

			output := panel.Render(ui.RenderParams{
				Rows:       []string{"first", "second", "third"},
				Width:      20,
				Height:     5,
				TotalItems: 3,
			})

			if want := "first\nsecond\nthird"; output != want {
				t.Errorf("Render = %q, want %q with no row selected", output, want)
			}
		})
	}
}

func TestContentPanel_GutterAlignedWithStyledRows(t *testing.T) {
	panel := ui.NewContentPanel()
	short := "ab"
	long := lipgloss.NewStyle().Foreground(lipgloss.Color("#00ff00")).Render("a-much-longer-content")

	output := panel.Render(ui.RenderParams{
		Rows:         []string{short, long, "mid"},
		Width:        20,
		Height:       3,
		TotalItems:   10,
		ScrollOffset: 0,
	})
	lines := strings.Split(output, "\n")

	widths := make([]int, len(lines))
	for i, line := range lines {
		widths[i] = lipgloss.Width(line)
	}

	for i := 1; i < len(widths); i++ {
		if widths[i] != widths[0] {
			t.Errorf("all lines should have same visual width, line 0=%d, line %d=%d", widths[0], i, widths[i])
		}
	}
}

func TestContentPanel_WrapModeWrapsLongContent(t *testing.T) {
	panel := ui.NewContentPanel()
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW})

	output := panel.Render(ui.RenderParams{
		Rows:       []string{"short", "this-is-a-very-long-row-that-exceeds-width"},
		Width:      15,
		Height:     10,
		TotalItems: 2,
	})

	stripped := ansi.Strip(output)
	joined := strings.ReplaceAll(stripped, "\n", "")
	if !strings.Contains(joined, "this-is-a-very-long-row-that-exceeds-width") {
		t.Errorf("wrap mode should preserve full content across lines, got %q", stripped)
	}

	for i, line := range strings.Split(output, "\n") {
		if lipgloss.Width(line) > 15 {
			t.Errorf("line %d exceeds width in wrap mode: %d > 15", i, lipgloss.Width(line))
		}
	}
}

func TestContentPanel_WrapModeRespectsHeight(t *testing.T) {
	panel := ui.NewContentPanel()
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW})

	output := panel.Render(ui.RenderParams{
		Rows:       []string{strings.Repeat("x", 100)},
		Width:      10,
		Height:     3,
		TotalItems: 1,
	})

	lines := strings.Split(output, "\n")
	if len(lines) > 3 {
		t.Errorf("wrap mode should respect height budget, got %d lines", len(lines))
	}
}

func TestContentPanel_RenderWindow_GivenCursorWithNoOverflow_ShouldHighlightWithoutGutter(t *testing.T) {
	panel := ui.NewContentPanel()
	panel.SelectedStyle = func(s string, w int) string {
		return ">" + s
	}

	output, _ := panel.RenderWindow(ui.RenderWindowParams{
		Rows:   []string{"alpha", "bravo", "charlie"},
		Width:  20,
		Height: 5,
		Cursor: 1,
	})
	lines := strings.Split(output, "\n")

	if !strings.HasPrefix(lines[1], ">") {
		t.Errorf("cursor should be applied without gutter, got %q", lines[1])
	}
	for _, line := range lines {
		if strings.ContainsAny(line, "▲▼┃│") {
			t.Error("should not have gutter when no overflow")
		}
	}
}

func TestContentPanel_EmptyReturnsEmpty(t *testing.T) {
	panel := ui.NewContentPanel()
	output := panel.Render(ui.RenderParams{
		Width:      20,
		Height:     5,
		TotalItems: 0,
	})
	if output != "" {
		t.Error("empty panel should render empty")
	}
}

func TestContentPanel_GutterMarginIsOneSpace(t *testing.T) {
	panel := ui.NewContentPanel()

	output := panel.Render(ui.RenderParams{
		Rows:         []string{"content"},
		Width:        20,
		Height:       1,
		TotalItems:   10,
		ScrollOffset: 0,
	})
	lines := strings.Split(output, "\n")
	stripped := ansi.Strip(lines[0])

	runes := []rune(stripped)
	gutterIdx := len(runes) - 1
	if gutterIdx > 0 && runes[gutterIdx-1] != ' ' {
		t.Errorf("expected one space before gutter char, got %q", string(runes[gutterIdx-1]))
	}

	if lipgloss.Width(lines[0]) != 20 {
		t.Errorf("expected visual width = 20, got %d", lipgloss.Width(lines[0]))
	}
}

func TestContentPanel_HandleKeyLeft(t *testing.T) {
	panel := ui.NewContentPanel()
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyRight})
	if sdktest.PanOf(panel) != 10 {
		t.Fatalf("expected hscroll=10 after right, got %d", sdktest.PanOf(panel))
	}
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyLeft})
	if sdktest.PanOf(panel) != 0 {
		t.Errorf("expected hscroll=0 after left, got %d", sdktest.PanOf(panel))
	}
}

func TestContentPanel_HandleKeyLeftClampsToZero(t *testing.T) {
	panel := ui.NewContentPanel()
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyLeft})
	if sdktest.PanOf(panel) != 0 {
		t.Errorf("hscroll should not go negative, got %d", sdktest.PanOf(panel))
	}
}

func TestContentPanel_HandleKeyWrapToggle(t *testing.T) {
	panel := ui.NewContentPanel()
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyRight}) // hscroll = 10
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW})
	if !panel.WrapMode() {
		t.Error("ctrl+w should enable wrap mode")
	}
	if sdktest.PanOf(panel) != 0 {
		t.Error("wrap toggle should reset hscroll")
	}
}

func TestContentPanel_RightIgnoredInWrapMode(t *testing.T) {
	panel := ui.NewContentPanel()
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW}) // wrap on
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyRight})
	if sdktest.PanOf(panel) != 0 {
		t.Error("right key should be ignored in wrap mode")
	}
}

func TestContentWidth(t *testing.T) {
	if got := ui.ContentWidth(80, true); got != 78 {
		t.Errorf("with gutter: expected 78, got %d", got)
	}
	if got := ui.ContentWidth(80, false); got != 80 {
		t.Errorf("without gutter: expected 80, got %d", got)
	}
}

func TestContentPanel_HandleKey_GivenUnrecognizedKey_ShouldReturnFalse(t *testing.T) {
	panel := ui.NewContentPanel()
	consumed := panel.HandleKey(tea.KeyMsg{Type: tea.KeyUp})
	if consumed {
		t.Error("unrecognized key should not be consumed")
	}
}

func TestContentPanel_ResetScroll_ShouldSetHScrollToZero(t *testing.T) {
	panel := ui.NewContentPanel()
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyRight}) // hscroll = 10
	if sdktest.PanOf(panel) != 10 {
		t.Fatalf("precondition: expected hscroll=10, got %d", sdktest.PanOf(panel))
	}
	panel.ResetScroll()
	if sdktest.PanOf(panel) != 0 {
		t.Errorf("ResetScroll should set hscroll to 0, got %d", sdktest.PanOf(panel))
	}
}

func TestContentPanel_Render_GivenWrapModeFillingHeight_ShouldBreakAtHeightBoundary(t *testing.T) {
	panel := ui.NewContentPanel()
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW}) // enable wrap

	// First row wraps to fill entire height (3 lines from 30 chars at width 10),
	// second row should be skipped due to linesUsed >= Height.
	output := panel.Render(ui.RenderParams{
		Rows:       []string{strings.Repeat("a", 30), "second-row-should-not-appear"},
		Width:      10,
		Height:     3,
		TotalItems: 2,
	})
	if strings.Contains(output, "second") {
		t.Error("second row should be skipped when first row wraps fill the height budget")
	}
	lines := strings.Split(output, "\n")
	if len(lines) != 3 {
		t.Errorf("expected exactly 3 lines, got %d", len(lines))
	}
}

func TestContentPanel_Render_GivenZeroContentWidth_ShouldNotPanic(t *testing.T) {
	panel := ui.NewContentPanel()

	// Width=2, TotalItems > Height forces gutter, contentWidth = 2-2 = 0
	output := panel.Render(ui.RenderParams{
		Rows:       []string{"hello", "world"},
		Width:      2,
		Height:     1,
		TotalItems: 5,
	})
	// Should not panic; output may be minimal but should not crash
	_ = output
}

func TestContentPanel_Render_GivenWrapModeWithZeroContentWidth_ShouldNotPanic(t *testing.T) {
	panel := ui.NewContentPanel()
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW}) // enable wrap

	// Width=2, TotalItems > Height → contentWidth = 0 → WrapStyled with width=0
	output := panel.Render(ui.RenderParams{
		Rows:       []string{"hello"},
		Width:      2,
		Height:     1,
		TotalItems: 5,
	})
	_ = output
}

func TestContentPanel_RenderWindow_GivenNilSelectedStyle_ShouldApplyDefaultHighlight(t *testing.T) {
	panel := ui.NewContentPanel()
	// Do NOT set SelectedStyle — leave it nil

	output, _ := panel.RenderWindow(ui.RenderWindowParams{
		Rows:   []string{"alpha", "bravo"},
		Width:  20,
		Height: 5,
		Cursor: 0,
	})
	lines := strings.Split(output, "\n")
	// Default style applies lipgloss width — the first line should be padded to contentWidth
	if lipgloss.Width(lines[0]) != 20 {
		t.Errorf("default selected style should pad to content width, got visual width %d", lipgloss.Width(lines[0]))
	}
}

func TestContentPanel_Render_GivenNegativeContentWidth_ShouldReturnEmptyTruncation(t *testing.T) {
	panel := ui.NewContentPanel()

	// Width=1, TotalItems > Height forces gutter → contentWidth = 1-2 = -1
	output := panel.Render(ui.RenderParams{
		Rows:       []string{"hello"},
		Width:      1,
		Height:     1,
		TotalItems: 5,
	})
	// truncateStyled with maxWidth=-1 returns ""
	// The result should still produce output (gutter line) or empty
	_ = output
}

func TestContentPanel_RenderWindow_GivenWrapModeCursorOnFirstWrappedLine_ShouldHighlightFirstLine(t *testing.T) {
	panel := ui.NewContentPanel()
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW}) // enable wrap
	panel.SelectedStyle = func(s string, w int) string {
		return "[SEL]" + s
	}

	output, _ := panel.RenderWindow(ui.RenderWindowParams{
		Rows:   []string{"this-is-a-long-row-for-wrapping"},
		Width:  10,
		Height: 10,
		Cursor: 0,
	})
	lines := strings.Split(output, "\n")
	if !strings.Contains(lines[0], "[SEL]") {
		t.Errorf("first wrapped line should have selection style, got %q", lines[0])
	}
	if len(lines) > 1 && strings.Contains(lines[1], "[SEL]") {
		t.Error("only first wrapped line should have selection style")
	}
}

func TestContentPanel_Render_GivenMoreRowsThanHeight_ShouldStopAtHeightLimit(t *testing.T) {
	panel := ui.NewContentPanel()

	output := panel.Render(ui.RenderParams{
		Rows:       []string{"row0", "row1", "row2", "row3", "row4"},
		Width:      20,
		Height:     2,
		TotalItems: 5,
	})
	lines := strings.Split(output, "\n")
	// Only 2 lines should appear (height=2), rows 2-4 should be truncated
	if len(lines) != 2 {
		t.Errorf("expected 2 lines (height limit), got %d", len(lines))
	}
	stripped := ansi.Strip(output)
	if strings.Contains(stripped, "row2") {
		t.Error("row2 should not appear — height budget exhausted")
	}
}

func TestContentPanel_Render_GivenZeroHeight_ShouldReturnEmpty(t *testing.T) {
	panel := ui.NewContentPanel()

	output := panel.Render(ui.RenderParams{
		Rows:       []string{"hello", "world"},
		Width:      20,
		Height:     0,
		TotalItems: 2,
	})
	if output != "" {
		t.Errorf("expected empty output with zero height, got %q", output)
	}
}

func TestContentPanel_Render_GivenStyledContentWithHScroll_ShouldPreserveTrailingEscapes(t *testing.T) {
	panel := ui.NewContentPanel()
	// Scroll by 10 to exercise truncateLeft with ANSI where visibleCount < n
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyRight}) // hscroll = 10

	// Use a styled string where ANSI codes appear at the start (before cut point)
	styled := "\x1b[31m" + "0123456789abcdef" + "\x1b[0m"
	output := panel.Render(ui.RenderParams{
		Rows:       []string{styled},
		Width:      6,
		Height:     5,
		TotalItems: 1,
	})
	stripped := ansi.Strip(output)
	if !strings.HasPrefix(stripped, "abcdef") {
		t.Errorf("expected scrolled styled content starting with 'abcdef', got %q", stripped)
	}
}

// --- Benchmarks ---

func BenchmarkContentPanel_RenderWindowFlat(b *testing.B) {
	panel := ui.NewContentPanel()
	panel.SelectedStyle = func(s string, w int) string {
		return lipgloss.NewStyle().Width(w).Render(s)
	}

	rows := make([]string, 100)
	for i := range rows {
		rows[i] = fmt.Sprintf("[ ] + module.vpc.aws_route53_record.api_gateway_%d [medium]", i)
	}

	params := ui.RenderWindowParams{
		Rows:   rows,
		Width:  120,
		Height: 20,
		Cursor: 5,
	}

	for b.Loop() {
		panel.RenderWindow(params)
	}
}

func BenchmarkContentPanel_RenderWindowWithStyledContent(b *testing.B) {
	panel := ui.NewContentPanel()
	panel.SelectedStyle = func(s string, w int) string {
		return lipgloss.NewStyle().Width(w).Render(s)
	}

	green := lipgloss.NewStyle().Foreground(lipgloss.Color("#50fa7b"))
	yellow := lipgloss.NewStyle().Foreground(lipgloss.Color("#f1fa8c"))
	rows := make([]string, 100)
	for i := range rows {
		sym := green.Render("+")
		risk := yellow.Render("[medium]")
		rows[i] = fmt.Sprintf("[ ] %s module.vpc.aws_route53_record.api_gateway_%d %s", sym, i, risk)
	}

	params := ui.RenderWindowParams{
		Rows:   rows,
		Width:  120,
		Height: 20,
		Cursor: 10,
	}

	for b.Loop() {
		panel.RenderWindow(params)
	}
}

func BenchmarkContentPanel_RenderWithHScroll(b *testing.B) {
	panel := ui.NewContentPanel()
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyRight}) // hscroll = 10

	rows := make([]string, 20)
	for i := range rows {
		rows[i] = fmt.Sprintf("[ ] + module.very_long_module_name.module.another_module.aws_cloudwatch_metric_alarm.resource_%d", i)
	}

	params := ui.RenderParams{
		Rows:         rows,
		Width:        80,
		Height:       20,
		TotalItems:   100,
		ScrollOffset: 0,
	}

	for b.Loop() {
		panel.Render(params)
	}
}

func wrapPanel() *ui.ContentPanel {
	panel := ui.NewContentPanel()
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW})
	panel.SelectedStyle = func(s string, w int) string { return "[SEL]" + s }
	return panel
}

// threeLineRows returns rows of 30 characters, each wrapping to three lines at width 10.
func threeLineRows(letters string) []string {
	rows := make([]string, len(letters))
	for i, r := range letters {
		rows[i] = strings.Repeat(string(r), 30)
	}
	return rows
}

func TestContentPanel_RenderWindow_GivenWrapModeCursorOnLastRow_ShouldPutThumbAtBottomOfTrack(t *testing.T) {
	panel := wrapPanel()

	output, offset := panel.RenderWindow(ui.RenderWindowParams{
		Rows:   threeLineRows("abcd"),
		Width:  12,
		Height: 8,
		Cursor: 3,
	})

	lines := strings.Split(output, "\n")
	if len(lines) != 8 {
		t.Fatalf("expected 8 lines, got %d:\n%s", len(lines), output)
	}
	if !strings.HasSuffix(lines[1], "│") || !strings.HasSuffix(lines[6], "┃") || !strings.HasSuffix(lines[7], "▼") {
		t.Errorf("thumb should sit at the bottom of the track, got:\n%s", output)
	}
	if !strings.Contains(output, "[SEL]"+strings.Repeat("d", 10)) {
		t.Errorf("cursor row's first wrapped line should be drawn selected, got:\n%s", output)
	}
	if offset != 1 {
		t.Errorf("offset = %d, want 1 (line 4 of 12 wrapped lines is in row b)", offset)
	}
}

func TestContentPanel_RenderWindow_GivenWrapModeCursorAboveOffset_ShouldScrollUpToCursorRow(t *testing.T) {
	panel := wrapPanel()

	output, offset := panel.RenderWindow(ui.RenderWindowParams{
		Rows:         threeLineRows("abcd"),
		Width:        12,
		Height:       5,
		Cursor:       1,
		ScrollOffset: 3,
	})

	if offset != 1 {
		t.Errorf("offset = %d, want 1 (row b)", offset)
	}
	if first := strings.Split(output, "\n")[0]; !strings.HasPrefix(first, "[SEL]"+strings.Repeat("b", 10)) {
		t.Errorf("first line should be the cursor row, got %q", first)
	}
}

func TestContentPanel_RenderWindow_GivenWrapModeBlockTallerThanHeight_ShouldShowBlockStart(t *testing.T) {
	panel := wrapPanel()

	output, offset := panel.RenderWindow(ui.RenderWindowParams{
		Rows:      threeLineRows("abcd"),
		Width:     12,
		Height:    4,
		Cursor:    1,
		CursorEnd: 4,
	})

	if offset != 1 {
		t.Errorf("offset = %d, want 1 (block start)", offset)
	}
	if first := strings.Split(output, "\n")[0]; !strings.HasPrefix(first, "[SEL]") {
		t.Errorf("first line should be the cursor row, got %q", first)
	}
}

func TestContentPanel_RenderWindow_GivenWrapModeRowsFitWidth_ShouldUseFullWidthWithoutGutter(t *testing.T) {
	panel := wrapPanel()

	output, offset := panel.RenderWindow(ui.RenderWindowParams{
		Rows:   []string{strings.Repeat("a", 12), "b"},
		Width:  12,
		Height: 5,
		Cursor: -1,
	})

	if want := strings.Repeat("a", 12) + "\nb"; output != want || offset != 0 {
		t.Errorf("RenderWindow = %q, %d, want %q, 0", output, offset, want)
	}
}

func TestContentPanel_RenderWindow_GivenWrapModeOffsetPastEnd_ShouldClampToLastPage(t *testing.T) {
	panel := wrapPanel()

	output, offset := panel.RenderWindow(ui.RenderWindowParams{
		Rows:         threeLineRows("ab"),
		Width:        12,
		Height:       5,
		Cursor:       -1,
		ScrollOffset: 9,
	})

	lines := strings.Split(output, "\n")
	if offset != 0 || len(lines) != 5 || !strings.HasPrefix(lines[1], "a") || !strings.HasPrefix(lines[2], "b") {
		t.Errorf("offset = %d, want 0 and the last page, from line 1 of row a:\n%s", offset, output)
	}
}

func TestContentPanel_RenderWindow_GivenWrapOff_ShouldWindowRowsAroundCursorBlock(t *testing.T) {
	rows := []string{"r0", "r1", "r2", "r3", "r4", "r5"}
	tests := []struct {
		name       string
		params     ui.RenderWindowParams
		wantOffset int
		want       string
	}{
		{"cursor below window scrolls down to block end", ui.RenderWindowParams{Rows: rows, Width: 10, Height: 3, Cursor: 3, CursorEnd: 5}, 2, "r2       ▲\n[SEL]r3  ┃\nr4       ▼"},
		{"cursor above window scrolls up to cursor", ui.RenderWindowParams{Rows: rows, Width: 10, Height: 3, Cursor: 1, ScrollOffset: 3}, 1, "[SEL]r1  ▲\nr2       ┃\nr3       ▼"},
		{"block taller than height shows its start", ui.RenderWindowParams{Rows: rows, Width: 10, Height: 2, Cursor: 1, CursorEnd: 5}, 1, "[SEL]r1  ▲\nr2       ▼"},
		{"offset past end clamps to last page", ui.RenderWindowParams{Rows: rows, Width: 10, Height: 3, Cursor: -1, ScrollOffset: 9}, 3, "r3       ▲\nr4       ┃\nr5       ▼"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			panel := ui.NewContentPanel()
			panel.SelectedStyle = func(s string, w int) string { return "[SEL]" + s }

			output, offset := panel.RenderWindow(tt.params)

			if offset != tt.wantOffset || output != tt.want {
				t.Fatalf("RenderWindow = %q, %d, want %q, %d", output, offset, tt.want, tt.wantOffset)
			}
		})
	}
}

func TestContentPanel_RenderWindow_GivenZeroHeight_ShouldRenderNothing(t *testing.T) {
	for _, wrap := range []bool{false, true} {
		panel := ui.NewContentPanel()
		if wrap {
			panel.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW})
		}
		if output, offset := panel.RenderWindow(ui.RenderWindowParams{Rows: []string{"a"}, Width: 10, Cursor: 0}); output != "" || offset != 0 {
			t.Errorf("wrap=%v: RenderWindow = %q, %d, want empty, 0", wrap, output, offset)
		}
	}
}

func TestContentPanel_Render_GivenWrapModeWithoutCursor_ShouldKeepRowGutterRule(t *testing.T) {
	panel := wrapPanel()

	output := panel.Render(ui.RenderParams{
		Rows:       []string{"12345678", "second-long"},
		Width:      8,
		Height:     2,
		TotalItems: 2,
	})

	if want := "12345678\nsecond-l"; output != want {
		t.Fatalf("Render = %q, want %q", output, want)
	}
}

// twoLineRows returns n rows of 16 characters, each wrapping to two lines at width 10
// once the gutter takes its two columns.
func twoLineRows(n int) []string {
	rows := make([]string, n)
	for i := range rows {
		rows[i] = fmt.Sprintf("row%02d", i) + strings.Repeat(".", 11)
	}
	return rows
}

func TestContentPanel_RenderWindow_GivenWrapToggledOnAndOff_ShouldKeepTheOffsetInRows(t *testing.T) {
	panel := ui.NewContentPanel()
	params := ui.RenderWindowParams{Rows: twoLineRows(20), Width: 12, Height: 4, Cursor: 10}

	_, offset := panel.RenderWindow(params)
	if offset != 7 {
		t.Fatalf("wrap off offset = %d, want 7 (cursor at the bottom)", offset)
	}

	panel.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW})
	params.ScrollOffset = offset
	wrapped, offset := panel.RenderWindow(params)
	if offset != 9 || !strings.HasPrefix(ansi.Strip(wrapped), "row09") {
		t.Fatalf("wrap on offset = %d, want 9, the window's top row:\n%s", offset, wrapped)
	}

	panel.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW})
	params.ScrollOffset = offset
	output, offset := panel.RenderWindow(params)
	lines := strings.Split(ansi.Strip(output), "\n")
	if offset != 9 || !strings.HasPrefix(lines[0], "row09") || !strings.HasPrefix(lines[1], "row10") {
		t.Fatalf("wrap off again offset = %d, want 9 with the cursor on the second line:\n%s", offset, output)
	}
}

func TestContentPanel_RenderWindow_GivenWrapRoundTripWithRowsThatFit_ShouldRestoreTheWrapOffOutput(t *testing.T) {
	panel := ui.NewContentPanel()
	rows := make([]string, 20)
	for i := range rows {
		rows[i] = fmt.Sprintf("row%02d", i)
	}
	params := ui.RenderWindowParams{Rows: rows, Width: 12, Height: 4, Cursor: 10}

	before, offset := panel.RenderWindow(params)
	for range 2 {
		panel.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW})
		params.ScrollOffset = offset
		_, offset = panel.RenderWindow(params)
	}
	params.ScrollOffset = offset
	if after, _ := panel.RenderWindow(params); after != before {
		t.Fatalf("wrap off after a round trip:\n%s\nwant:\n%s", after, before)
	}
}

func TestContentPanel_RenderWindow_GivenWidthChangeWithWrapOn_ShouldKeepTheTopRow(t *testing.T) {
	panel := wrapPanel()
	params := ui.RenderWindowParams{Rows: twoLineRows(20), Width: 12, Height: 4, Cursor: 10, ScrollOffset: 9}

	_, offset := panel.RenderWindow(params)
	params.Width, params.ScrollOffset = 40, offset
	output, offset := panel.RenderWindow(params)

	if offset != 9 || !strings.HasPrefix(output, "row09") {
		t.Fatalf("offset after widening = %d, want 9 (same top row):\n%s", offset, output)
	}
}

func TestContentPanel_RenderWindow_GivenWrapModeOffsetPassedBack_ShouldReadItAsTheTopRow(t *testing.T) {
	panel := wrapPanel()
	params := ui.RenderWindowParams{Rows: twoLineRows(20), Width: 12, Height: 4, Cursor: 4, ScrollOffset: 4}

	for frame := range 2 {
		output, offset := panel.RenderWindow(params)

		lines := strings.Split(ansi.Strip(output), "\n")
		if offset != 4 || len(lines) != 4 || !strings.HasPrefix(lines[0], "[SEL]row04") || !strings.HasPrefix(lines[2], "row05") {
			t.Fatalf("frame %d: offset = %d, want 4 with rows 4 and 5 on screen:\n%s", frame, offset, output)
		}
		params.ScrollOffset = offset
	}
}

func TestContentPanel_Render_GivenWideCharacters_ShouldKeepEveryCharacterAsValidUTF8(t *testing.T) {
	red := lipgloss.NewStyle().Foreground(lipgloss.Color("#ff0000"))
	tests := []struct {
		name   string
		wrap   bool
		scroll bool
		row    string
		width  int
		want   string
	}{
		{"WrapSplitsAfterTheCellsThatFit", true, false, "abcde界z", 6, "abcde界z"},
		{"WrapKeepsAWideCharacterThatStartsTheRow", true, false, "界界界", 4, "界界界"},
		{"WrapKeepsStyledWideCharacters", true, false, red.Render("abcde界z"), 6, "abcde界z"},
		{"ScrollLeftDropsWholeWideCharacters", false, true, "界界界界界界界界界界xyz", 13, "界界界界界xyz"},
		{"ScrollLeftDropsAWideCharacterStraddlingTheOffset", false, true, "a界界界界界界界界界xyz", 12, "界界界界xyz"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			panel := ui.NewContentPanel()
			if tt.wrap {
				panel.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW})
			}
			if tt.scroll {
				panel.HandleKey(tea.KeyMsg{Type: tea.KeyRight}) // hscroll = 10
			}

			output := panel.Render(ui.RenderParams{
				Rows:       []string{tt.row},
				Width:      tt.width,
				Height:     5,
				TotalItems: 1,
			})

			if !utf8.ValidString(output) {
				t.Fatalf("output is not valid UTF-8: %q", output)
			}
			got := strings.ReplaceAll(ansi.Strip(output), "\n", "")
			if got != tt.want {
				t.Errorf("content = %q, want %q", got, tt.want)
			}
			for i, line := range strings.Split(output, "\n") {
				if lipgloss.Width(line) > tt.width {
					t.Errorf("line %d is %d cells wide, over %d: %q", i, lipgloss.Width(line), tt.width, line)
				}
			}
		})
	}
}

func TestContentPanel_RenderWindow_GivenPanOffsetPastARow_ShouldShowTheRowsTailOrWholeText(t *testing.T) {
	long := "0123456789abcdefghijklmnop" // 26 cells
	tests := []struct {
		name  string
		pans  int
		rows  []string
		width int
		want  []string
	}{
		{"ShortRowShowsWholeText", 1, []string{long, "short"}, 10, []string{"abcdefghij", "short"}},
		{"RowWiderThanViewShowsItsTail", 1, []string{long, "abcdefghijklm"}, 10, []string{"abcdefghij", "defghijklm"}},
		{"RowEndingAtTheOffsetShowsItsTail", 1, []string{long, "0123456789"}, 10, []string{"abcdefghij", "0123456789"}},
		{"PanBeyondEveryRowStopsAtEachRowsEnd", 5, []string{long, "abcdefghijklm"}, 10, []string{"ghijklmnop", "defghijklm"}},
		{"WideCharactersKeepTheirCells", 1, []string{long, "界界界界界界"}, 10, []string{"abcdefghij", "界界界界界"}},
		{"GutterNarrowsTheView", 1, []string{long, "abcdefghijklm", "x", "x", "x"}, 10, []string{"abcdefgh", "fghijklm"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			panel := ui.NewContentPanel()
			for range tt.pans {
				panel.HandleKey(tea.KeyMsg{Type: tea.KeyRight})
			}

			output, _ := panel.RenderWindow(ui.RenderWindowParams{
				Rows:   tt.rows,
				Width:  tt.width,
				Height: 2,
				Cursor: 1,
			})

			lines := strings.Split(output, "\n")
			if len(lines) != len(tt.want) {
				t.Fatalf("got %d lines, want %d:\n%s", len(lines), len(tt.want), output)
			}
			for i, want := range tt.want {
				if got := strings.TrimRight(ansi.Strip(lines[i]), " ▲▼┃│"); got != want {
					t.Errorf("line %d = %q, want %q", i, got, want)
				}
			}
		})
	}
}

func rowsNamed(n int) []string {
	rows := make([]string, n)
	for i := range rows {
		rows[i] = fmt.Sprintf("r%02d", i)
	}
	return rows
}

func TestContentPanel_Move_GivenItemTallerThanWindow_ShouldScrollInsideItFirst(t *testing.T) {
	detail := []string{"head", "d0", "d1", "d2", "d3", "d4", "d5", "next"}
	type step struct {
		move     ui.Move
		wantItem int
		wantTop  string
	}
	// The item stays drawn as the cursor's, so each step starts from it.
	steps := func(first, second, third, last string) []step {
		return []step{
			{ui.MovePageUp, 0, first},
			{ui.MoveUp, 0, first},
			{ui.MoveNone, 0, first},
			{ui.MoveDown, 0, second},
			{ui.MoveUp, 0, first},
			{ui.MovePageDown, 0, third},
			{ui.MovePageDown, 0, last},
			{ui.MovePageDown, 1, last},
			{ui.MoveDown, 1, last},
			{ui.MovePageUp, 0, second},
			{ui.MovePageUp, 0, first},
			{ui.MoveEnd, 1, last},
			{ui.MoveStart, 0, first},
		}
	}
	tests := []struct {
		name  string
		wrap  bool
		rows  []string
		steps []step
	}{
		{"wrap off pages by rows", false, detail, steps("head", "d0", "d2", "d3")},
		{
			"wrap on pages by wrapped lines", true,
			[]string{"aaaaaaaaaabbbbbbbbbbcccccccccc", "ddddddddddeeeeeeeeeeffffffffffgggggggggg", "z"},
			steps("aaa", "bbb", "ddd", "eee"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			panel := ui.NewContentPanel()
			if tt.wrap {
				panel = wrapPanel()
			}
			panel.SelectedStyle = func(s string, _ int) string { return s }
			last := len(tt.rows) - 1
			blocks := []ui.Block{{Start: 0, End: last}, {Start: last, End: last + 1}}
			params := ui.RenderWindowParams{Rows: tt.rows, Width: 12, Height: 3, CursorEnd: last}
			_, params.ScrollOffset = panel.RenderWindow(params)

			for i, s := range tt.steps {
				if got := panel.Move(s.move, 0, 2, blocks); got != s.wantItem {
					t.Fatalf("step %d: Move(%d) = %d, want %d", i, s.move, got, s.wantItem)
				}
				var output string
				output, params.ScrollOffset = panel.RenderWindow(params)
				if !strings.HasPrefix(ansi.Strip(output), s.wantTop) {
					t.Fatalf("step %d: window should start at %q:\n%s", i, s.wantTop, output)
				}
			}
		})
	}
}

func TestContentPanel_Move_WhenEnteringATallItem_ShouldShowTheEndThatTheMoveMeets(t *testing.T) {
	rows := []string{"a", "b", "b1", "b2", "b3", "c"}
	blocks := []ui.Block{{Start: 0, End: 1}, {Start: 1, End: 5}, {Start: 5, End: 6}}
	tests := []struct {
		name string
		move ui.Move
		from int
		want string
	}{
		{"down", ui.MoveDown, 0, "b\nb1"},
		{"page down", ui.MovePageDown, 0, "b\nb1"},
		{"up", ui.MoveUp, 2, "b\nb1"},
		{"page up", ui.MovePageUp, 2, "b2\nb3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			panel := ui.NewContentPanel()
			panel.SelectedStyle = func(s string, _ int) string { return s }
			draw := func(item int) string {
				output, _ := panel.RenderWindow(ui.RenderWindowParams{Rows: rows, Width: 10, Height: 2, Cursor: blocks[item].Start, CursorEnd: blocks[item].End})
				lines := strings.Split(output, "\n")
				for i, line := range lines {
					lines[i] = strings.TrimRight(line, " ▲▼")
				}
				return strings.Join(lines, "\n")
			}
			draw(tt.from)

			item := panel.Move(tt.move, tt.from, len(blocks), blocks)

			if got := draw(item); item != 1 || got != tt.want {
				t.Errorf("item %d shows %q, want item 1 with %q", item, got, tt.want)
			}
		})
	}
}

func TestContentPanel_Move_WhenScrollIsReset_ShouldShowTheItemFromItsStart(t *testing.T) {
	panel := ui.NewContentPanel()
	params := ui.RenderWindowParams{Rows: rowsNamed(8), Width: 10, Height: 2, CursorEnd: 4}
	blocks := []ui.Block{{Start: 0, End: 4}, {Start: 4, End: 8}}
	panel.RenderWindow(params)
	panel.Move(ui.MoveDown, 0, 2, blocks)

	panel.ResetScroll()

	if output, _ := panel.RenderWindow(params); !strings.HasPrefix(output, "r00") {
		t.Errorf("window = %q, want the item's first row", output)
	}
}

func TestContentPanel_Move_WhenPaging_ShouldGoAsFarAsNoLineIsPassed(t *testing.T) {
	threeRows := []ui.Block{{Start: 0, End: 3}, {Start: 3, End: 6}, {Start: 6, End: 9}, {Start: 9, End: 12}, {Start: 12, End: 15}}
	headings := []ui.Block{{Start: 1, End: 2}, {Start: 2, End: 3}, {Start: 5, End: 6}, {Start: 6, End: 7}, {Start: 9, End: 10}}
	tests := []struct {
		name   string
		move   ui.Move
		from   int
		blocks []ui.Block
		height int
		lent   int // the lines of height that the next frame may not have
		want   int
	}{
		{"down by one-row items", ui.MovePageDown, 1, nil, 4, 0, 5},
		{"up by one-row items", ui.MovePageUp, 9, nil, 4, 0, 5},
		{"down by the items that fit", ui.MovePageDown, 0, threeRows, 7, 0, 2},
		{"up by the items that fit", ui.MovePageUp, 4, threeRows, 7, 0, 2},
		{"down without the lent lines", ui.MovePageDown, 0, threeRows, 7, 2, 1},
		{"down stops at the last item", ui.MovePageDown, 3, threeRows, 100, 0, 4},
		{"down from the last item", ui.MovePageDown, 4, threeRows, 7, 0, 4},
		{"up stops at the first item", ui.MovePageUp, 1, threeRows, 100, 0, 0},
		{"up from the first item", ui.MovePageUp, 0, threeRows, 7, 0, 0},
		{"down counts the rows of a heading", ui.MovePageDown, 0, headings, 4, 0, 2},
		{"up counts the rows of a heading", ui.MovePageUp, 4, headings, 4, 0, 2},
		{"a line moves by one item", ui.MoveDown, 0, threeRows, 7, 0, 1},
		{"end goes to the last item", ui.MoveEnd, 0, threeRows, 7, 0, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			panel := ui.NewContentPanel()
			count, cursor := 15, ui.Block{Start: tt.from, End: tt.from + 1}
			if tt.blocks != nil {
				count, cursor = len(tt.blocks), tt.blocks[tt.from]
			}
			panel.RenderWindow(ui.RenderWindowParams{Rows: rowsNamed(15), Width: 10, Height: tt.height, PageHeight: tt.height - tt.lent, Cursor: cursor.Start, CursorEnd: cursor.End})

			if got := panel.Move(tt.move, tt.from, count, tt.blocks); got != tt.want {
				t.Errorf("Move = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestContentPanel_Move_GivenWrappedRows_ShouldPageByTheirLines(t *testing.T) {
	panel := wrapPanel()
	rows := slices.Concat(rowsNamed(4), threeLineRows("abcd"))
	params := ui.RenderWindowParams{Rows: rows, Width: 12, Height: 6, Cursor: 3}
	panel.RenderWindow(params)

	if got := panel.Move(ui.MovePageDown, 3, len(rows), nil); got != 5 {
		t.Errorf("page down from r03 = %d, want 5: two rows of three lines fill the window", got)
	}
	params.Cursor = 7
	panel.RenderWindow(params)
	if got := panel.Move(ui.MovePageUp, 7, len(rows), nil); got != 5 {
		t.Errorf("page up from the last row = %d, want 5", got)
	}
}

func TestContentPanel_Move_GivenAListThatChangedSinceTheFrame_ShouldStayInRange(t *testing.T) {
	blocks := []ui.Block{{Start: 0, End: 3}, {Start: 3, End: 6}, {Start: 6, End: 9}}
	tests := []struct {
		name       string
		pos, count int
		blocks     []ui.Block
		want       int
	}{
		{"no items", 0, 0, nil, 0},
		{"list grew since the blocks", 0, 10, blocks, 4},
		{"list shrank since the blocks", 0, 2, blocks, 1},
		{"list grew since the frame", 0, 20, nil, 4},
		{"position past the end", 7, 3, blocks, 2},
		{"position before the start", -1, 3, blocks, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			panel := ui.NewContentPanel()
			panel.RenderWindow(ui.RenderWindowParams{Rows: rowsNamed(9), Width: 10, Height: 4})

			if got := panel.Move(ui.MovePageDown, tt.pos, tt.count, tt.blocks); got != tt.want {
				t.Errorf("Move = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestContentPanel_Move_WhenNothingWasDrawn_ShouldMoveByOne(t *testing.T) {
	if got := ui.NewContentPanel().Move(ui.MovePageDown, 0, 5, nil); got != 1 {
		t.Errorf("Move = %d, want 1", got)
	}
}

func TestContentPanel_ScrollTextTo_GivenAnotherText_ShouldStartAtTheRow(t *testing.T) {
	for _, wrap := range []bool{false, true} {
		t.Run(fmt.Sprintf("wrap=%t", wrap), func(t *testing.T) {
			panel := ui.NewContentPanel()
			if wrap {
				panel.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW})
			}
			panel.RenderText([]string{"one", "two", "three"}, 12, 2, 0)

			offset := panel.ScrollTextTo(3)
			content, _, _ := panel.RenderText([]string{"a long row of many words", "b", "c", "target", "e", "f"}, 12, 2, offset)

			if !strings.HasPrefix(content, "target") {
				t.Errorf("content = %q, want it to start with target", content)
			}
		})
	}
}

func TestContentPanel_RenderText_ShouldScrollByLinesToTheEnd(t *testing.T) {
	tests := []struct {
		name     string
		wrap     bool
		rows     []string
		wantLast int
		want     string
	}{
		{"wrap off", false, rowsNamed(6), 4, "r04"},
		{"wrap on", true, threeLineRows("ab"), 4, "bbbbbbbbbb"},
		{"no rows", true, nil, 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			panel := ui.NewContentPanel()
			if tt.wrap {
				panel = wrapPanel()
			}
			_, offset, _ := panel.RenderText(tt.rows, 12, 2, 0)

			offset = panel.ScrollText(ui.MoveEnd, offset, len(tt.rows))
			content, top, last := panel.RenderText(tt.rows, 12, 2, offset)

			if top != tt.wantLast || last != tt.wantLast || !strings.HasPrefix(content, tt.want) {
				t.Errorf("RenderText = %q, %d, %d, want %q at the last offset %d", content, top, last, tt.want, tt.wantLast)
			}
		})
	}
}

func TestContentPanel_RenderWindow_WhenSteppingThroughATallItem_ShouldSelectItsFirstVisibleLine(t *testing.T) {
	for _, wrap := range []bool{false, true} {
		panel := ui.NewContentPanel()
		rows, lines := rowsNamed(6), 5
		if wrap {
			panel = wrapPanel()
			rows, lines = threeLineRows("abz"), 6
		}
		panel.SelectedStyle = func(s string, _ int) string { return "[SEL]" + s }
		last := len(rows) - 1
		blocks := []ui.Block{{Start: 0, End: last}, {Start: last, End: last + 1}}
		params := ui.RenderWindowParams{Rows: rows, Width: 12, Height: 2, CursorEnd: last}

		for step := range lines - 1 {
			output, offset := panel.RenderWindow(params)
			if !strings.HasPrefix(output, "[SEL]") || strings.Count(output, "[SEL]") != 1 {
				t.Errorf("wrap %v, step %d: only the first line should be selected:\n%s", wrap, step, output)
			}
			params.ScrollOffset = offset
			panel.Move(ui.MoveDown, 0, 2, blocks)
		}
	}
}

func TestContentPanel_ResetItemScroll_ShouldKeepThePan(t *testing.T) {
	panel := ui.NewContentPanel()
	params := ui.RenderWindowParams{Rows: rowsNamed(8), Width: 10, Height: 2, CursorEnd: 8}
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyRight})
	panel.RenderWindow(params)
	panel.Move(ui.MovePageDown, 0, 1, []ui.Block{{Start: 0, End: 8}})

	panel.ResetItemScroll()

	if output, _ := panel.RenderWindow(params); !strings.HasPrefix(output, "r00") || sdktest.PanOf(panel) != 10 {
		t.Errorf("window = %q, pan = %d, want the first row and the pan kept", output, sdktest.PanOf(panel))
	}
}

func styledWrappingRows(count int) []string {
	rows := make([]string, count)
	for i := range rows {
		rows[i] = fmt.Sprintf("\x1b[32mrow %04d\x1b[0m %s", i, strings.Repeat("word ", 30))
	}
	return rows
}

func TestContentPanel_GivenTheSameWrappedRows_ShouldLayThemOutOnce(t *testing.T) {
	rows := styledWrappingRows(1000)
	tests := []struct {
		name string
		draw func(panel *ui.ContentPanel)
	}{
		{name: "RenderText", draw: func(panel *ui.ContentPanel) { panel.RenderText(rows, 60, 10, 0) }},
		{name: "RenderWindow", draw: func(panel *ui.ContentPanel) {
			panel.RenderWindow(ui.RenderWindowParams{Rows: rows, Width: 60, Height: 10, Cursor: 0})
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			panel := wrapPanel()
			tt.draw(panel)

			if allocs := testing.AllocsPerRun(10, func() { tt.draw(panel) }); allocs >= float64(len(rows)) {
				t.Errorf("a repeated draw allocates %v times, want below %d", allocs, len(rows))
			}
		})
	}
}

func TestContentPanel_GivenWrappedRowsDrawnBefore_ShouldDrawLikeAFreshPanelAfterAChange(t *testing.T) {
	text := func(panel *ui.ContentPanel, rows []string, width, height int) string {
		content, _, _ := panel.RenderText(rows, width, height, 0)
		return content
	}
	window := func(panel *ui.ContentPanel, rows []string, width, height int) string {
		content, _ := panel.RenderWindow(ui.RenderWindowParams{Rows: rows, Width: width, Height: height, Cursor: 0})
		return content
	}
	tests := []struct {
		name          string
		draw          func(panel *ui.ContentPanel, rows []string, width, height int) string
		change        func(rows []string)
		width, height int
	}{
		{name: "RenderText, a row changed in place", draw: text, change: func(rows []string) { rows[0] = "changed" }, width: 20, height: 3},
		{name: "RenderText, another width", draw: text, width: 30, height: 3},
		{name: "RenderText, another height", draw: text, width: 20, height: 8},
		{name: "RenderWindow, a row changed in place", draw: window, change: func(rows []string) { rows[0] = "changed" }, width: 20, height: 3},
		{name: "RenderWindow, another width", draw: window, width: 30, height: 3},
		{name: "RenderWindow, another height", draw: window, width: 20, height: 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := []string{strings.Repeat("a", 30), strings.Repeat("b", 30)}
			panel := wrapPanel()
			const overflowingHeight = 3
			tt.draw(panel, rows, 20, overflowingHeight)
			if tt.change != nil {
				tt.change(rows)
			}

			got := tt.draw(panel, rows, tt.width, tt.height)

			if want := tt.draw(wrapPanel(), rows, tt.width, tt.height); got != want {
				t.Errorf("output =\n%s\nwant\n%s", got, want)
			}
		})
	}
}

func TestContentPanel_RenderWindow_GivenTheCursorMovedOverWrappedRows_ShouldSelectOnlyOneLine(t *testing.T) {
	panel := wrapPanel()
	params := ui.RenderWindowParams{Rows: threeLineRows("abc"), Width: 12, Height: 20, Cursor: 0}
	panel.RenderWindow(params)
	params.Cursor = 1

	output, _ := panel.RenderWindow(params)

	if got := strings.Count(output, "[SEL]"); got != 1 || !strings.Contains(output, "[SEL]"+strings.Repeat("b", 10)) {
		t.Errorf("want only row b selected, got:\n%s", output)
	}
}

func TestContentPanel_TextFits_ShouldCountTheGutterBesideAWideCharacter(t *testing.T) {
	wide := "\u0915" + strings.Repeat("\u093e", 9)
	for _, tc := range []struct {
		width, height int
		fits          bool
	}{
		{width: 9, height: 10, fits: false},
		{width: 10, height: 10, fits: true},
		{width: 10, height: 1, fits: false},
		{width: 20, height: 1, fits: true},
	} {
		panel := ui.NewContentPanel()
		panel.MarkWraps = true
		panel.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW})
		if got := panel.TextFits([]string{"a", wide, "b"}, tc.width, tc.height); got != tc.fits {
			t.Errorf("TextFits in %dx%d = %t, want %t", tc.width, tc.height, got, tc.fits)
		}
	}
}

func TestContentPanel_TextFits_ShouldFollowTheWrapMode(t *testing.T) {
	for _, tc := range []struct {
		row   string
		width int
		wraps bool
		fits  bool
	}{
		{row: "abcdefgh", width: 4, wraps: false, fits: false},
		{row: "abcdefgh", width: 8, wraps: false, fits: true},
		{row: "a\tb", width: 4, wraps: false, fits: false},
		{row: "abcdefgh", width: 4, wraps: true, fits: true},
	} {
		panel := ui.NewContentPanel()
		panel.MarkWraps = true
		if tc.wraps {
			panel.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW})
		}
		if got := panel.TextFits([]string{tc.row}, tc.width, 10); got != tc.fits {
			t.Errorf("wraps=%t: TextFits(%q, %d) = %t, want %t", tc.wraps, tc.row, tc.width, got, tc.fits)
		}
	}
}

package ui

import (
	"math"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
)

// GutterWidth is the number of columns reserved for the scroll gutter and its margin.
const GutterWidth = 2

// ContentWidth returns the available width for row content given whether a gutter is present.
func ContentWidth(width int, hasGutter bool) int {
	if hasGutter {
		return width - GutterWidth
	}
	return width
}

// ContentPanel is a stateful rendering component that owns the horizontal layout
// concerns of a scrollable content area: truncation, horizontal scroll, wrap toggle,
// cursor highlighting, and scroll gutter alignment.
//
// Which rows exist and where the cursor is stay with the tree or list that understands the
// data structure. A list passes every row to RenderWindow, stores the offset it returns and
// asks Move where a key leads. A text without a cursor does the same with RenderText and
// ScrollText. Render draws rows the caller windowed itself.
//
// Only the panel knows how many lines a wrapped row takes, so it measures the pages: a page
// never leaves a gap between the screen before it and the one after.
type ContentPanel struct {
	hScroll  int
	wrapMode bool
	block    blockScroll
	list     frameLines
	text     frameLines
	layout   wrapCache

	// SelectedStyle applies cursor highlighting. If nil, uses default.
	SelectedStyle func(s string, width int) string

	// MarkWraps makes RenderText and RenderWindow wrap as WrapMarked does.
	MarkWraps bool
}

// NewContentPanel creates a panel with default state.
func NewContentPanel() *ContentPanel {
	return &ContentPanel{}
}

// RenderParams holds the per-frame inputs of Render.
type RenderParams struct {
	// Rows is the visible rows, already windowed by the caller.
	Rows []string
	// Width is the total available width (including gutter).
	Width int
	// Height is the maximum number of visual lines to render.
	Height int
	// TotalItems is the total number of items in the full list (for gutter thumb).
	TotalItems int
	// ScrollOffset is the position of Rows in the full list (for gutter thumb positioning).
	ScrollOffset int
}

// RenderWindowParams holds the per-frame inputs of RenderWindow.
type RenderWindowParams struct {
	// Rows is every row of the list.
	Rows []string
	// Width is the total available width (including gutter).
	Width int
	// Height is the maximum number of visual lines to render.
	Height int
	// Cursor is the index into Rows of the highlighted row (-1 for none).
	Cursor int
	// CursorEnd is one past the last row of the cursor's block, such as a row and the
	// detail rows under it. Zero or less means the block is the cursor row alone.
	CursorEnd int
	// ScrollOffset is the offset RenderWindow returned last frame: the index of the
	// window's top row.
	ScrollOffset int
	// PageHeight is Height without the lines a caller lends to a cursor block that needs
	// them, since the next frame may not have them. Zero means Height.
	PageHeight int
}

// frameLines is where the last frame put each row, in display lines.
type frameLines struct {
	// starts is each row's first line, followed by the line count. It is nil with wrap
	// off, where a row is a line.
	starts []int
	rows   int
	page   int // the lines a page takes
}

func (f frameLines) line(row int) int {
	if f.starts == nil {
		return row
	}
	return f.starts[row]
}

// rowAt returns the row that line belongs to, and how far into the row it is.
func (f frameLines) rowAt(line int) (row, into int) {
	if f.starts == nil {
		return line, 0
	}
	for row+1 < f.rows && f.starts[row+1] <= line {
		row++
	}
	return row, line - f.starts[row]
}

type wrapCache struct {
	rows          []string
	width, height int
	marked        bool
	lines         []string
	starts        []int
}

// blockScroll is how far RenderWindow has moved into the cursor's block, in the unit it
// measured the block in last frame: rows with wrap off, wrapped lines with wrap on.
type blockScroll struct {
	cursor int // the cursor the scroll belongs to; another cursor starts at the block's top
	into   int
	max    int  // the block's height minus the window's, or 0 when the block fits
	height int  // the window's height
	jumped bool // into is for the next frame, whatever its cursor
}

// HScroll returns the current horizontal scroll offset.
func (p *ContentPanel) HScroll() int {
	return p.hScroll
}

// WrapMode returns whether wrap mode is active.
func (p *ContentPanel) WrapMode() bool {
	return p.wrapMode
}

// HandleKey processes horizontal navigation keys.
// Returns true if the key was consumed.
func (p *ContentPanel) HandleKey(msg tea.KeyMsg) bool {
	switch msg.String() {
	case "left":
		p.hScroll -= 10
		if p.hScroll < 0 {
			p.hScroll = 0
		}
		return true
	case "right":
		if !p.wrapMode {
			p.hScroll += 10
		}
		return true
	case "ctrl+w":
		p.wrapMode = !p.wrapMode
		p.hScroll = 0
		return true
	}
	return false
}

// ResetScroll resets horizontal scroll and the scroll inside the cursor's block (e.g. on
// filter change or reload).
func (p *ContentPanel) ResetScroll() {
	p.hScroll = 0
	p.ResetItemScroll()
}

// ResetItemScroll makes the next RenderWindow show the cursor's item from its first line. A
// list calls it when it rebuilds, since another item can take the cursor's place.
func (p *ContentPanel) ResetItemScroll() {
	p.block = blockScroll{}
}

// Move returns the item m leads to from pos in a list of count items, as last drawn by
// RenderWindow. blocks holds the rows of every item, or is nil when each takes one.
//
// While the item at pos is taller than the window, m first scrolls inside it and the item
// stays the same. A page up onto such an item starts at its last line, the other moves at
// its first, except that MoveEnd shows the end of the list.
func (p *ContentPanel) Move(m Move, pos, count int, blocks []Block) int {
	if p.scrollInBlock(m) {
		return pos
	}
	next := p.itemAfter(m, pos, count, blocks)
	if m == MoveEnd || m == MovePageUp && next != pos {
		p.block.into, p.block.jumped = math.MaxInt, true
	}
	if m == MoveStart {
		p.block.into, p.block.jumped = 0, true
	}
	return next
}

// scrollInBlock moves the next RenderWindow inside the cursor's block, and reports false
// when the block has no more lines that way or m jumps to an end of the list.
func (p *ContentPanel) scrollInBlock(m Move) bool {
	if m == MoveStart || m == MoveEnd {
		return false
	}
	into := min(p.block.into, p.block.max)
	p.block.into = m.Apply(into, p.block.max+1, p.block.height)
	return p.block.into != into
}

// itemAfter is Move without the scroll inside an item. A page goes as far as the item
// at pos stays next to the new window, and at least one item.
func (p *ContentPanel) itemAfter(m Move, pos, count int, blocks []Block) int {
	block := func(item int) Block {
		if blocks == nil {
			return Block{item, item + 1}
		}
		return blocks[item]
	}
	drawn := pos >= 0 && pos < count && (blocks == nil || len(blocks) == count) && block(count-1).End <= p.list.rows
	if !drawn || m != MovePageUp && m != MovePageDown {
		return m.Apply(pos, count, p.list.page)
	}
	first := func(item int) int { return p.list.line(block(item).Start) }
	end := func(item int) int { return p.list.line(block(item).End) }
	next := pos
	if m == MovePageDown {
		for next+1 < count && (next == pos || end(next+1) <= end(pos)+p.list.page) {
			next++
		}
		return next
	}
	for next > 0 && (next == pos || first(next-1) >= first(pos)-p.list.page) {
		next--
	}
	return next
}

// RenderText draws rows as a text without a cursor, from the display line offset on, and
// returns the offset it drew from and the last one, which shows the end of the text. The
// caller keeps the offset for the next frame. When the lines change because wrap or the
// width did, the row at the top stays there.
func (p *ContentPanel) RenderText(rows []string, width, height, offset int) (content string, top, last int) {
	lines, drawn := rows, frameLines{rows: len(rows), page: height}
	if p.wrapMode && len(rows) > 0 {
		lines, drawn.starts = p.layout.wrapToFit(rows, width, height, p.MarkWraps)
	}
	if len(rows) > 0 && (p.text.starts != nil || drawn.starts != nil) {
		row, into := p.text.rowAt(max(0, offset))
		row = min(row, len(rows)-1)
		offset = min(drawn.line(row)+into, drawn.line(row+1)-1)
	}
	p.text = drawn
	last = max(0, len(lines)-height)
	top = max(0, min(offset, last))
	return p.Render(RenderParams{
		Rows:         lines[top:],
		Width:        width,
		Height:       height,
		TotalItems:   len(lines),
		ScrollOffset: top,
	}), top, last
}

// TextFits reports whether RenderText has the width for every line of rows, as the wrap
// mode lays them out. Wrapped lines can be too wide only with MarkWraps.
func (p *ContentPanel) TextFits(rows []string, width, height int) bool {
	lines := rows
	if p.wrapMode {
		lines, _ = p.layout.wrapToFit(rows, width, height, p.MarkWraps)
	}
	contentWidth := ContentWidth(width, len(lines) > height)
	return !slices.ContainsFunc(lines, func(line string) bool { return ansi.StringWidth(expandTabs(line)) > contentWidth })
}

// ScrollText returns the offset m leads to from offset in a text of rows rows, as last
// drawn by RenderText, which stops it at the last screen.
func (p *ContentPanel) ScrollText(m Move, offset, rows int) int {
	return m.Apply(offset, max(rows, p.text.line(p.text.rows)), p.text.page)
}

// ScrollTextTo returns the offset that makes the next RenderText start at row of a text
// that can differ from the last one drawn, from the start of its lines. It drops that
// one's layout, so that RenderText takes the offset as a row.
func (p *ContentPanel) ScrollTextTo(row int) int {
	p.text = frameLines{rows: row + 1, page: p.text.page}
	p.hScroll = 0
	return row
}

// Render draws rows the caller windowed itself, with no row selected.
func (p *ContentPanel) Render(params RenderParams) string {
	return p.renderSlice(params, -1)
}

// renderSlice draws a pre-windowed slice and selects the cursor row when wrap is off.
// With wrap on the caller scrolls by rows, so the gutter counts rows: narrowing the
// content for wrapped lines would push lines past where the caller can scroll.
func (p *ContentPanel) renderSlice(params RenderParams, cursor int) string {
	if len(params.Rows) == 0 || params.Height <= 0 {
		return ""
	}

	hasGutter := params.TotalItems > params.Height
	contentWidth := ContentWidth(params.Width, hasGutter)

	var lines []string
	if p.wrapMode {
		lines, _ = wrapRows(params.Rows[:min(len(params.Rows), params.Height)], contentWidth, false)
	} else {
		for i, row := range params.Rows[:min(len(params.Rows), params.Height)] {
			row = expandTabs(row)
			// The offset is shared by every row; a row shorter than it shows its tail, so the
			// cursor never lands on a blank line.
			offset := min(p.hScroll, ansi.StringWidth(row)-contentWidth)
			line := truncateStyled(scrollLeft(row, offset), contentWidth)

			if i == cursor {
				line = p.applySelected(line, contentWidth)
			}

			lines = append(lines, line)
		}
	}
	lines = lines[:min(len(lines), params.Height)]

	if hasGutter {
		lines = RenderScrollGutter(lines, ScrollGutterOpts{
			ViewOffset:     params.ScrollOffset,
			TotalItems:     params.TotalItems,
			ViewportHeight: params.Height,
			Width:          params.Width - 1,
		})
	}

	return strings.Join(lines, "\n")
}

// RenderWindow renders a list from every row rather than a pre-windowed slice.
// It scrolls from params.ScrollOffset only as far as needed to show the cursor's block, so
// the cursor row's first line is drawn, as selected, unless Move moved the window down a
// block taller than it; then the window's first line is. With wrap on it measures in
// wrapped lines, so the window can start partway through its top row, and the gutter thumb
// uses the same measure. The returned offset is the index of the window's top row in both
// wrap modes; the caller keeps it for the next frame.
func (p *ContentPanel) RenderWindow(params RenderWindowParams) (string, int) {
	rows, height := params.Rows, params.Height
	p.list = frameLines{rows: len(rows), page: height}
	if params.PageHeight > 0 {
		p.list.page = params.PageHeight
	}
	if height <= 0 {
		return "", params.ScrollOffset
	}
	if params.Cursor != p.block.cursor && !p.block.jumped {
		p.block.into = 0
	}
	p.block.cursor, p.block.jumped = params.Cursor, false
	if !p.wrapMode {
		start, end := blockRows(params.Cursor, params.CursorEnd, len(rows))
		offset := p.scrollTo(params.ScrollOffset, start, end, height, len(rows))
		return p.renderSlice(RenderParams{
			Rows:         rows[offset:min(len(rows), offset+height)],
			Width:        params.Width,
			Height:       height,
			TotalItems:   len(rows),
			ScrollOffset: offset,
		}, selectedLine(start, offset)), offset
	}

	return p.renderWrapped(params, params.ScrollOffset)
}

// renderWrapped draws params.Rows wrapped, starting from the first line of row top and
// scrolling just far enough to show the cursor's block. It returns the row at the top of
// the window.
func (p *ContentPanel) renderWrapped(params RenderWindowParams, top int) (string, int) {
	rows, height := params.Rows, params.Height
	lines, starts := p.layout.wrapToFit(rows, params.Width, height, p.MarkWraps)
	p.list.starts = starts
	start, end := blockRows(params.Cursor, params.CursorEnd, len(rows))
	if start >= 0 {
		start, end = starts[start], starts[end]
	}
	offset := p.scrollTo(starts[min(max(0, top), len(rows))], start, end, height, len(lines))
	hasGutter := len(lines) > height
	visible := slices.Clone(lines[offset:min(len(lines), offset+height)])
	if selected := selectedLine(start, offset); selected >= 0 {
		visible[selected] = p.applySelected(visible[selected], ContentWidth(params.Width, hasGutter))
	}
	if hasGutter {
		visible = RenderScrollGutter(visible, ScrollGutterOpts{
			ViewOffset:     offset,
			TotalItems:     len(lines),
			ViewportHeight: height,
			Width:          params.Width - 1,
		})
	}
	top, _ = p.list.rowAt(offset)
	return strings.Join(visible, "\n"), top
}

// selectedLine is the line of a window at offset that shows the cursor whose block begins
// at start, or -1 without a cursor.
func selectedLine(start, offset int) int {
	if start < 0 {
		return -1
	}
	return max(0, start-offset)
}

// blockRows returns the row span [start, end) of the cursor's block, with start -1 when
// the cursor is outside the rows.
func blockRows(cursor, cursorEnd, total int) (int, int) {
	if cursor < 0 || cursor >= total {
		return -1, -1
	}
	return cursor, min(total, max(cursorEnd, cursor+1))
}

// wrapRows wraps every row to width. It returns the lines and, for each row, the index of
// its first line, followed by the line count.
func wrapRows(rows []string, width int, marked bool) ([]string, []int) {
	wrap := WrapStyled
	if marked {
		wrap = WrapMarked
	}
	var lines []string
	starts := make([]int, 0, len(rows)+1)
	for _, row := range rows {
		starts = append(starts, len(lines))
		lines = append(lines, wrap(row, width)...)
	}
	return lines, append(starts, len(lines))
}

// wrapToFit is wrapRows at the width the gutter leaves when the lines pass height.
func wrapToFit(rows []string, width, height int, marked bool) ([]string, []int) {
	lines, starts := wrapRows(rows, width, marked)
	if len(lines) > height {
		return wrapRows(rows, ContentWidth(width, true), marked)
	}
	return lines, starts
}

// wrapToFit returns the cache's own slices: a caller that writes into them changes the next frame.
func (c *wrapCache) wrapToFit(rows []string, width, height int, marked bool) ([]string, []int) {
	if width != c.width || height != c.height || marked != c.marked || !slices.Equal(rows, c.rows) {
		lines, starts := wrapToFit(rows, width, height, marked)
		*c = wrapCache{rows: slices.Clone(rows), width: width, height: height, marked: marked, lines: lines, starts: starts}
	}
	return c.lines, c.starts
}

// scrollTo returns the offset nearest to offset that shows the span [start, end) within
// height units of total. A span taller than height shows from start, moved down as far as
// Move asked; scrollTo records the span's overflow for Move.
func (p *ContentPanel) scrollTo(offset, start, end, height, total int) int {
	p.block.max, p.block.height = 0, height
	if start >= 0 {
		p.block.max = max(0, end-start-height)
	}
	p.block.into = min(p.block.into, p.block.max)
	if p.block.into > 0 {
		return start + p.block.into
	}
	if start >= 0 {
		if start < offset {
			offset = start
		}
		if end > offset+height {
			offset = min(start, end-height)
		}
	}
	return max(0, min(offset, total-height))
}

func (p *ContentPanel) applySelected(s string, width int) string {
	if p.SelectedStyle != nil {
		return p.SelectedStyle(s, width)
	}
	return lipgloss.NewStyle().Width(width).Render(s)
}

// truncateStyled truncates a possibly-styled string to maxWidth visible characters
// without breaking ANSI escape sequences.
func truncateStyled(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	return ansi.Truncate(s, maxWidth, "")
}

// scrollLeft removes the first n visible characters from a styled string,
// preserving ANSI escape sequences.
func scrollLeft(s string, n int) string {
	if n <= 0 {
		return s
	}
	w := ansi.StringWidth(s)
	if n >= w {
		return ""
	}
	return truncateLeft(s, n)
}

// truncateLeft removes the first n cells from an ANSI string, preserving escape sequences
// that apply to remaining content. A grapheme cluster that starts before cell n is removed whole.
func truncateLeft(s string, n int) string {
	if n <= 0 {
		return s
	}

	stripped := ansi.Strip(s)
	totalWidth := ansi.StringWidth(stripped)
	if n >= totalWidth {
		return ""
	}

	var result strings.Builder
	visibleCount := 0
	i := 0
	inEscape := false

	for i < len(s) {
		b := s[i]

		if b == 0x1b {
			inEscape = true
			if visibleCount >= n {
				result.WriteByte(b)
			}
			i++
			continue
		}

		if inEscape {
			if visibleCount >= n {
				result.WriteByte(b)
			}
			if b != '[' && b != ';' && (b < '0' || b > '9') {
				inEscape = false
			}
			i++
			continue
		}

		// Walk grapheme clusters, as ansi.Truncate does, so a flag or ZWJ sequence is never split.
		cluster, _, width, _ := uniseg.FirstGraphemeClusterInString(s[i:], -1)
		if visibleCount >= n {
			result.WriteString(cluster)
		}
		visibleCount += width
		i += len(cluster)
	}

	return result.String()
}

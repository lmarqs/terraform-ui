package ui

import (
	"strings"

	"github.com/charmbracelet/x/ansi/parser"
	"github.com/rivo/uniseg"
)

// WrapStyled breaks a styled string into multiple lines of at most width visible characters.
// Each line also carries every later escape sequence, so a style it opens is closed. A style
// that spans a break is lost after it, so wrap the text before styling it whole.
//
// It does not read or copy the rest of the text again for each line, so a long line stays cheap.
func WrapStyled(s string, width int) []string {
	if width <= 0 {
		return []string{s}
	}
	end, cells, state := fitCells(s, width)
	if end == len(s) {
		return []string{s}
	}
	controls := controlTail{text: s, rest: controlsOf(s, parser.GroundState)}
	var lines []string
	start := 0
	for end < len(s) {
		if cells == 0 {
			// The first character is wider than the line: drop it, as truncateStyled does.
			start += skipCells(s[start:], 1)
		} else {
			lines = append(lines, s[start:end]+controls.from(end, state))
			start += skipCells(s[start:], cells)
		}
		end, cells, state = fitCells(s[start:], width)
		end += start
	}
	if cells > 0 {
		lines = append(lines, s[start:])
	}
	return lines
}

// fitCells returns the offset of the first character of s that does not fit in width
// cells, or len(s), with the cells before it and the parser state there.
func fitCells(s string, width int) (end, cells int, state parser.State) {
	state = parser.GroundState
	for end < len(s) {
		size, w, printable, next := nextToken(s[end:], state)
		if printable && cells+w > width {
			break
		}
		end, cells, state = end+size, cells+w, next
	}
	return end, cells, state
}

// nextToken reads one grapheme cluster, or one byte of a control character or escape sequence.
func nextToken(s string, state parser.State) (size, width int, printable bool, next parser.State) {
	next, action := parser.Table.Transition(state, s[0])
	if next == parser.Utf8State {
		cluster, _, w, _ := uniseg.FirstGraphemeClusterInString(s, -1)
		return len(cluster), w, true, parser.GroundState
	}
	if action == parser.PrintAction {
		return 1, 1, true, next
	}
	return 1, 0, false, next
}

// controlsOf returns the control characters and escape sequences of s without its text.
func controlsOf(s string, state parser.State) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		size, _, printable, next := nextToken(s[i:], state)
		if !printable {
			b.WriteByte(s[i])
			state = next
		}
		i += size
	}
	return b.String()
}

// controlTail gives controlsOf the text after an offset, for offsets that only grow,
// without reading that text again for each of them.
type controlTail struct {
	text  string
	pos   int
	state parser.State
	rest  string // the controls from pos on
}

func (c *controlTail) from(offset int, state parser.State) string {
	for c.pos < offset {
		size, _, printable, next := nextToken(c.text[c.pos:], c.state)
		if !printable {
			c.rest, c.state = c.rest[1:], next
		}
		c.pos += size
	}
	if c.pos != offset || c.state != state {
		// A line break inside a malformed escape sequence: the two readings differ.
		return controlsOf(c.text[offset:], state)
	}
	return c.rest
}

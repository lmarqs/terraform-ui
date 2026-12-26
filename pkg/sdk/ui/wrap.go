package ui

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi/parser"
	"github.com/rivo/uniseg"
)

// tabSpaces is what lipgloss draws for a tab, whatever its column.
const tabSpaces = "    "

func expandTabs(s string) string { return strings.ReplaceAll(s, "\t", tabSpaces) }

// VisibleText makes text from outside tfui safe to draw. A control character or escape
// sequence in it could move the cursor or clear the screen, so each control character
// shows as its symbol, such as ␛. Line breaks stay, and tabs become spaces.
func VisibleText(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r < ' ':
			return '␀' + r
		case r == 0x7f:
			return '␡'
		case r >= 0x80 && r < 0xa0:
			return '\ufffd'
		}
		return r
	}, expandTabs(strings.ReplaceAll(s, "\r\n", "\n")))
}

// WrapStyled breaks a styled string into rows of at most width cells, with tabs as spaces.
// Each row holds its own text and styles, opens with the style active at the break and
// closes what it leaves open. Control characters and escape sequences other than styles
// are left out. A character wider than width is dropped, as truncateStyled does.
func WrapStyled(s string, width int) []string {
	if width <= 0 {
		return []string{s}
	}
	s = expandTabs(s)
	var (
		rows  []string
		row   []byte
		cells int
		style sgrStyle
	)
	endRow := func() {
		if style.active() {
			row = append(row, "\x1b[0m"...)
		}
		rows = append(rows, string(row))
	}
	for s != "" {
		size, w, printable := nextToken(s)
		token := s[:size]
		s = s[size:]
		if !printable {
			if params, ok := sgrParams(token); ok {
				row = append(row, token...)
				style.apply(params)
			}
			continue
		}
		if w > width {
			continue
		}
		if cells+w > width {
			endRow()
			row = append(row[:0], style.open()...)
			cells = 0
		}
		row = append(row, token...)
		cells += w
	}
	endRow()
	return rows
}

// nextToken reads one grapheme cluster, control character or whole escape sequence.
func nextToken(s string) (size, width int, printable bool) {
	state, action := parser.Table.Transition(parser.GroundState, s[0])
	if state == parser.Utf8State {
		cluster, _, w, _ := uniseg.FirstGraphemeClusterInString(s, -1)
		return len(cluster), w, true
	}
	if action == parser.PrintAction {
		return 1, 1, true
	}
	size = 1
	for size < len(s) && state != parser.GroundState {
		state, _ = parser.Table.Transition(state, s[size])
		if state == parser.Utf8State {
			break // text that cuts a broken sequence short
		}
		size++
	}
	return size, 0, false
}

// sgrParams returns the parameters of a sequence that sets the text style (SGR).
func sgrParams(sequence string) (string, bool) {
	params, isCSI := strings.CutPrefix(sequence, "\x1b[")
	params, isStyle := strings.CutSuffix(params, "m")
	return params, isCSI && isStyle && strings.Trim(params, "0123456789;:") == ""
}

// sgrStyle is the active text style: for each attribute, the parameters that set it. It
// keeps the last one only, so it stays small however many sequences a text holds.
type sgrStyle [sgrAttributes]string

const (
	sgrBold = iota
	sgrFaint
	sgrItalic
	sgrUnderline
	sgrBlink
	sgrReverse
	sgrHidden
	sgrStrike
	sgrOverline
	sgrForeground
	sgrBackground
	sgrUnderlineColor
	sgrAttributes
)

var sgrSets = map[int]int{
	1: sgrBold, 2: sgrFaint, 3: sgrItalic, 4: sgrUnderline, 21: sgrUnderline, 5: sgrBlink, 6: sgrBlink,
	7: sgrReverse, 8: sgrHidden, 9: sgrStrike, 53: sgrOverline,
	38: sgrForeground, 48: sgrBackground, 58: sgrUnderlineColor,
}

var sgrClears = map[int][]int{
	22: {sgrBold, sgrFaint}, 23: {sgrItalic}, 24: {sgrUnderline}, 25: {sgrBlink}, 27: {sgrReverse},
	28: {sgrHidden}, 29: {sgrStrike}, 55: {sgrOverline},
	39: {sgrForeground}, 49: {sgrBackground}, 59: {sgrUnderlineColor},
}

func init() {
	for color := range 8 {
		sgrSets[30+color], sgrSets[90+color] = sgrForeground, sgrForeground
		sgrSets[40+color], sgrSets[100+color] = sgrBackground, sgrBackground
	}
}

func (s *sgrStyle) apply(params string) {
	fields := strings.Split(params, ";")
	for len(fields) > 0 {
		size := sgrFieldCount(fields)
		number, _, _ := strings.Cut(fields[0], ":")
		code, _ := strconv.Atoi(number) // an empty parameter means 0, a full reset
		if code == 0 {
			*s = sgrStyle{}
		}
		for _, attribute := range sgrClears[code] {
			s[attribute] = ""
		}
		if attribute, ok := sgrSets[code]; ok {
			s[attribute] = strings.Join(fields[:size], ";")
		}
		fields = fields[size:]
	}
}

// sgrFieldCount returns how many fields the first parameter spans: a 256-color or true
// color one is followed by its kind and its value.
func sgrFieldCount(fields []string) int {
	if len(fields) == 1 || fields[0] != "38" && fields[0] != "48" && fields[0] != "58" {
		return 1
	}
	if fields[1] == "2" {
		return min(5, len(fields))
	}
	return min(3, len(fields))
}

func (s *sgrStyle) active() bool { return *s != sgrStyle{} }

// open returns the sequence that turns the style on.
func (s *sgrStyle) open() string {
	if !s.active() {
		return ""
	}
	var set []string
	for _, params := range s {
		if params != "" {
			set = append(set, params)
		}
	}
	return "\x1b[" + strings.Join(set, ";") + "m"
}

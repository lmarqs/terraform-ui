package ui

import (
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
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
// closes what it leaves open. Control characters, escape sequences other than styles and
// styles it cannot reopen or close are left out. A character wider than width is dropped,
// as truncateStyled does.
func WrapStyled(s string, width int) []string { return wrap(s, width, false) }

// wrap is WrapStyled, but with keepWide it gives a character wider than width a row of
// its own, which is then too wide.
func wrap(s string, width int, keepWide bool) []string {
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
				row = append(row, style.apply(params)...)
			}
			continue
		}
		if w > width && !keepWide {
			continue
		}
		if cells > 0 && cells+w > width {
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

// wrapMark ends a row that continues on the next. The text can hold the same character,
// so only the last one of such a row is the mark.
const wrapMark = "↵"

// WrapMarked is WrapStyled with a mark at the end of each row that continues, so that
// spaces there do not pass for the empty cells after a row. It drops no character: one
// that is wider than its row makes a row wider than width, which the caller has to check.
func WrapMarked(s string, width int) []string {
	rows := wrap(s, width, true)
	if len(rows) == 1 {
		return rows
	}
	rows = wrap(s, width-ansi.StringWidth(wrapMark), true)
	for i := range rows[:len(rows)-1] {
		rows[i] += wrapMark
	}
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

// apply updates the style and returns the sequence for the parameters it knows.
func (s *sgrStyle) apply(params string) string {
	var known []string
	for fields := strings.Split(params, ";"); len(fields) > 0; {
		code, parameter, size := nextSGR(fields)
		fields = fields[size:]
		attribute, sets := sgrSets[code]
		clears := sgrClears[code]
		if !sets && clears == nil && code != 0 {
			continue
		}
		if code == 0 {
			*s = sgrStyle{}
		}
		for _, cleared := range clears {
			s[cleared] = ""
		}
		if sets {
			s[attribute] = parameter
		}
		known = append(known, parameter)
	}
	if known == nil {
		return ""
	}
	return "\x1b[" + strings.Join(known, ";") + "m"
}

const sgrUnknown = -1

// nextSGR reads the first parameter of fields: its code, its text without leading zeros
// and how many fields it spans. A color spans several fields, unless it uses colons.
func nextSGR(fields []string) (code int, parameter string, size int) {
	if strings.Contains(fields[0], ":") {
		code, parameter = colonSGR(fields[0])
		return code, parameter, 1
	}
	code = sgrNumber(fields[0])
	if !isSGRColor(code) {
		return code, strconv.Itoa(code), 1
	}
	if len(fields) == 1 {
		return sgrUnknown, "", 1
	}
	size = 2 + sgrColorValues[sgrNumber(fields[1])]
	if size == 2 || size > len(fields) {
		return sgrUnknown, "", len(fields) // what the other fields mean is not known
	}
	numbers, ok := sgrNumbers(fields[:size])
	if !ok {
		return sgrUnknown, "", size
	}
	return code, strings.Join(numbers, ";"), size
}

// colonSGR reads a parameter whose values follow it after colons: a color or the shape
// of an underline.
func colonSGR(field string) (code int, parameter string) {
	parts := strings.Split(field, ":")
	if _, ok := sgrNumbers(parts); !ok {
		return sgrUnknown, ""
	}
	code = sgrNumber(parts[0])
	value := sgrNumber(parts[1])
	switch {
	case code == 4 && len(parts) == 2 && value == 0:
		return 24, "24"
	case code == 4 && len(parts) == 2 && value <= 5:
		return code, field
	case isSGRColor(code) && value == 5 && len(parts) == 3,
		isSGRColor(code) && value == 2 && (len(parts) == 5 || len(parts) == 6): // 6 with a color space
		values := parts[len(parts)-sgrColorValues[value]:]
		if slices.Contains(values, "") {
			return sgrUnknown, ""
		}
		return code, field
	}
	return sgrUnknown, ""
}

func isSGRColor(code int) bool { return code == 38 || code == 48 || code == 58 }

// sgrColorValues is how many values follow each kind of color: 256-color and true color.
var sgrColorValues = map[int]int{5: 1, 2: 3}

// sgrNumbers returns fields without leading zeros, or false if one is not a byte.
func sgrNumbers(fields []string) ([]string, bool) {
	numbers := make([]string, len(fields))
	for i, field := range fields {
		number := sgrNumber(field)
		if number < 0 || number > 255 {
			return nil, false
		}
		numbers[i] = strconv.Itoa(number)
	}
	return numbers, true
}

func sgrNumber(field string) int {
	if field == "" {
		return 0
	}
	number, err := strconv.Atoi(field)
	if err != nil {
		return sgrUnknown
	}
	return number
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

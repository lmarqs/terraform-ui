package ui

import (
	"fmt"
	"math/rand"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
)

var sgrPattern = regexp.MustCompile("\x1b\\[[0-9;:]*m")

// styledCell is a character with the style a terminal draws it in.
type styledCell struct{ text, style string }

// draw reads rows as a terminal does and returns their visible characters, with
// the style left open at the end. It knows bold, the red and blue colors, their
// resets, and the full reset.
func draw(t *testing.T, s string) (cells []styledCell, open string) {
	t.Helper()
	bold, color := "", ""
	for s != "" {
		if seq := sgrPattern.FindString(s); seq != "" && strings.HasPrefix(s, seq) {
			for _, param := range strings.Split(seq[2:len(seq)-1], ";") {
				switch param {
				case "", "0":
					bold, color = "", ""
				case "1":
					bold = "bold"
				case "22":
					bold = ""
				case "31", "34":
					color = param
				case "39":
					color = ""
				default:
					t.Fatalf("unknown style %q", seq)
				}
			}
			s = s[len(seq):]
			continue
		}
		cluster, rest, _, _ := uniseg.FirstGraphemeClusterInString(s, -1)
		cells = append(cells, styledCell{cluster, bold + color})
		s = rest
	}
	return cells, bold + color
}

func TestWrapStyled_GivenAnyText_ShouldFitTheWidthAndKeepEveryCharacterInItsStyle(t *testing.T) {
	alphabets := map[string][]string{
		"plain":  {"a", "b", " ", "é", "界", flag, family},
		"tabs":   {"a", "界", "\t"},
		"styled": {"a", "b", "界", flag, "\t", redOn, "\x1b[34m", "\x1b[1m", "\x1b[1;31m", "\x1b[22m", "\x1b[39m", "\x1b[m", styleReset},
	}
	for name, alphabet := range alphabets {
		t.Run(name, func(t *testing.T) {
			random := rand.New(rand.NewSource(1))
			for range 20000 {
				var text strings.Builder
				for range random.Intn(40) {
					text.WriteString(alphabet[random.Intn(len(alphabet))])
				}
				width := 2 + random.Intn(12)
				want, _ := draw(t, strings.ReplaceAll(text.String(), "\t", "    "))

				var got []styledCell
				for _, row := range WrapStyled(text.String(), width) {
					cells, open := draw(t, row)
					if w := ansi.StringWidth(row); w > width || strings.Contains(row, "\t") {
						t.Fatalf("WrapStyled(%q, %d) has the row %q, %d cells wide", text.String(), width, row, w)
					}
					if open != "" {
						t.Fatalf("WrapStyled(%q, %d) leaves a style open after %q", text.String(), width, row)
					}
					got = append(got, cells...)
				}

				if len(got) != len(want) || len(want) > 0 && !reflect.DeepEqual(got, want) {
					t.Fatalf("WrapStyled(%q, %d) draws\n%q\nwant\n%q", text.String(), width, got, want)
				}
			}
		})
	}
}

func TestWrapStyled_GivenAStyleAcrossABreak_ShouldReopenOnlyWhatIsActive(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"256 colors", "\x1b[38;5;212mab", "\x1b[38;5;212mb\x1b[0m"},
		{"true color background", "\x1b[48;2;1;2;3mab", "\x1b[48;2;1;2;3mb\x1b[0m"},
		{"colon parameters", "\x1b[38:5:212mab", "\x1b[38:5:212mb\x1b[0m"},
		{"a cut-off color", "\x1b[38;5mab", "b"},
		{"a cut-off color before another", "\x1b[38;5m\x1b[44mab", "\x1b[44mb\x1b[0m"},
		{"leading zeros", "\x1b[038;05;212mab", "\x1b[38;5;212mb\x1b[0m"},
		{"replaced colors", "\x1b[31m\x1b[92m\x1b[44m\x1b[103mab", "\x1b[92;103mb\x1b[0m"},
		{"attributes", "\x1b[2;3;4;7;9mab", "\x1b[2;3;4;7;9mb\x1b[0m"},
		{"attributes turned off", "\x1b[1;2;3;4m\x1b[22;23mab", "\x1b[4mb\x1b[0m"},
		{"an unknown parameter", "\x1b[1;999mab", "\x1b[1mb\x1b[0m"},
		{"a closed style", "\x1b[31ma\x1b[0mb", "b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := WrapStyled(tt.in, 1)
			if len(rows) != 2 || rows[1] != tt.want {
				t.Errorf("WrapStyled(%q, 1) = %q, want the second row %q", tt.in, rows, tt.want)
			}
		})
	}
}

func TestWrapStyled_ShouldForwardOnlyTheStylesItTracks(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"frame", "\x1b[51ma", "a"},
		{"unknown among known", "\x1b[1;51;31ma", "\x1b[1;31ma\x1b[0m"},
		{"leading zeros", "\x1b[038;5;212ma", "\x1b[38;5;212ma\x1b[0m"},
		{"empty color value", "\x1b[38;5;ma", "\x1b[38;5;0ma\x1b[0m"},
		{"color out of range", "\x1b[38;5;300;1ma", "\x1b[1ma\x1b[0m"},
		{"unknown kind of color", "\x1b[38;7;1ma", "a"},
		{"color without a kind", "\x1b[38ma", "a"},
		{"cut-off true color", "\x1b[48;2;1;2ma", "a"},
		{"subparameter in a semicolon color", "\x1b[38;5:1;2ma", "a"},
		{"colon color", "\x1b[38:2::1:2:3ma", "\x1b[38:2::1:2:3ma\x1b[0m"},
		{"true color without a color space", "\x1b[38:2:1:2:3ma", "\x1b[38:2:1:2:3ma\x1b[0m"},
		{"256-color with colons", "\x1b[38:5:212ma", "\x1b[38:5:212ma\x1b[0m"},
		{"colon 256-color with a value too many", "\x1b[38:5:1:2ma", "a"},
		{"colon true color with values too many", "\x1b[38:2:1:2:3:4:5ma", "a"},
		{"colon color with an empty palette value", "\x1b[38:5:ma", "a"},
		{"colon color with an empty color value", "\x1b[38:2::1::3ma", "a"},
		{"colon color with an empty value and no color space", "\x1b[48:2:1::3ma", "a"},
		{"cut-off colon color", "\x1b[38:5ma", "a"},
		{"unknown kind of colon color", "\x1b[38:7:1ma", "a"},
		{"colon color out of range", "\x1b[38:5:300ma", "a"},
		{"curly underline", "\x1b[4:3ma", "\x1b[4:3ma\x1b[0m"},
		{"underline turned off", "\x1b[4m\x1b[4:0ma", "\x1b[4m\x1b[24ma"},
		{"unknown underline", "\x1b[4:9ma", "a"},
		{"subparameter of a plain style", "\x1b[1:2ma", "a"},
		{"number too large", "\x1b[99999999999999999999ma", "a"},
		{"reset", "\x1b[1m\x1b[ma", "\x1b[1m\x1b[0ma"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := WrapStyled(tt.in, 5); len(got) != 1 || got[0] != tt.want {
				t.Errorf("WrapStyled(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestWrapStyled_GivenOtherControls_ShouldLeaveThemOut(t *testing.T) {
	for _, control := range []string{"\r", "\a", "\x00", "\x7f", "\x1b[2J", "\x1b[3A", "\x1b[?25l", "\x1b(B", "\x1b]0;title\a", "\x1b]8;;http://x\x1b\\", "\x9b2J", "\x1b[>4m"} {
		if got := WrapStyled("ab"+control+"cd", 3); !reflect.DeepEqual(got, []string{"abc", "d"}) {
			t.Errorf("WrapStyled with %q = %q, want only the text", control, got)
		}
	}
	if got := WrapStyled("a\x1bé", 9); !reflect.DeepEqual(got, []string{"aé"}) {
		t.Errorf("text after a broken escape sequence = %q, want it kept", got)
	}
}

func TestWrapStyled_GivenNothingToDraw_ShouldReturnOneEmptyRow(t *testing.T) {
	for _, in := range []string{"", "\r"} {
		if got := WrapStyled(in, 5); !reflect.DeepEqual(got, []string{""}) {
			t.Errorf("WrapStyled(%q) = %q, want one empty row", in, got)
		}
	}
}

func TestVisibleText_ShouldShowControlsWithoutLettingThemAct(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"tab", "a\tb", "a    b"},
		{"line endings", "a\r\nb\n", "a\nb\n"},
		{"carriage return", "ab\rc", "ab␍c"},
		{"escape sequence", "\x1b[2J", "␛[2J"},
		{"delete", "a\x7f", "a␡"},
		{"C1 control", "a\u009b2J", "a\ufffd2J"},
		{"invalid UTF-8", "a\x9b", "a\ufffd"},
		{"wide text", "界" + flag, "界" + flag},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := VisibleText(tt.in); got != tt.want {
				t.Errorf("VisibleText(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestContentPanel_GivenTabs_ShouldKeepRowsWithinTheWidth(t *testing.T) {
	panel := NewContentPanel()

	got := panel.Render(RenderParams{Rows: []string{"a\tb\tc"}, Width: 7, Height: 1, TotalItems: 1})

	if got != "a    b " {
		t.Errorf("Render = %q, want the tabs drawn as 4 spaces and cut at 7 cells", got)
	}
}

func allocatedBy(f func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// A row that copies anything from the later rows makes the cost grow with the
// square of the length: 16 times for 4 times the text.
func TestWrapStyled_WhenTheTextIsFourTimesLonger_ShouldAllocateAboutFourTimesMore(t *testing.T) {
	for name, unit := range map[string]string{
		"plain":         "aaaa",
		"tabs":          "a\t",
		"closed styles": redOn + "a" + styleReset,
		"open styles":   redOn + "a\x1b[1m",
		"controls":      "a\x07",
	} {
		t.Run(name, func(t *testing.T) {
			short, long := strings.Repeat(unit, 5_000), strings.Repeat(unit, 20_000)

			small := allocatedBy(func() { WrapStyled(short, 80) })
			large := allocatedBy(func() { WrapStyled(long, 80) })

			if large > 8*small {
				t.Errorf("allocated %d bytes for a text and %d for 4 times as much, want about 4 times", small, large)
			}
		})
	}
}

func BenchmarkWrapStyled(b *testing.B) {
	for name, unit := range map[string]string{"plain": "aa", "tabs": "a\t", "styled": redOn + "a" + styleReset} {
		b.Run(fmt.Sprintf("%s250KB", name), func(b *testing.B) {
			text := strings.Repeat(unit, 250_000/len(unit))
			for b.Loop() {
				WrapStyled(text, 96)
			}
		})
	}
}

func TestWrapMarked_ShouldMarkEachRowThatContinues(t *testing.T) {
	for _, tt := range []struct {
		name, in string
		want     []string
	}{
		{"a row that fits", "abcde", []string{"abcde"}},
		{"a longer one", "abcdefghi", []string{"abcd↵", "efgh↵", "i"}},
		{"a space before a wide character", "abc 界", []string{"abc ↵", "界"}},
		{"a free cell before a wide character", "abc界", []string{"abc界"}},
		{"a free cell where the row ends", "abc界d", []string{"abc↵", "界d"}},
		{"an empty row", "", []string{""}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := WrapMarked(tt.in, 5); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("WrapMarked(%q, 5) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestContentPanel_GivenMarkWraps_ShouldMarkTheRowsOfATextAndAList(t *testing.T) {
	const want = "abcd↵\nef"
	p := NewContentPanel()
	p.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW})
	p.MarkWraps = true
	if got, _, _ := p.RenderText([]string{"abcdef"}, 5, 3, 0); got != want {
		t.Errorf("RenderText = %q, want %q", got, want)
	}
	if got, _ := p.RenderWindow(RenderWindowParams{Rows: []string{"abcdef"}, Width: 5, Height: 3, Cursor: -1}); got != want {
		t.Errorf("RenderWindow = %q, want %q", got, want)
	}
}

func TestContentPanel_WhenMarkWrapsChanges_ShouldWrapAgain(t *testing.T) {
	p := NewContentPanel()
	p.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW})
	for _, step := range []struct {
		marked bool
		want   string
	}{{false, "abcde\nf"}, {true, "abcd↵\nef"}, {false, "abcde\nf"}} {
		p.MarkWraps = step.marked
		if got, _, _ := p.RenderText([]string{"abcdef"}, 5, 3, 0); got != step.want {
			t.Errorf("MarkWraps = %t: RenderText = %q, want %q", step.marked, got, step.want)
		}
	}
}

func TestWrapMarked_GivenTextThatHoldsTheMark_ShouldStillEndEachRowThatContinuesInOne(t *testing.T) {
	if got, want := WrapMarked("abc↵def", 5), []string{"abc↵↵", "def"}; !reflect.DeepEqual(got, want) {
		t.Errorf("WrapMarked = %q, want %q", got, want)
	}
}

func TestWrapMarked_GivenACharacterWiderThanTheRow_ShouldKeepItOnARowOfItsOwn(t *testing.T) {
	wide := "\u0915\u093e\u093e\u093e\u093e\u093e"
	if got, want := WrapMarked("ab"+wide+"cd", 5), []string{"ab↵", wide + "↵", "cd"}; !reflect.DeepEqual(got, want) {
		t.Errorf("WrapMarked = %q, want %q", got, want)
	}
	if got, want := WrapMarked(wide, 5), []string{wide}; !reflect.DeepEqual(got, want) {
		t.Errorf("WrapMarked = %q, want %q", got, want)
	}
}

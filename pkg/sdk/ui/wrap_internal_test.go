package ui

import (
	"fmt"
	"math/rand"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// wrapByTruncating is the definition of WrapStyled's output: cut a line off the
// front until the rest fits. It copies the rest for every line.
func wrapByTruncating(s string, width int) []string {
	if ansi.StringWidth(s) <= width {
		return []string{s}
	}
	var result []string
	for ansi.StringWidth(s) > width {
		prefix := ansi.Truncate(s, width, "")
		cut := ansi.StringWidth(prefix)
		if cut == 0 {
			s = truncateLeft(s, 1)
			continue
		}
		result = append(result, prefix)
		s = truncateLeft(s, cut)
	}
	if ansi.StringWidth(s) > 0 {
		result = append(result, s)
	}
	return result
}

func TestWrapStyled_GivenAnyText_ShouldMatchCuttingLinesOffTheFront(t *testing.T) {
	alphabets := map[string][]string{
		"plain":     {"a", "b", " ", "é", "界", flag, family, accentedA, "\u200b"},
		"styled":    {"a", "b", " ", "界", flag, accentedA, redOn, styleReset, "\x1b[1;38;5;212m"},
		"controls":  {"a", "b", "界", "\t", "\r", "\x7f", "\x00", redOn, styleReset},
		"malformed": {"a", "5", "界", "\x1b", "\x1b[", "\x1b[?25l", "\x1b(B", "\x1b]8;;http://x\x07", "\x1b\\", "\xff", "\u0301", "m", ";"},
	}
	for name, alphabet := range alphabets {
		t.Run(name, func(t *testing.T) {
			random := rand.New(rand.NewSource(1))
			for range 20000 {
				var text strings.Builder
				for range random.Intn(30) {
					text.WriteString(alphabet[random.Intn(len(alphabet))])
				}
				width := 1 + random.Intn(12)
				want := wrapByTruncating(text.String(), width)
				if got := WrapStyled(text.String(), width); !reflect.DeepEqual(got, want) {
					t.Fatalf("WrapStyled(%q, %d) =\n%q\nwant\n%q", text.String(), width, got, want)
				}
			}
		})
	}
}

func allocatedBy(f func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// Copying the rest of the text for every line made the cost grow with the
// square of the length: 16 times for 4 times the text.
func TestWrapStyled_WhenTheTextIsFourTimesLonger_ShouldAllocateAboutFourTimesMore(t *testing.T) {
	for name, style := range map[string]string{"plain": "%s", "styled": redOn + "%s" + styleReset} {
		t.Run(name, func(t *testing.T) {
			text := func(size int) string { return fmt.Sprintf(style, strings.Repeat("a", size)) }
			short, long := text(10_000), text(40_000)

			small := allocatedBy(func() { WrapStyled(short, 80) })
			large := allocatedBy(func() { WrapStyled(long, 80) })

			if large > 8*small {
				t.Errorf("allocated %d bytes for 10 KB and %d for 40 KB, want about 4 times", small, large)
			}
		})
	}
}

func BenchmarkWrapStyled(b *testing.B) {
	for _, size := range []int{25_000, 250_000} {
		b.Run(fmt.Sprintf("%dKB", size/1000), func(b *testing.B) {
			text := strings.Repeat("a", size)
			for b.Loop() {
				WrapStyled(text, 96)
			}
		})
	}
}

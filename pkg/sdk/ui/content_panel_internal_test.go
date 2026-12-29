package ui

import (
	"reflect"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestScrollLeft_GivenNonPositiveN_ShouldReturnOriginal(t *testing.T) {
	tests := []struct {
		name string
		n    int
	}{
		{"ShouldReturnOriginalWhenNIsZero", 0},
		{"ShouldReturnOriginalWhenNIsNegative", -5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := scrollLeft("hello", tt.n)
			if result != "hello" {
				t.Errorf("expected original string, got %q", result)
			}
		})
	}
}

func TestTruncateLeft_GivenNonPositiveN_ShouldReturnOriginal(t *testing.T) {
	tests := []struct {
		name string
		n    int
	}{
		{"ShouldReturnOriginalWhenNIsZero", 0},
		{"ShouldReturnOriginalWhenNIsNegative", -3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := truncateLeft("hello", tt.n)
			if result != "hello" {
				t.Errorf("expected original string, got %q", result)
			}
		})
	}
}

func TestTruncateLeft_GivenNExceedingWidth_ShouldReturnEmpty(t *testing.T) {
	result := truncateLeft("abc", 10)
	if result != "" {
		t.Errorf("expected empty string when n >= totalWidth, got %q", result)
	}
}

func TestWrapStyled_GivenWidthNarrowerThanAWideCharacter_ShouldDropItAndTerminate(t *testing.T) {
	got := WrapStyled("界a", 1)
	if len(got) != 1 || got[0] != "a" {
		t.Errorf("WrapStyled = %q, want [\"a\"]", got)
	}
}

func TestScrollLeft_GivenNAtOrBeyondTheWidth_ShouldReturnEmpty(t *testing.T) {
	if result := scrollLeft("ab", 10); result != "" {
		t.Errorf("expected empty string when n >= width, got %q", result)
	}
}

const (
	flag       = "\U0001F1E7\U0001F1F7"
	family     = "\U0001F468\u200D\U0001F469\u200D\U0001F467"
	accentedA  = "a\u0301"
	redOn      = "\x1b[31m"
	styleReset = "\x1b[0m"
)

func TestWrapStyled_GivenMultiCodePointGrapheme_ShouldKeepItWholeAndNotRepeatFragments(t *testing.T) {
	tests := []struct {
		name  string
		in    string
		width int
		want  []string
	}{
		{"ShouldKeepRegionalIndicatorPairWhole", flag + "X", 2, []string{flag, "X"}},
		{"ShouldKeepZWJSequenceWhole", family + "X", 2, []string{family, "X"}},
		{"ShouldKeepCombiningMarkWithItsBase", accentedA + "b", 1, []string{accentedA, "b"}},
		{"ShouldKeepGraphemeWholeInStyledString", redOn + flag + "X" + styleReset, 2, []string{redOn + flag + styleReset, redOn + "X" + styleReset}},
		{"ShouldKeepCombiningMarkWithItsBaseInStyledString", redOn + accentedA + "b" + styleReset, 1, []string{redOn + accentedA + styleReset, redOn + "b" + styleReset}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := WrapStyled(tt.in, tt.width)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("WrapStyled(%q, %d) = %q, want %q", tt.in, tt.width, got, tt.want)
			}
		})
	}
}

func TestScrollLeft_GivenMultiCodePointGrapheme_ShouldRemoveItWhole(t *testing.T) {
	tests := []struct {
		name string
		in   string
		n    int
		want string
	}{
		{"ShouldRemoveRegionalIndicatorPair", flag + "X", 2, "X"},
		{"ShouldRemoveZWJSequence", family + "X", 2, "X"},
		{"ShouldRemoveCombiningMarkWithItsBase", accentedA + "b", 1, "b"},
		{"ShouldRemoveGraphemeWholeWhenTheCutFallsInsideIt", flag + "X", 1, "X"},
		{"ShouldRemoveGraphemeWholeInStyledString", redOn + flag + "X" + styleReset, 2, "X" + styleReset},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scrollLeft(tt.in, tt.n)
			if got != tt.want {
				t.Errorf("scrollLeft(%q, %d) = %q, want %q", tt.in, tt.n, got, tt.want)
			}
		})
	}
}

func TestContentPanel_HandleKey_ShouldPanOnlyWhileItDoesNotWrap(t *testing.T) {
	left, right, wrap := tea.KeyLeft, tea.KeyRight, tea.KeyCtrlW
	tests := []struct {
		name string
		keys []tea.KeyType
		want int
		wrap bool
	}{
		{"right", []tea.KeyType{right}, 10, false},
		{"left goes back", []tea.KeyType{right, right, left}, 10, false},
		{"left stops at the start", []tea.KeyType{left}, 0, false},
		{"wrapping resets the pan", []tea.KeyType{right, wrap}, 0, true},
		{"right does nothing while wrapped", []tea.KeyType{wrap, right}, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			panel := NewContentPanel()
			for _, key := range tt.keys {
				panel.HandleKey(tea.KeyMsg{Type: key})
			}
			if panel.hScroll != tt.want || panel.WrapMode() != tt.wrap {
				t.Errorf("hScroll = %d, WrapMode() = %t; want %d, %t", panel.hScroll, panel.WrapMode(), tt.want, tt.wrap)
			}
		})
	}
}

func TestContentPanel_ResetScroll_ShouldResetThePan(t *testing.T) {
	panel := NewContentPanel()
	panel.HandleKey(tea.KeyMsg{Type: tea.KeyRight})

	panel.ResetScroll()

	if panel.hScroll != 0 {
		t.Errorf("hScroll = %d, want 0", panel.hScroll)
	}
}

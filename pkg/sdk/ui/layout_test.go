package ui_test

import (
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

func TestHeightBudget(t *testing.T) {
	tests := []struct {
		name       string
		total      int
		deductions []int
		want       int
	}{
		{"no deductions", 40, nil, 40},
		{"single deduction", 40, []int{5}, 35},
		{"multiple deductions", 40, []int{2, 3, 2}, 33},
		{"clamps to floor", 10, []int{5, 4, 3}, 3},
		{"exactly at floor", 10, []int{7}, 3},
		{"below floor clamps up", 5, []int{10}, 3},
		{"zero total", 0, nil, 0},
		{"floor takes from what is under the list", 2, []int{2}, 2},
		{"floor never passes the total", 1, []int{5}, 1},
		{"negative total", -1, nil, 0},
		{"floor of three over what is under the list", 4, []int{2}, 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ui.HeightBudget(tt.total, tt.deductions...)
			if got != tt.want {
				t.Errorf("HeightBudget(%d, %v) = %d, want %d", tt.total, tt.deductions, got, tt.want)
			}
		})
	}
}

func TestClipHeight(t *testing.T) {
	for _, tc := range []struct {
		height int
		want   string
	}{
		{-1, ""},
		{0, ""},
		{2, "a\nb"},
		{3, "a\nb\nc"},
		{9, "a\nb\nc"},
	} {
		if got := ui.ClipHeight("a\nb\nc", tc.height); got != tc.want {
			t.Errorf("ClipHeight(%d) = %q, want %q", tc.height, got, tc.want)
		}
	}
}

func TestFitLine(t *testing.T) {
	tests := []struct {
		name                string
		before, text, after string
		width               int
		want                string
	}{
		{"fits", "/ ", "abc", "█", 6, "/ abc█"},
		{"keeps the end of the text", "/ ", "abcdef", "█", 6, "/ …ef█"},
		{"wide characters", "", "界界界", "", 5, "…界界"},
		{"no room for the text", "ᗊ: ", "abcdef", " [pinned]", 6, "ᗊ: … ["},
		{"no width", "/ ", "abc", "█", 0, ""},
		{"negative width", "/ ", "abc", "█", -3, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ui.FitLine(tt.before, tt.text, tt.after, tt.width); got != tt.want {
				t.Errorf("FitLine = %q, want %q", got, tt.want)
			}
		})
	}
}

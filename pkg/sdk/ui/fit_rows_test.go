package ui

import (
	"slices"
	"testing"
)

func TestFitRows_GivenHeight_ShouldElideTheRowsThatDoNotFit(t *testing.T) {
	tests := []struct {
		name   string
		rows   []string
		height int
		want   []string
	}{
		{"fits", []string{"a", "b", "c", "d"}, 4, []string{"a", "b", "c", "d"}},
		{"room to spare", []string{"a", "b"}, 10, []string{"a", "b"}},
		{"one too many", []string{"a", "b", "c", "d", "e"}, 4, []string{"a", "b", "…", "e"}},
		{"much too many", []string{"a", "b", "c", "d", "e", "f", "g", "h"}, 3, []string{"a", "…", "h"}},
		{"height 2", []string{"a", "b", "c", "d"}, 2, []string{"a", "…", "d"}},
		{"height 1", []string{"a", "b", "c", "d"}, 1, []string{"a", "…", "d"}},
		{"height 0", []string{"a", "b", "c", "d"}, 0, []string{"a", "…", "d"}},
		{"negative height", []string{"a", "b", "c", "d"}, -2, []string{"a", "…", "d"}},
		{"short enough for the minimum", []string{"a", "b", "c"}, 1, []string{"a", "b", "c"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := slices.Clone(tt.rows)

			got := FitRows(rows, tt.height)

			if !slices.Equal(got, tt.want) {
				t.Errorf("FitRows(%q, %d) = %q, want %q", tt.rows, tt.height, got, tt.want)
			}
			if !slices.Equal(rows, tt.rows) {
				t.Errorf("FitRows modified its argument: %q, want %q", rows, tt.rows)
			}
		})
	}
}

package ui_test

import (
	"fmt"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

func typed(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

func TestMoveFor_GivenKey_ShouldMapOnlyMovementKeys(t *testing.T) {
	tests := []struct {
		name string
		key  tea.KeyMsg
		want ui.Move
	}{
		{"k", typed("k"), ui.MoveUp},
		{"up", tea.KeyMsg{Type: tea.KeyUp}, ui.MoveUp},
		{"j", typed("j"), ui.MoveDown},
		{"down", tea.KeyMsg{Type: tea.KeyDown}, ui.MoveDown},
		{"pgup", tea.KeyMsg{Type: tea.KeyPgUp}, ui.MovePageUp},
		{"pgdown", tea.KeyMsg{Type: tea.KeyPgDown}, ui.MovePageDown},
		{"g", typed("g"), ui.MoveStart},
		{"home", tea.KeyMsg{Type: tea.KeyHome}, ui.MoveStart},
		{"G", typed("G"), ui.MoveEnd},
		{"end", tea.KeyMsg{Type: tea.KeyEnd}, ui.MoveEnd},
		{"another letter", typed("x"), ui.MoveNone},
		{"another special key", tea.KeyMsg{Type: tea.KeyEnter}, ui.MoveNone},
		{"alt+j", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j"), Alt: true}, ui.MoveNone},
		{"alt+down", tea.KeyMsg{Type: tea.KeyDown, Alt: true}, ui.MoveNone},
		{"pasted G", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("G"), Paste: true}, ui.MoveNone},
		{"pasted pgdown", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("pgdown"), Paste: true}, ui.MoveNone},
		{"runes spelling pgdown", typed("pgdown"), ui.MoveNone},
		{"runes spelling up", typed("up"), ui.MoveNone},
		{"repeated j in one event", typed("jj"), ui.MoveNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ui.MoveFor(tt.key); got != tt.want {
				t.Errorf("MoveFor(%q) = %d, want %d", tt.key, got, tt.want)
			}
		})
	}
}

func TestMove_GivenPosition_ShouldStayInRange(t *testing.T) {
	for _, count := range []int{0, 1, 5, 100} {
		last := max(0, count-1)
		for _, page := range []int{-1, 0, 10} {
			rows := max(1, page)
			for _, pos := range []int{0, count / 2, last} {
				tests := []struct {
					name string
					move ui.Move
					want int
				}{
					{"none", ui.MoveNone, pos},
					{"up", ui.MoveUp, max(0, pos-1)},
					{"down", ui.MoveDown, min(last, pos+1)},
					{"page up", ui.MovePageUp, max(0, pos-rows)},
					{"page down", ui.MovePageDown, min(last, pos+rows)},
					{"start", ui.MoveStart, 0},
					{"end", ui.MoveEnd, last},
				}
				for _, tt := range tests {
					t.Run(fmt.Sprintf("%s from %d of %d by %d", tt.name, pos, count, page), func(t *testing.T) {
						if got := tt.move.Apply(pos, count, page); got != tt.want {
							t.Errorf("Apply = %d, want %d", got, tt.want)
						}
					})
				}
			}
		}
	}
}

func TestMove_GivenNoMoveAndPositionOutOfRange_ShouldClampIt(t *testing.T) {
	for pos, want := range map[int]int{-3: 0, 9: 4} {
		if got := ui.MoveNone.Apply(pos, 5, 10); got != want {
			t.Errorf("Apply(%d, 5, 10) = %d, want %d", pos, got, want)
		}
	}
}

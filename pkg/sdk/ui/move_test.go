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

func TestMove_ApplyBlocks_GivenSingleRowBlocks_ShouldMatchApply(t *testing.T) {
	const count = 12
	blocks := make([]ui.Block, count)
	for i := range blocks {
		blocks[i] = ui.Block{Start: i, End: i + 1}
	}
	for move := ui.MoveNone; move <= ui.MoveEnd; move++ {
		for _, page := range []int{-1, 0, 1, 5, 50} {
			for pos := range count {
				got, want := move.ApplyBlocks(pos, count, blocks, page), move.Apply(pos, count, page)
				if got != want {
					t.Errorf("move %d from %d by %d: ApplyBlocks = %d, Apply = %d", move, pos, page, got, want)
				}
			}
		}
	}
}

func TestMove_ApplyBlocks_GivenBlocksOfSeveralRows_ShouldPassNoItemUnseen(t *testing.T) {
	threeRows := []ui.Block{{0, 3}, {3, 6}, {6, 9}, {9, 12}, {12, 15}}
	headings := []ui.Block{{1, 2}, {2, 3}, {5, 6}, {6, 7}, {9, 10}}
	tall := []ui.Block{{0, 1}, {1, 21}, {21, 22}, {22, 23}}
	tests := []struct {
		name   string
		move   ui.Move
		pos    int
		blocks []ui.Block
		page   int
		want   int
	}{
		{"down by the items that fit", ui.MovePageDown, 0, threeRows, 7, 2},
		{"up by the items that fit", ui.MovePageUp, 4, threeRows, 7, 2},
		{"down stops at the last item", ui.MovePageDown, 3, threeRows, 100, 4},
		{"down from the last item", ui.MovePageDown, 4, threeRows, 7, 4},
		{"up stops at the first item", ui.MovePageUp, 1, threeRows, 100, 0},
		{"up from the first item", ui.MovePageUp, 0, threeRows, 7, 0},
		{"down counts the rows of a heading", ui.MovePageDown, 0, headings, 4, 2},
		{"up counts the rows of a heading", ui.MovePageUp, 4, headings, 4, 2},
		{"down onto a block taller than the page", ui.MovePageDown, 0, tall, 5, 1},
		{"down from a block taller than the page", ui.MovePageDown, 1, tall, 1, 2},
		{"up onto a block taller than the page", ui.MovePageUp, 2, tall, 5, 1},
		{"a page below 1 moves by one", ui.MovePageDown, 0, threeRows, 0, 1},
		{"a line moves by one item", ui.MoveDown, 0, threeRows, 7, 1},
		{"end goes to the last item", ui.MoveEnd, 0, threeRows, 7, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.move.ApplyBlocks(tt.pos, len(tt.blocks), tt.blocks, tt.page); got != tt.want {
				t.Errorf("ApplyBlocks = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestMove_ApplyBlocks_GivenBlocksThatDoNotMatch_ShouldFallBackToApply(t *testing.T) {
	blocks := []ui.Block{{0, 3}, {3, 6}, {6, 9}}
	tests := []struct {
		name       string
		pos, count int
		blocks     []ui.Block
		want       int
	}{
		{"no items", 0, 0, nil, 0},
		{"list grew since the blocks", 0, 10, blocks, 4},
		{"list shrank since the blocks", 0, 2, blocks, 1},
		{"position past the end", 7, 3, blocks, 2},
		{"position before the start", -1, 3, blocks, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ui.MovePageDown.ApplyBlocks(tt.pos, tt.count, tt.blocks, 4); got != tt.want {
				t.Errorf("ApplyBlocks = %d, want %d", got, tt.want)
			}
		})
	}
}

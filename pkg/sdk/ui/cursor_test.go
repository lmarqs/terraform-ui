package ui

import "testing"

func TestCursor_MoveUpDown(t *testing.T) {
	c := NewCursor()
	c.SetCount(5)

	if c.Pos() != 0 {
		t.Fatalf("initial Pos() = %d, want 0", c.Pos())
	}

	c.Move(MoveDown, 1)
	if c.Pos() != 1 {
		t.Errorf("after MoveDown: Pos() = %d, want 1", c.Pos())
	}

	c.Move(MoveDown, 1)
	c.Move(MoveDown, 1)
	c.Move(MoveDown, 1) // pos = 4
	c.Move(MoveDown, 1) // should clamp at 4
	if c.Pos() != 4 {
		t.Errorf("after clamp: Pos() = %d, want 4", c.Pos())
	}

	c.Move(MoveUp, 1)
	if c.Pos() != 3 {
		t.Errorf("after MoveUp: Pos() = %d, want 3", c.Pos())
	}

	c.Move(MoveStart, 1)
	if c.Pos() != 0 {
		t.Errorf("after MoveStart: Pos() = %d, want 0", c.Pos())
	}
	c.Move(MoveUp, 1) // should clamp at 0
	if c.Pos() != 0 {
		t.Errorf("after clamp at 0: Pos() = %d, want 0", c.Pos())
	}

	c.Move(MoveEnd, 1)
	if c.Pos() != 4 {
		t.Errorf("after MoveEnd: Pos() = %d, want 4", c.Pos())
	}
}

func TestCursor_SetCount_Clamps(t *testing.T) {
	c := NewCursor()
	c.SetCount(10)
	c.Move(MoveEnd, 1) // pos = 9

	c.SetCount(5) // pos should clamp to 4
	if c.Pos() != 4 {
		t.Errorf("after shrink: Pos() = %d, want 4", c.Pos())
	}

	c.SetCount(0) // pos should be 0
	if c.Pos() != 0 {
		t.Errorf("after SetCount(0): Pos() = %d, want 0", c.Pos())
	}
}

func TestCursor_ZeroCount(t *testing.T) {
	c := NewCursor()

	// Operations on zero-count cursor should not panic
	c.Move(MoveDown, 1)
	c.Move(MoveUp, 1)
	c.Move(MoveEnd, 1)
	c.Move(MoveStart, 1)

	if c.Pos() != 0 {
		t.Errorf("Pos() on zero-count = %d, want 0", c.Pos())
	}
}

func TestCursor_Move_WhenPaging_ShouldStopAtTheEnds(t *testing.T) {
	tests := []struct {
		name  string
		count int
		moves []Move
		want  int
	}{
		{"a page down", 20, []Move{MovePageDown}, 8},
		{"past the last row", 10, []Move{MovePageDown, MovePageDown}, 9},
		{"past the first row", 10, []Move{MovePageDown, MovePageUp, MovePageUp}, 0},
		{"no rows", 0, []Move{MovePageDown, MoveEnd}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := NewCursor()
			c.SetCount(tt.count)
			for _, m := range tt.moves {
				c.Move(m, 8)
			}
			if c.Pos() != tt.want {
				t.Errorf("Pos() = %d, want %d", c.Pos(), tt.want)
			}
		})
	}
}

func TestCursor_MoveTo_ShouldStayWithinTheItems(t *testing.T) {
	for pos, want := range map[int]int{-1: 0, 0: 0, 2: 2, 9: 4} {
		c := NewCursor()
		c.SetCount(5)
		c.MoveTo(pos)
		if c.Pos() != want {
			t.Errorf("MoveTo(%d) is at %d, want %d", pos, c.Pos(), want)
		}
	}
}

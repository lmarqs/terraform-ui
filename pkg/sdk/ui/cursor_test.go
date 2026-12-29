package ui

import "testing"

func TestCursor_SetCount_Clamps(t *testing.T) {
	c := NewCursor()
	c.SetCount(10)
	c.MoveTo(9)

	c.SetCount(5) // pos should clamp to 4
	if c.Pos() != 4 {
		t.Errorf("after shrink: Pos() = %d, want 4", c.Pos())
	}

	c.SetCount(0) // pos should be 0
	if c.Pos() != 0 {
		t.Errorf("after SetCount(0): Pos() = %d, want 0", c.Pos())
	}
}

func TestCursor_MoveTo_GivenNoItems_ShouldStayAtZero(t *testing.T) {
	c := NewCursor()
	c.MoveTo(3)
	if c.Pos() != 0 {
		t.Errorf("Pos() = %d, want 0", c.Pos())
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

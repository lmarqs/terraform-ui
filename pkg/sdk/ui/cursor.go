package ui

// Cursor manages index-based selection with bounds checking.
type Cursor struct {
	pos   int
	count int
}

// NewCursor creates a cursor at position 0 with no items.
func NewCursor() *Cursor {
	return &Cursor{}
}

// SetCount updates the total item count and clamps position if needed.
func (c *Cursor) SetCount(n int) {
	c.count = n
	c.clamp()
}

// Pos returns the current cursor position.
func (c *Cursor) Pos() int {
	return c.pos
}

// Move moves the cursor within the items; page is how many rows a page takes.
func (c *Cursor) Move(m Move, page int) {
	c.pos = m.Apply(c.pos, c.count, page)
}

// MoveTo puts the cursor on the item at pos, or on the nearest one.
func (c *Cursor) MoveTo(pos int) { c.pos = MoveNone.Apply(pos, c.count, 1) }

func (c *Cursor) clamp() {
	if c.count == 0 {
		c.pos = 0
		return
	}
	if c.pos >= c.count {
		c.pos = c.count - 1
	}
}

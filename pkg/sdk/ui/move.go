package ui

import tea "github.com/charmbracelet/bubbletea"

// Move is a vertical movement of a cursor or a scroll position.
type Move int

const (
	MoveNone Move = iota
	MoveUp
	MoveDown
	MovePageUp
	MovePageDown
	MoveStart
	MoveEnd
)

// MoveFor returns the movement key asks for, or MoveNone. Pasted text and an Alt
// combination never move.
func MoveFor(key tea.KeyMsg) Move {
	if key.Alt || key.Paste {
		return MoveNone
	}
	// Not key.String(): typed runes that spell "pgdown" would read as the key.
	switch key.Type {
	case tea.KeyUp:
		return MoveUp
	case tea.KeyDown:
		return MoveDown
	case tea.KeyPgUp:
		return MovePageUp
	case tea.KeyPgDown:
		return MovePageDown
	case tea.KeyHome:
		return MoveStart
	case tea.KeyEnd:
		return MoveEnd
	case tea.KeyRunes:
		return moveForRunes(string(key.Runes))
	}
	return MoveNone
}

func moveForRunes(typed string) Move {
	switch typed {
	case "k":
		return MoveUp
	case "j":
		return MoveDown
	case "g":
		return MoveStart
	case "G":
		return MoveEnd
	}
	return MoveNone
}

// Apply returns the position m leads to from pos in a list of count rows, always within
// the list, or 0 when it is empty. page is how many rows a page takes, at least 1.
func (m Move) Apply(pos, count, page int) int {
	page = max(1, page)
	switch m {
	case MoveUp:
		pos--
	case MoveDown:
		pos++
	case MovePageUp:
		pos -= page
	case MovePageDown:
		pos += page
	case MoveStart:
		pos = 0
	case MoveEnd:
		pos = count - 1
	}
	return max(0, min(pos, count-1))
}

// Block is the rows [Start, End) one item of a list takes.
type Block struct{ Start, End int }

// ApplyBlocks is Apply for a list whose items take several rows: a page counts rows, so it
// passes no item unseen, and moves by at least one item. blocks holds the rows of every
// item as last drawn; when they no longer match the list, a page counts items.
func (m Move) ApplyBlocks(pos, count int, blocks []Block, page int) int {
	if len(blocks) != count || pos < 0 || pos >= count {
		return m.Apply(pos, count, page)
	}
	page = max(1, page)
	switch m {
	case MovePageDown:
		next := pos + 1
		for next+1 < count && blocks[next+1].End <= blocks[pos].End+page {
			next++
		}
		return min(next, count-1)
	case MovePageUp:
		next := pos - 1
		for next-1 >= 0 && blocks[next-1].Start >= blocks[pos].Start-page {
			next--
		}
		return max(next, 0)
	default:
		return m.Apply(pos, count, page)
	}
}

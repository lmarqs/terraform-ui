package macro

import tea "github.com/charmbracelet/bubbletea"

// KeyToString returns the tape's name of a key that is not a character, or "".
func KeyToString(msg tea.KeyMsg) string {
	switch msg.Type {
	case tea.KeyEnter:
		return "enter"
	case tea.KeyEsc:
		return "esc"
	case tea.KeyTab:
		return "tab"
	case tea.KeyBackspace:
		return "backspace"
	case tea.KeyUp:
		return "up"
	case tea.KeyDown:
		return "down"
	case tea.KeyLeft:
		return "left"
	case tea.KeyRight:
		return "right"
	case tea.KeyPgUp:
		return "pgup"
	case tea.KeyPgDown:
		return "pgdown"
	case tea.KeyHome:
		return "home"
	case tea.KeyEnd:
		return "end"
	case tea.KeySpace:
		return "space"
	case tea.KeyCtrlC:
		return "ctrl+c"
	case tea.KeyCtrlR:
		return "ctrl+r"
	case tea.KeyCtrlW:
		return "ctrl+w"
	case tea.KeyCtrlT:
		return "ctrl+t"
	case tea.KeyCtrlS:
		return "ctrl+s"
	}
	return ""
}

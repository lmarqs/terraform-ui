package frames

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// FilterOpts configures a FilterFrame.
type FilterOpts struct {
	// OnFilter is called on each keystroke with the current query.
	OnFilter func(query string)
	// OnSelect is called when the user presses enter to confirm selection.
	OnSelect func() tea.Cmd
	// OnNavigate is called with +1 (down) or -1 (up) for cursor movement.
	OnNavigate func(dir int)
	// OnPin is called when space is pressed. If nil, space is treated as text input.
	OnPin func() tea.Cmd
	// OnToggle is called when ctrl+t is pressed (e.g., toggle tree/flat mode).
	OnToggle func()
	// OnKey is called for every single keypress, a typed character included, before
	// the frame handles it. True means handled: a character does not reach the query.
	// A paste, or several runes in one event, goes to the query without it.
	OnKey func(msg tea.KeyMsg) bool
	// Accepts, when set, replaces the characters the query takes. A typed space
	// follows OnPin instead.
	Accepts func(r rune) bool
	// Hints, when set, replaces the frame's default hints.
	Hints func() []sdk.KeyHint
}

// FilterFrame provides fzf-style live filtering. It consumes all
// printable key input — keys like "i", "d", "e" that are normally
// keybindings are treated as text input while this frame is active.
type FilterFrame struct {
	Query      string
	onFilter   func(query string)
	onSelect   func() tea.Cmd
	onNavigate func(dir int)
	onPin      func() tea.Cmd
	onToggle   func()
	onKey      func(msg tea.KeyMsg) bool
	accepts    func(r rune) bool
	hints      func() []sdk.KeyHint
}

// NewFilterFrame creates a filter frame with the given callbacks.
func NewFilterFrame(opts FilterOpts) *FilterFrame {
	accepts := opts.Accepts
	if accepts == nil {
		accepts = isFilterChar
	}
	return &FilterFrame{
		onFilter:   opts.OnFilter,
		onSelect:   opts.OnSelect,
		onNavigate: opts.OnNavigate,
		onPin:      opts.OnPin,
		onToggle:   opts.OnToggle,
		onKey:      opts.OnKey,
		accepts:    accepts,
		hints:      opts.Hints,
	}
}

func (f *FilterFrame) ID() string { return "filter" }

func (f *FilterFrame) Update(msg tea.Msg) (sdk.Frame, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return f, nil
	}

	if IsTextInput(keyMsg) {
		f.appendText(keyMsg.Runes)
		return f, nil
	}
	if f.onKey != nil && f.onKey(keyMsg) {
		return f, nil
	}

	switch keyMsg.String() {
	case "esc":
		return nil, nil
	case "ctrl+t":
		if f.onToggle != nil {
			f.onToggle()
		}
		return f, nil
	case "enter":
		if f.onSelect != nil {
			return f, f.onSelect()
		}
		return f, nil
	case "down":
		if f.onNavigate != nil {
			f.onNavigate(1)
		}
		return f, nil
	case "up":
		if f.onNavigate != nil {
			f.onNavigate(-1)
		}
		return f, nil
	case " ":
		if f.onPin != nil {
			return f, f.onPin()
		}
		f.Query += " "
		if f.onFilter != nil {
			f.onFilter(f.Query)
		}
		return f, nil
	case "backspace", "ctrl+h", "delete":
		if len(f.Query) > 0 {
			f.Query = f.Query[:len(f.Query)-1]
			if f.onFilter != nil {
				f.onFilter(f.Query)
			}
		}
		return f, nil
	default:
		key := keyMsg.String()
		if len(key) == 1 && f.accepts(rune(key[0])) {
			f.Query += key
			if f.onFilter != nil {
				f.onFilter(f.Query)
			}
		}
		return f, nil
	}
}

// Accepts reports whether the query takes r from pasted text.
func (f *FilterFrame) Accepts(r rune) bool { return f.accepts(r) }

// IsTextInput reports whether msg is text rather than a keypress: a paste, or several runes that arrived as one event.
func IsTextInput(msg tea.KeyMsg) bool {
	return msg.Type == tea.KeyRunes && !msg.Alt && (msg.Paste || len(msg.Runes) > 1)
}

// appendText adds the allowed runes to the query and applies it once, so
// pasted text can never run a shortcut.
func (f *FilterFrame) appendText(runes []rune) {
	var kept []rune
	for _, r := range runes {
		if f.Accepts(r) {
			kept = append(kept, r)
		}
	}
	if len(kept) == 0 {
		return
	}
	f.Query += string(kept)
	if f.onFilter != nil {
		f.onFilter(f.Query)
	}
}

func isFilterChar(c rune) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9') || c == '_' || c == '-' || c == '.' ||
		c == '+' || c == '~' || c == '/' || // action symbols, so "-/+" can be typed
		c == ':' || c == '@' // in values to search for, such as an ARN or an email address
}

func (f *FilterFrame) View(width, height int) string {
	return fmt.Sprintf("/ %s█", f.Query)
}

func (f *FilterFrame) Hints() []sdk.KeyHint {
	if f.hints != nil {
		return f.hints()
	}
	return (sdk.HintSetSelect | sdk.HintSetCancel).Hints()
}

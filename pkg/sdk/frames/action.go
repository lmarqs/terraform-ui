package frames

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// Action defines a single item in the action palette.
type Action struct {
	Key      string
	Label    string
	Handler  func() tea.Cmd
	Disabled bool
}

// ActionFrame renders a centered bordered action palette overlay.
type ActionFrame struct {
	title   string
	actions []Action
}

// NewActionFrame creates an action palette frame.
func NewActionFrame(title string, actions []Action) *ActionFrame {
	return &ActionFrame{
		title:   title,
		actions: actions,
	}
}

// CloseActions pops an action palette off the top of stack. A palette keeps the
// targets it opened with, so it must not outlive a change to them.
func CloseActions(stack *sdk.Stack) {
	if _, ok := stack.Peek().(*ActionFrame); ok {
		stack.Pop()
	}
}

func (f *ActionFrame) ID() string { return "actions" }

func (f *ActionFrame) Update(msg tea.Msg) (sdk.Frame, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return f, nil
	}

	if keyMsg.String() == "esc" {
		return nil, nil
	}

	for _, a := range f.actions {
		if keyMsg.String() == a.Key {
			if a.Disabled {
				return f, nil
			}
			if a.Handler != nil {
				return nil, a.Handler()
			}
			return nil, nil
		}
	}

	return f, nil
}

// View gives up the padding, then the border and then the title before an action, as far
// as height requires.
func (f *ActionFrame) View(width, height int) string {
	var lines []string
	for _, a := range f.actions {
		if a.Disabled {
			lines = append(lines, sdk.StyleFaint.Render(fmt.Sprintf("  %s  %s", a.Key, a.Label)))
		} else {
			key := sdk.StyleKey.Render(fmt.Sprintf("  %s", a.Key))
			lines = append(lines, key+"  "+a.Label)
		}
	}

	actions := strings.Join(lines, "\n")
	titled, compact := actions, actions
	if f.title != "" {
		title := sdk.StyleTitle.Render(f.title)
		titled, compact = title+"\n\n"+actions, title+"\n"+actions
	}
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(sdk.ColorPrimary).
		Padding(1, 2)

	shown := actions
	for _, layout := range []string{box.Render(titled), box.Padding(0, 2).Render(titled), compact} {
		if lipgloss.Height(layout) <= height {
			shown = layout
			break
		}
	}
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, shown)
}

func (f *ActionFrame) Hints() []sdk.KeyHint {
	hints := make([]sdk.KeyHint, 0, len(f.actions)+1)
	for _, a := range f.actions {
		if !a.Disabled {
			hints = append(hints, sdk.KeyHint{Key: a.Key, Description: a.Label})
		}
	}
	hints = append(hints, sdk.KeyHint{Key: "Esc", Description: "cancel"})
	return hints
}

package frames

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// InspectAction defines a context action available in the inspect view.
type InspectAction struct {
	Key     string
	Label   string
	Handler func() tea.Cmd
}

// InspectOpts configures an InspectFrame.
type InspectOpts struct {
	Title    string
	Address  string
	Content  string
	Actions  []InspectAction
	IsPinned func() bool
}

// InspectFrame displays scrollable detail content with context actions.
type InspectFrame struct {
	Title    string
	Address  string
	Actions  []InspectAction
	IsPinned func() bool

	panel   *ui.ContentPanel
	lines   []string
	scrollY int
}

// NewInspectFrame creates an inspect frame with the given options.
func NewInspectFrame(opts InspectOpts) *InspectFrame {
	return &InspectFrame{
		Title:    opts.Title,
		Address:  opts.Address,
		Actions:  opts.Actions,
		IsPinned: opts.IsPinned,
		panel:    ui.NewContentPanel(),
		lines:    strings.Split(opts.Content, "\n"),
	}
}

func (f *InspectFrame) ID() string { return "inspect" }

// ScrollY returns the current vertical scroll offset.
func (f *InspectFrame) ScrollY() int { return f.scrollY }

func (f *InspectFrame) Update(msg tea.Msg) (sdk.Frame, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return f, nil
	}

	switch keyMsg.String() {
	case "esc":
		return nil, nil
	case "up", "down", "g", "G":
		// These always scroll; an action can take only the other movement keys.
		f.scroll(keyMsg)
		return f, nil
	}
	if f.panel.HandleKey(keyMsg) {
		return f, nil
	}
	for _, action := range f.Actions {
		if keyMsg.String() == action.Key {
			if action.Handler != nil {
				return f, action.Handler()
			}
			return f, nil
		}
	}
	f.scroll(keyMsg)
	return f, nil
}

func (f *InspectFrame) scroll(key tea.KeyMsg) {
	if move := ui.MoveFor(key); move != ui.MoveNone {
		f.scrollY = f.panel.ScrollText(move, f.scrollY, len(f.lines))
	}
}

func (f *InspectFrame) View(width, height int) string {
	if height <= 0 {
		height = 20
	}

	content, top, _ := f.panel.RenderText(f.lines, width, height, f.scrollY)
	f.scrollY = top
	return content
}

func (f *InspectFrame) Hints() []sdk.KeyHint {
	hints := []sdk.KeyHint{
		{Key: "Esc", Description: "back"},
		{Key: "↑↓", Description: "scroll"},
	}
	for _, action := range f.Actions {
		hints = append(hints, sdk.KeyHint{Key: action.Key, Description: action.Label})
	}
	if f.IsPinned != nil && f.IsPinned() {
		hints = append(hints, sdk.KeyHint{Key: "", Description: "[pinned]"})
	}
	return hints
}

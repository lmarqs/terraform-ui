package browser

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// Detail is a scrollable text about one resource.
type Detail struct {
	plugin  *sdk.PluginBase
	panel   *ui.ContentPanel
	address string
	lines   []string
	scroll  int
}

// NewDetail creates a closed detail view.
func NewDetail(plugin *sdk.PluginBase) *Detail {
	return &Detail{plugin: plugin, panel: ui.NewContentPanel()}
}

// Open shows text about address from its top.
func (d *Detail) Open(address, text string) {
	d.address = address
	d.SetText(text)
	d.scroll = 0
	d.panel.ResetScroll()
}

// SetText replaces the text and keeps the scroll.
func (d *Detail) SetText(text string) { d.lines = strings.Split(text, "\n") }

// Close forgets the resource and its text.
func (d *Detail) Close() { d.address, d.lines = "", nil }

// Address returns the resource on view, or "" when the view is closed.
func (d *Detail) Address() string { return d.address }

// HandleKey handles the moves, the pan, the wrap and the pin key, and reports whether msg
// was one of them.
func (d *Detail) HandleKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	if move := ui.MoveFor(msg); move != ui.MoveNone {
		d.scroll = d.panel.ScrollText(move, d.scroll, len(d.lines))
		return nil, true
	}
	switch msg.String() {
	case "ctrl+w":
		d.scroll = 0
		return nil, d.panel.HandleKey(msg)
	case " ":
		return togglePins(d.plugin, d.address), true
	}
	return nil, d.panel.HandleKey(msg)
}

// Render draws the title and a window of height lines of the text. marks follow the
// address, styled and with a space before each.
func (d *Detail) Render(marks string, width, height int) (title, body string) {
	body, top, last := d.panel.RenderText(d.lines, width, height, d.scroll)
	d.scroll = top
	if d.plugin.IsPinned(d.address) {
		marks += " " + sdk.StyleSuccess.Render("[pinned]")
	}
	if last > 0 {
		marks += sdk.StyleFaint.Render(fmt.Sprintf(" [%d/%d]", top+1, last+1))
	}
	return sdk.StyleKey.Render(ui.FitLine("", d.address, "", width-ansi.StringWidth(marks))) + marks, body
}

// Hints returns the hints of an open detail view, without the withheld ones.
func (d *Detail) Hints(withheld sdk.HintSet) []sdk.KeyHint {
	set := sdk.HintSetWrap | sdk.HintSetPin | sdk.HintSetBack
	return (set &^ withheld).Hints(sdk.HintSetOpts{
		WrapMode: d.panel.WrapMode(),
		Pinned:   d.plugin.IsPinned(d.address),
	})
}

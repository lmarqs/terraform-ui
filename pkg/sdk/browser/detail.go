package browser

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// Detail is a scrollable text about one resource. It owns which of the resource's
// sensitive attributes is revealed; the plugin renders the text with that value.
type Detail struct {
	plugin    *sdk.PluginBase
	panel     *ui.ContentPanel
	address   string
	lines     []string
	masked    []string // the last text set with nothing revealed
	sensitive []string
	revealed  string
	scroll    int
}

// NewDetail creates a closed detail view.
func NewDetail(plugin *sdk.PluginBase) *Detail {
	return &Detail{plugin: plugin, panel: ui.NewContentPanel()}
}

// Open shows text about address from its top, with no attribute known as sensitive.
func (d *Detail) Open(address, text string) {
	d.Close()
	d.address = address
	d.SetText(text)
	d.scroll = 0
	d.panel.ResetScroll()
}

// SetText replaces the text and keeps the scroll. The text may hold the value of
// Revealed and of no other sensitive attribute, so check Revealed before setting a text
// that took time to load.
func (d *Detail) SetText(text string) {
	d.lines = strings.Split(text, "\n")
	if d.revealed == "" {
		d.masked = d.lines
	}
}

// Close forgets the resource and its text.
func (d *Detail) Close() {
	d.address, d.lines, d.masked = "", nil, nil
	d.sensitive, d.revealed = nil, ""
}

// SetSensitive names the attributes that can be revealed, in the order of the text.
// It leaves out an empty name, which Revealed returns when nothing is revealed.
func (d *Detail) SetSensitive(names []string) {
	d.sensitive = slices.DeleteFunc(slices.Clone(names), func(name string) bool { return name == "" })
}

// Revealed returns the attribute whose value may show, or "" when none may.
func (d *Detail) Revealed() string { return d.revealed }

// RevealNext reveals the next sensitive attribute instead of the current one and returns
// its name, or "" after the last. The text shows no value until SetText brings one.
func (d *Detail) RevealNext() string {
	next := slices.Index(d.sensitive, d.revealed) + 1
	d.Mask()
	if next < len(d.sensitive) {
		d.revealed = d.sensitive[next]
	}
	return d.revealed
}

// Mask hides the revealed value.
func (d *Detail) Mask() { d.revealed, d.lines = "", d.masked }

// HandleReveal handles the key that reveals. When moved is true, the plugin sets the text
// for Revealed. refused, if any, tells the user why nothing did.
func (d *Detail) HandleReveal() (moved bool, refused tea.Cmd) {
	switch {
	case len(d.sensitive) == 0:
		return false, nil
	case d.plugin.Recording:
		return false, func() tea.Msg {
			return sdk.ActionRefusedMsg{Reason: "Values stay hidden while tfui records"}
		}
	}
	d.RevealNext()
	return true, nil
}

// ScrollToPrefix puts the first line that starts with prefix on top, or as near to it as
// the end of the text allows.
func (d *Detail) ScrollToPrefix(prefix string) {
	hasPrefix := func(line string) bool { return strings.HasPrefix(line, prefix) }
	if row := slices.IndexFunc(d.lines, hasPrefix); row >= 0 {
		d.scroll = d.panel.ScrollTextTo(row)
	}
}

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
	last := len(d.sensitive) - 1
	if last >= 0 && !d.plugin.Recording {
		set |= sdk.HintSetReveal
	}
	return (set &^ withheld).Hints(sdk.HintSetOpts{
		WrapMode:     d.panel.WrapMode(),
		RevealedLast: last >= 0 && d.revealed == d.sensitive[last],
		Pinned:       d.plugin.IsPinned(d.address),
	})
}

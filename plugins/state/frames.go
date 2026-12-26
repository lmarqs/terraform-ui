package state

import (
	"slices"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui/tree"
)

// listFrame is the root frame for the state plugin's resource list.
// It handles navigation, inspect, pin, delete, edit, and entering filter mode.
type listFrame struct {
	plugin *Plugin
}

func (f *listFrame) ID() string { return "list" }

func (f *listFrame) Update(msg tea.Msg) (sdk.Frame, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return f, nil
	}

	if f.plugin.status != sdk.StatusDone && actsOnRow(keyMsg.String()) {
		return f, nil
	}
	if f.plugin.mutating && runsTerraform(keyMsg.String()) {
		return f, nil
	}

	switch keyMsg.String() {
	case "esc":
		if f.plugin.mutating {
			// The App cancels a plugin that deactivates.
			return f, nil
		}
		return f, func() tea.Msg { return sdk.DeactivateMsg{} }
	case "j", "down":
		f.plugin.MoveDown()
	case "k", "up":
		f.plugin.MoveUp()
	case "enter", "i":
		if f.plugin.treeMode {
			node := f.plugin.CursorNode()
			if node != nil && node.Kind == tree.KindBranch {
				f.plugin.tree.Toggle()
				return f, nil
			}
		}
		return f, f.plugin.InspectSelected()
	case "/":
		if f.plugin.status != sdk.StatusDone {
			return f, nil
		}
		f.plugin.filter = ""
		f.plugin.filtered = f.plugin.sourceResources()
		f.plugin.rebuildTree()
		f.plugin.stack.Push(&stateFilterFrame{
			plugin: f.plugin,
			inner: frames.NewFilterFrame(frames.FilterOpts{
				OnFilter: func(q string) { f.plugin.SetFilter(q) },
				OnSelect: func() tea.Cmd {
					node := f.plugin.CursorNode()
					if node != nil && node.Kind == tree.KindBranch {
						f.plugin.tree.Toggle()
						return nil
					}
					return f.plugin.InspectSelected()
				},
				OnNavigate: func(dir int) { f.plugin.navigate(dir) },
				OnPin: func() tea.Cmd {
					node := f.plugin.CursorNode()
					if node == nil {
						return nil
					}
					return f.plugin.togglePin(f.plugin.tree.PinAddresses(node)...)
				},
				OnToggle: func() {
					f.plugin.treeMode = !f.plugin.treeMode
					f.plugin.SetFilter(f.plugin.filter)
				},
			}),
		})
		return f, nil
	case "ctrl+r":
		if f.plugin.status != sdk.StatusLoading {
			return f, f.plugin.Refresh()
		}
	case "u":
		if f.plugin.status == sdk.StatusError && f.plugin.lockInfo != nil {
			return f, func() tea.Msg { return sdk.NavigateMsg{PluginID: "forceunlock"} }
		}
	case "G":
		f.plugin.MoveToEnd()
	case "g":
		f.plugin.MoveToStart()
	case "right", "left", "ctrl+w":
		f.plugin.listPanel.HandleKey(keyMsg)
	case "ctrl+p":
		f.plugin.pinnedOnly = !f.plugin.pinnedOnly
		f.plugin.SetFilter(f.plugin.filter)
	case "ctrl+u":
		return f, f.plugin.clearAllPins()
	case "ctrl+t":
		f.plugin.treeMode = !f.plugin.treeMode
		f.plugin.SetFilter(f.plugin.filter)
	case "]":
		if f.plugin.treeMode {
			f.plugin.tree.ExpandAll()
		}
	case "[":
		if f.plugin.treeMode {
			f.plugin.tree.CollapseAll()
		}
	case " ":
		node := f.plugin.CursorNode()
		if node != nil {
			return f, f.plugin.togglePin(f.plugin.tree.PinAddresses(node)...)
		}
	case "d":
		r := f.plugin.SelectedResource()
		if r.Address != "" {
			return f, f.plugin.requestDelete(r.Address)
		}
	case "e":
		r := f.plugin.SelectedResource()
		if r.Address != "" {
			return f, f.plugin.requestEdit(r.Address)
		}
		// No resource under the cursor means a module row: edit the module's
		// own declaration, which SourceIndex resolves from the module path.
		node := f.plugin.CursorNode()
		if node != nil {
			return f, f.plugin.requestEdit(node.ModulePath)
		}
	case "m":
		r := f.plugin.SelectedResource()
		if r.Address != "" {
			return f, f.plugin.requestMove(r.Address)
		}
	case "t":
		r := f.plugin.SelectedResource()
		if r.Address != "" {
			return f, func() tea.Msg { return sdk.TaintRequestMsg{Addresses: []string{r.Address}} }
		}
	case "T":
		r := f.plugin.SelectedResource()
		if r.Address != "" {
			return f, func() tea.Msg { return sdk.UntaintRequestMsg{Addresses: []string{r.Address}} }
		}
	case "n":
		r := f.plugin.SelectedResource()
		if r.Address != "" {
			return f, func() tea.Msg { return sdk.ImportRequestMsg{Address: r.Address} }
		}
	case "!":
		if pins := f.plugin.PinnedAddresses(); len(pins) > 0 {
			f.plugin.stack.Push(f.plugin.buildActionFrame(pins[0], true))
		}
	}
	return f, nil
}

// actsOnRow reports whether key targets the cursor row or the pinned rows. The
// selection outlives a failed or running operation, whose view hides the rows.
func actsOnRow(key string) bool {
	switch key {
	case "enter", "i", " ", "d", "e", "m", "t", "T", "n", "!":
		return true
	}
	return false
}

// runsTerraform reports whether key starts a terraform command or leads to one,
// besides inspect, which InspectSelected refuses itself so that Enter still folds
// a module row.
func runsTerraform(key string) bool {
	switch key {
	case "ctrl+r", "d", "m", "t", "T", "n", "!":
		return true
	}
	return false
}

func (f *listFrame) View(width, height int) string {
	return f.plugin.View(width, height)
}

func (f *listFrame) Hints() []sdk.KeyHint {
	withheld := f.plugin.withheldHints()
	switch f.plugin.status {
	case sdk.StatusIdle:
		return ((sdk.HintSetRefresh | sdk.HintSetQuit) &^ withheld).Hints()
	case sdk.StatusLoading:
		return (sdk.HintSetQuit).Hints()
	case sdk.StatusError:
		return (sdk.HintSetRetry | sdk.HintSetQuit).Hints()
	default:
		set := f.plugin.rowHints() | sdk.HintSetFilter | sdk.HintSetTree | sdk.HintSetRefresh | sdk.HintSetQuit
		if f.plugin.PinnedCount() > 0 {
			set |= sdk.HintSetClearPins
		}
		return (set &^ withheld).Hints(sdk.HintSetOpts{TreeMode: f.plugin.treeMode, WrapMode: f.plugin.listPanel.WrapMode(), PinnedFilter: f.plugin.pinnedOnly})
	}
}

// rowHints are the hints of the keys that act on the rows, or none without a row
// on screen.
func (e *Plugin) rowHints() sdk.HintSet {
	if e.status != sdk.StatusDone || e.CursorNode() == nil {
		return 0
	}
	set := sdk.HintSetInspect | sdk.HintSetPin
	isModule := func(n *tree.Node) bool { return n.Kind == tree.KindBranch }
	if e.treeMode && slices.ContainsFunc(e.tree.Nodes(), isModule) {
		set |= sdk.HintSetCollapse | sdk.HintSetExpand
	}
	return set
}

// withheldHints are the hints of keys that State ignores or the App refuses while a mutation runs.
func (e *Plugin) withheldHints() sdk.HintSet {
	if !e.mutating {
		return 0
	}
	return sdk.HintSetInspect | sdk.HintSetRefresh | sdk.HintSetPin | sdk.HintSetClearPins
}

// detailFrame handles key routing for the resource detail/inspect view.
type detailFrame struct {
	plugin *Plugin
}

func (f *detailFrame) ID() string { return "inspect" }

func (f *detailFrame) Update(msg tea.Msg) (sdk.Frame, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return f, nil
	}

	if f.plugin.mutating && runsTerraform(keyMsg.String()) {
		return f, nil
	}

	switch keyMsg.String() {
	case "esc":
		f.plugin.detail = ""
		f.plugin.detailAddr = ""
		return nil, nil
	case "down":
		f.plugin.detailScroll++
	case "up":
		if f.plugin.detailScroll > 0 {
			f.plugin.detailScroll--
		}
	case "right", "left", "ctrl+w":
		f.plugin.detailPanel.HandleKey(keyMsg)
		if keyMsg.String() == "ctrl+w" {
			f.plugin.detailScroll = 0
		}
	case " ":
		return f, f.plugin.togglePin(f.plugin.detailAddr)
	case "d":
		return f, f.plugin.requestDelete(f.plugin.detailAddr)
	case "e":
		return f, f.plugin.requestEdit(f.plugin.detailAddr)
	case "m":
		return f, f.plugin.requestMove(f.plugin.detailAddr)
	case "t":
		return f, func() tea.Msg { return sdk.TaintRequestMsg{Addresses: []string{f.plugin.detailAddr}} }
	case "T":
		return f, func() tea.Msg { return sdk.UntaintRequestMsg{Addresses: []string{f.plugin.detailAddr}} }
	case "n":
		return f, func() tea.Msg { return sdk.ImportRequestMsg{Address: f.plugin.detailAddr} }
	}
	return f, nil
}

func (f *detailFrame) View(width, height int) string {
	return f.plugin.renderDetail(width, height)
}

func (f *detailFrame) Hints() []sdk.KeyHint {
	set := sdk.HintSetWrap | sdk.HintSetPin | sdk.HintSetBack
	return (set &^ f.plugin.withheldHints()).Hints(sdk.HintSetOpts{
		WrapMode: f.plugin.detailPanel.WrapMode(),
		Pinned:   f.plugin.IsPinned(f.plugin.detailAddr),
	})
}

// stateFilterFrame wraps FilterFrame with plugin-specific cleanup on pop.
type stateFilterFrame struct {
	inner  *frames.FilterFrame
	plugin *Plugin
}

func (f *stateFilterFrame) ID() string { return "filter" }

func (f *stateFilterFrame) Update(msg tea.Msg) (sdk.Frame, tea.Cmd) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok && !frames.IsTextInput(keyMsg) {
		switch keyMsg.String() {
		case "]":
			if f.plugin.treeMode {
				f.plugin.tree.ExpandAll()
			}
			return f, nil
		case "[":
			if f.plugin.treeMode {
				f.plugin.tree.CollapseAll()
			}
			return f, nil
		case "ctrl+w", "right", "left":
			f.plugin.listPanel.HandleKey(keyMsg)
			return f, nil
		case "ctrl+p":
			f.plugin.pinnedOnly = !f.plugin.pinnedOnly
			f.plugin.SetFilter(f.plugin.filter)
			return f, nil
		}
	}

	result, cmd := f.inner.Update(msg)
	if result == nil {
		return nil, cmd
	}
	return f, cmd
}

func (f *stateFilterFrame) View(width, height int) string {
	return f.inner.View(width, height)
}

func (f *stateFilterFrame) Hints() []sdk.KeyHint {
	set := f.plugin.rowHints() | sdk.HintSetBack
	return (set &^ f.plugin.withheldHints()).Hints(sdk.HintSetOpts{TreeMode: f.plugin.treeMode})
}

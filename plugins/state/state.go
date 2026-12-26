package state

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui/tree"
)

// StateListMsg is sent when state list completes.
type StateListMsg struct {
	Resources []sdk.Resource
	Err       error
	read      uint64 // numbers the load, or the failed mutation, that produced the message
	partial   string // the sdk.PartialResult of a delete that failed midway
}

// ResourceDetailMsg is sent when resource detail loads.
type ResourceDetailMsg struct {
	Address string
	Detail  string
	Err     error
	read    uint64 // numbers the load that produced the message
}

// StateDeletedMsg is sent when a resource is successfully removed from state.
type StateDeletedMsg struct {
	Address string
	read    uint64 // numbers the mutation, as in StateListMsg
}

// StateMovedMsg is sent when a resource is successfully moved.
type StateMovedMsg struct {
	Source string
	Dest   string
	read   uint64 // numbers the mutation, as in StateListMsg
}

// StateEditMsg requests the editor to open for this resource.
type StateEditMsg struct {
	Address   string
	Addresses []string // if set, open multiple files
}

// cliRmDoneMsg signals that a CLI-driven `state rm` finished. Err is set on
// the first failure encountered while iterating targets.
type cliRmDoneMsg struct {
	Err     error
	partial string
}

// resourceItem wraps sdk.Resource to implement tree.Item.
type resourceItem struct {
	resource sdk.Resource
}

func (r resourceItem) Address() string { return r.resource.Address }

// Plugin implements the state browser feature.
type Plugin struct {
	sdk.PluginBase
	// reads counts what supersedes an operation's result: a reset, a mutation or a
	// load. A result numbered before the last one changes nothing on screen.
	reads        uint64
	stack        *sdk.Stack
	fuzzy        *ui.FuzzyFilter[sdk.Resource]
	timer        ui.Timer
	status       sdk.Status
	resources    []sdk.Resource
	filtered     []sdk.Resource
	tree         *tree.Tree
	treeMode     bool
	filterScores map[string]int
	filter       string
	mutating     bool
	mutation     uint64 // the latest mutation's number in reads
	running      string // says what the running mutation does
	stale        bool   // a mutation ended after the list was loaded
	invalidating bool   // the plan invalidation of State's own delete or move is on the way
	errMsg       string
	partial      string // the line above errMsg when a batch failed midway
	lockInfo     *sdk.StateLock
	viewWidth    int
	listPanel    *ui.ContentPanel
	listOffset   int // the list's top row, as RenderWindow returned it
	pinnedOnly   bool
	detail       string
	detailAddr   string
	detailScroll int
	detailPanel  *ui.ContentPanel
	cancelFn     context.CancelFunc
	input        Input
}

// New creates a new state browser plugin.
func New(svc sdk.Service) sdk.Plugin {
	listPanel := ui.NewContentPanel()
	listPanel.SelectedStyle = func(s string, w int) string {
		return sdk.StyleSelected.Width(w).Render(s)
	}
	detailPanel := ui.NewContentPanel()

	p := &Plugin{
		PluginBase:  sdk.NewPluginBase("state", "State Browser", "Browse and inspect terraform state resources"),
		tree:        tree.New(nil),
		listPanel:   listPanel,
		detailPanel: detailPanel,
		fuzzy:       ui.NewFuzzyFilter(func(r sdk.Resource) string { return r.Address }),
	}
	p.Svc = svc
	p.stack = sdk.NewStack()
	p.stack.Push(&listFrame{plugin: p})
	return p
}

func (e *Plugin) Ready() bool        { return e.status == sdk.StatusDone }
func (e *Plugin) Status() sdk.Status { return e.status }
func (e *Plugin) Busy() bool         { return e.mutating }
func (e *Plugin) Selected() int      { return e.tree.Cursor() }
func (e *Plugin) Filter() string     { return e.filter }
func (e *Plugin) ResourceCount() int { return len(e.filtered) }
func (e *Plugin) TotalCount() int    { return len(e.resources) }
func (e *Plugin) Count() (int, int)  { return len(e.filtered), len(e.resources) }
func (e *Plugin) Stack() *sdk.Stack  { return e.stack }

// Filtering reports whether the filter takes the keys. The view draws the filter's
// input line from it too, so an input on screen always has the keys.
func (e *Plugin) Filtering() bool {
	_, ok := e.stack.Peek().(*stateFilterFrame)
	return ok
}

// CapturesKeys implements sdk.KeyCapturer.
func (e *Plugin) CapturesKeys() bool { return e.Filtering() }

// Configure applies plugin-specific options from config.
func (e *Plugin) Configure(cfg map[string]interface{}) error {
	return nil
}

// Init wires the plugin to its shared dependencies. Does not auto-load state.
func (e *Plugin) Init(deps *sdk.PluginDeps) tea.Cmd {
	e.InitBase(deps)
	e.reset()
	return nil
}

// HandlePlanInvalidated implements sdk.PlanInvalidatedHandler. State's own delete
// or move already loads the list again, or shows how far it got before it failed;
// neither may be dropped here.
func (e *Plugin) HandlePlanInvalidated(_ sdk.PlanInvalidatedEvent) tea.Cmd {
	if e.invalidating {
		e.invalidating = false
		if e.status == sdk.StatusDone {
			// The new list arrived first, and the App marks it stale only now.
			return func() tea.Msg { return sdk.StateRefreshedEvent{} }
		}
		return nil
	}
	return e.invalidate()
}

// invalidatePlan tells the other plugins that a delete or move changed the state.
func (e *Plugin) invalidatePlan() tea.Cmd {
	e.invalidating = true
	return func() tea.Msg { return sdk.PlanInvalidatedEvent{} }
}

// HandleLockCleared implements sdk.LockClearedHandler.
func (e *Plugin) HandleLockCleared(_ sdk.LockClearedEvent) tea.Cmd {
	e.lockInfo = nil
	return e.invalidate()
}

// HandleContextChanged implements sdk.ContextChangedHandler. A pin toggle
// (same chdir + workspace) must not wipe the loaded list: rows read the new pin
// set straight from Context on the next render, so only the pinned-only view
// needs re-filtering. A chdir or workspace switch fully resets — the App has
// already reset pins on the new Context, so no clear needs to be re-requested
// here.
func (e *Plugin) HandleContextChanged(ev sdk.ContextChangedEvent) tea.Cmd {
	var load tea.Cmd
	e.ReactToContext(ev, func() {
		frames.CloseActions(e.stack)
		if e.pinnedOnly {
			e.pinnedOnly = e.HasPins()
			e.SetFilter(e.filter)
		}
	}, func() {
		e.pinnedOnly = false
		load = e.invalidate()
	})
	return load
}

// togglePinnedOnly turns the pinned-only view on or off. Without a pin that view
// would hide every row, so it stays off.
func (e *Plugin) togglePinnedOnly() {
	if !e.HasPins() {
		return
	}
	e.pinnedOnly = !e.pinnedOnly
	e.SetFilter(e.filter)
}

// invalidate drops the list, which the next entry loads again. With the filter
// open the user is in the list already, so it returns that load; a running
// mutation's end returns it instead.
func (e *Plugin) invalidate() tea.Cmd {
	e.reset()
	if !e.Filtering() || e.mutating {
		return nil
	}
	return e.Refresh()
}

// reset clears all plugin state to initial values, except a filter the user is
// typing in: closing it would hand the next key to the App.
func (e *Plugin) reset() {
	e.reads++
	if !e.mutating {
		e.timer.Stop()
	}
	e.status = sdk.StatusIdle
	e.resources = nil
	e.filtered = nil
	e.tree = tree.New(nil)
	e.errMsg = ""
	e.partial = ""
	e.detail = ""
	e.detailAddr = ""
	e.fuzzy.SetItems(nil)
	if !e.Filtering() {
		e.filter = ""
		e.stack.Clear()
	}
}

// Activate stores the typed input and returns the initial command.
func (e *Plugin) Activate(input Input) tea.Cmd {
	e.input = input
	switch input.Subcommand {
	case "":
		// fall through to interactive browser
	case "rm":
		return e.runCLIPerTarget("rm", "removed", input.Targets, func(ctx context.Context, addr string) error {
			return e.Svc.StateRm(ctx, addr)
		})
	case "taint":
		return e.runCLIPerTarget("taint", "tainted", input.Targets, func(ctx context.Context, addr string) error {
			return e.Svc.Taint(ctx, addr)
		})
	case "untaint":
		return e.runCLIPerTarget("untaint", "untainted", input.Targets, func(ctx context.Context, addr string) error {
			return e.Svc.Untaint(ctx, addr)
		})
	case "mv":
		return e.runCLIMv(input.Targets)
	default:
		e.status = sdk.StatusError
		e.errMsg = fmt.Sprintf("unknown state subcommand: %s", input.Subcommand)
		return func() tea.Msg { return cliRmDoneMsg{Err: fmt.Errorf("%s", e.errMsg)} }
	}
	if e.mutating {
		// A load would cancel the mutation, whose end loads the list anyway.
		return e.timer.Tick()
	}
	if e.stale {
		return e.Refresh()
	}
	if e.status == sdk.StatusIdle || e.status == sdk.StatusError {
		e.status = sdk.StatusLoading
		return tea.Batch(e.loadState(), e.timer.Start())
	}
	if e.status == sdk.StatusLoading && e.timer.Running() {
		return e.timer.Tick()
	}
	return nil
}

// runCLIPerTarget runs op for each address in addresses. The first error
// short-circuits the loop and is reported through cliRmDoneMsg, with how many
// addresses were changed before it.
func (e *Plugin) runCLIPerTarget(name, changed string, addresses []string, op func(context.Context, string) error) tea.Cmd {
	if len(addresses) == 0 {
		e.status = sdk.StatusError
		e.errMsg = fmt.Sprintf("state %s requires at least one address", name)
		return func() tea.Msg { return cliRmDoneMsg{Err: fmt.Errorf("%s", e.errMsg)} }
	}
	e.cancelInflight()
	ctx, cancel := context.WithCancel(context.Background())
	e.cancelFn = cancel
	e.mutating = true
	e.status = sdk.StatusLoading
	log := e.Log
	return func() tea.Msg {
		for i, addr := range addresses {
			if err := op(ctx, addr); err != nil {
				log.Debug("state."+name+".error", "address", addr, "error", err.Error())
				return cliRmDoneMsg{Err: err, partial: sdk.PartialResult(i, len(addresses), changed)}
			}
			log.Debug("state."+name+".success", "address", addr)
		}
		return cliRmDoneMsg{}
	}
}

// runCLIMv runs `terraform state mv <source> <dest>` from the CLI.
func (e *Plugin) runCLIMv(args []string) tea.Cmd {
	if len(args) != 2 {
		e.status = sdk.StatusError
		e.errMsg = "state mv requires source and destination addresses"
		return func() tea.Msg { return cliRmDoneMsg{Err: fmt.Errorf("%s", e.errMsg)} }
	}
	e.cancelInflight()
	ctx, cancel := context.WithCancel(context.Background())
	e.cancelFn = cancel
	e.mutating = true
	e.status = sdk.StatusLoading
	svc := e.Svc
	log := e.Log
	source, dest := args[0], args[1]
	return func() tea.Msg {
		if err := svc.StateMove(ctx, source, dest); err != nil {
			log.Debug("state.mv.error", "source", source, "dest", dest, "error", err.Error())
			return cliRmDoneMsg{Err: err}
		}
		log.Debug("state.mv.success", "source", source, "dest", dest)
		return cliRmDoneMsg{}
	}
}

// Refresh reloads the state.
func (e *Plugin) Refresh() tea.Cmd {
	e.reset()
	e.stale = false
	e.status = sdk.StatusLoading
	return tea.Batch(e.loadState(sdk.SkipCache()), e.timer.Start())
}

// Cancel aborts any in-flight terraform operation. The user left the view, so it
// also drops the result of a load, which may have arrived already: the next entry
// shows the list the load left, or loads one.
func (e *Plugin) Cancel() {
	e.cancelInflight()
	if e.status != sdk.StatusLoading || e.mutating {
		return
	}
	e.reads++
	e.timer.Stop()
	e.errMsg = ""
	e.status = sdk.StatusIdle
	if len(e.resources) > 0 {
		e.status = sdk.StatusDone
	}
}

func (e *Plugin) cancelInflight() {
	if e.cancelFn != nil {
		e.cancelFn()
		e.cancelFn = nil
	}
}

func (e *Plugin) loadState(opts ...sdk.StateListOption) tea.Cmd {
	e.cancelInflight()
	ctx, cancel := context.WithCancel(context.Background())
	e.cancelFn = cancel
	svc := e.Svc
	e.reads++
	read := e.reads
	return func() tea.Msg {
		resources, err := svc.StateList(ctx, opts...)
		return StateListMsg{Resources: resources, Err: err, read: read}
	}
}

func (e *Plugin) loadDetail(address string) tea.Cmd {
	e.cancelInflight()
	ctx, cancel := context.WithCancel(context.Background())
	e.cancelFn = cancel
	svc := e.Svc
	e.reads++
	read := e.reads
	return func() tea.Msg {
		detail, err := svc.Show(ctx, address)
		return ResourceDetailMsg{Address: address, Detail: detail, Err: err, read: read}
	}
}

// settle ends the running mutation if read is its number, and reports whether a
// newer operation superseded the one that read numbers. A superseded mutation
// kept a load from starting after the reset, so its end returns that load.
func (e *Plugin) settle(read uint64) (superseded bool, load tea.Cmd) {
	superseded = read != 0 && read != e.reads
	if !e.mutating || read != e.mutation {
		return superseded, nil
	}
	e.mutating = false
	e.running = ""
	e.stale = true
	e.timer.Stop()
	if superseded && e.status == sdk.StatusIdle {
		load = e.Refresh()
	}
	return superseded, load
}

// Update processes messages and returns the updated plugin.
func (e *Plugin) Update(msg tea.Msg) (sdk.Plugin, tea.Cmd) {
	switch msg := msg.(type) {
	case ui.TimerTickMsg:
		return e, e.timer.Tick()

	case StateListMsg:
		if superseded, load := e.settle(msg.read); superseded {
			if msg.partial != "" {
				load = tea.Batch(load, e.invalidatePlan())
			}
			return e, load
		}
		e.timer.Stop()
		if msg.Err != nil {
			e.status = sdk.StatusError
			e.errMsg = msg.Err.Error()
			e.partial = msg.partial
			e.lockInfo = sdk.ParseLockError(e.errMsg)
			e.Log.Debug("state.load.error", "error", msg.Err.Error())
			// A mutation can fail with a sub-frame open or a load pending; neither may
			// cover its error.
			e.reads++
			e.stack.Clear()
			var cmds []tea.Cmd
			if e.lockInfo != nil {
				cmds = append(cmds, func() tea.Msg { return sdk.LockDetectedEvent{Lock: e.lockInfo} })
			}
			if e.partial != "" {
				cmds = append(cmds, e.invalidatePlan())
			}
			return e, tea.Batch(cmds...)
		}
		e.status = sdk.StatusDone
		e.resources = msg.Resources
		e.SetFilter(e.filter)
		e.Log.Debug("state.load.complete", "resources", len(msg.Resources))
		return e, func() tea.Msg { return sdk.StateRefreshedEvent{} }

	case StateDeletedMsg:
		if superseded, load := e.settle(msg.read); superseded {
			return e, tea.Batch(load, e.invalidatePlan())
		}
		e.Log.Debug("state.deleted", "address", msg.Address)
		return e, tea.Batch(e.Refresh(), e.invalidatePlan())

	case cliRmDoneMsg:
		e.mutating = false
		e.timer.Stop()
		if msg.Err != nil {
			e.status = sdk.StatusError
			e.errMsg = msg.Err.Error()
			e.partial = msg.partial
			return e, nil
		}
		e.status = sdk.StatusDone
		return e, nil

	case StateMovedMsg:
		if superseded, load := e.settle(msg.read); superseded {
			return e, tea.Batch(load, e.invalidatePlan())
		}
		e.Log.Debug("state.moved", "source", msg.Source, "dest", msg.Dest)
		return e, tea.Batch(e.Refresh(), e.invalidatePlan())

	case ResourceDetailMsg:
		if msg.read != e.reads {
			return e, nil
		}
		e.timer.Stop()
		if msg.Err != nil {
			e.errMsg = msg.Err.Error()
			e.status = sdk.StatusDone
			e.Log.Debug("state.inspect.error", "address", msg.Address, "error", msg.Err.Error())
		} else {
			e.detail = msg.Detail
			e.detailAddr = msg.Address
			e.status = sdk.StatusDone
			e.detailScroll = 0
			e.detailPanel.ResetScroll()
			e.Log.Debug("state.inspect", "address", msg.Address)
			e.stack.Push(&detailFrame{plugin: e})
		}
		return e, nil

	case tea.KeyMsg:
		cmd := e.stack.Update(msg)
		return e, cmd
	}
	return e, nil
}

// MoveUp moves selection up.
func (e *Plugin) MoveUp() {
	e.tree.MoveUp()
}

// MoveDown moves selection down.
func (e *Plugin) MoveDown() {
	e.tree.MoveDown()
}

// MoveToStart moves selection to the first item.
func (e *Plugin) MoveToStart() {
	e.tree.MoveToStart()
}

// MoveToEnd moves selection to the last item.
func (e *Plugin) MoveToEnd() {
	e.tree.MoveToEnd()
}

func (e *Plugin) navigate(dir int) {
	if dir > 0 {
		e.MoveDown()
	} else {
		e.MoveUp()
	}
}

func (e *Plugin) panListLeft() {
	e.listPanel.HandleKey(tea.KeyMsg{Type: tea.KeyLeft})
}

func (e *Plugin) panDetailRight() {
	e.detailPanel.HandleKey(tea.KeyMsg{Type: tea.KeyRight})
}

func (e *Plugin) panDetailLeft() {
	e.detailPanel.HandleKey(tea.KeyMsg{Type: tea.KeyLeft})
}

// sourceResources returns the base set of resources to filter from,
// applying the pinnedOnly pre-filter if active.
func (e *Plugin) sourceResources() []sdk.Resource {
	if !e.pinnedOnly {
		return e.resources
	}
	var result []sdk.Resource
	for _, r := range e.resources {
		if e.IsPinned(r.Address) {
			result = append(result, r)
		}
	}
	return result
}

// SetFilter filters resources. In tree mode, uses fzf matching preserving original order.
// In flat mode, uses fzf fuzzy matching sorted by score.
func (e *Plugin) SetFilter(filter string) {
	e.filter = filter
	source := e.sourceResources()
	if filter == "" {
		e.filtered = source
		e.filterScores = nil
		e.rebuildTree()
		e.Log.Debug("state.filter", "filter", "", "results", len(source))
		return
	}

	e.fuzzy.SetItems(source)
	e.fuzzy.SetQuery(filter)
	if e.treeMode {
		e.filtered = e.fuzzy.OriginalOrder()
	} else {
		e.filtered = e.fuzzy.Results()
	}

	e.filterScores = make(map[string]int)
	ordered := e.fuzzy.OriginalOrder()
	for i, r := range ordered {
		e.filterScores[r.Address] = e.fuzzy.ScoreAt(i)
	}

	e.rebuildTree()
	e.Log.Debug("state.filter", "filter", filter, "results", len(e.filtered))
}

// rebuildTree reconstructs the tree from filtered resources, syncing pinned state.
func (e *Plugin) rebuildTree() {
	items := make([]tree.Item, len(e.filtered))
	for i, r := range e.filtered {
		items[i] = resourceItem{resource: r}
	}
	e.listOffset = 0
	if e.treeMode {
		e.tree = tree.New(items)
	} else {
		e.tree = tree.New(items, tree.WithSplitFunc(func(addr string) []string {
			return []string{addr}
		}), tree.WithPreserveOrder())
	}
	if e.treeMode && e.filter != "" {
		e.tree.ExpandAll()
	}
}

// AppendFilter adds a character to the filter.
func (e *Plugin) AppendFilter(ch string) {
	e.SetFilter(e.filter + ch)
}

// BackspaceFilter removes the last character from the filter.
func (e *Plugin) BackspaceFilter() {
	if len(e.filter) > 0 {
		e.SetFilter(e.filter[:len(e.filter)-1])
	}
}

// SelectedResource returns the currently selected resource (empty if on branch node).
func (e *Plugin) SelectedResource() sdk.Resource {
	item := e.tree.CursorItem()
	if item != nil {
		return item.(resourceItem).resource
	}
	return sdk.Resource{}
}

// CursorNode returns the tree node at the cursor position.
func (e *Plugin) CursorNode() *tree.Node {
	return e.tree.CursorNode()
}

// InspectSelected loads detail for the selected resource.
func (e *Plugin) InspectSelected() tea.Cmd {
	if e.status == sdk.StatusLoading || e.mutating {
		return nil
	}
	r := e.SelectedResource()
	if r.Address == "" {
		e.Log.Debug("state.inspect.skip", "reason", "empty address", "cursor", e.tree.Cursor(), "filtered", len(e.filtered))
		return nil
	}
	e.Log.Debug("state.inspect.start", "address", r.Address)
	e.status = sdk.StatusLoading
	if e.Filtering() {
		e.stack.Pop()
	}
	e.errMsg = "Loading " + r.Address + "..."
	return tea.Batch(e.loadDetail(r.Address), e.timer.Start())
}

// listOnTop reports whether the list, with or without its filter, is the view on
// screen instead of a frame that covers it.
func (e *Plugin) listOnTop() bool {
	top := e.stack.Peek()
	return top == nil || top.ID() == "list" || top.ID() == "filter"
}

// View renders the state browser plugin, below a line that says what a running
// mutation does.
func (e *Plugin) View(width, height int) string {
	if e.running == "" {
		return e.renderBody(width, height)
	}
	status := sdk.StyleFaintItalic.Render(e.running + "... " + e.timer.FormatElapsed())
	return status + "\n\n" + e.renderBody(width, height-2)
}

func (e *Plugin) renderBody(width, height int) string {
	if !e.listOnTop() {
		return e.stack.Peek().View(width, height)
	}

	switch e.status {
	case sdk.StatusIdle:
		if e.running != "" {
			return e.openFilterLine()
		}
		return e.openFilterLine() + sdk.StyleFaintItalic.Render("Loading state...")

	case sdk.StatusLoading:
		msg := "Loading terraform state..."
		if e.errMsg != "" {
			msg = e.errMsg
		}
		return e.openFilterLine() + sdk.StyleFaintItalic.Render(msg+" "+e.timer.FormatElapsed())

	case sdk.StatusError:
		if e.lockInfo != nil {
			actions := []ui.ActionChip{{Key: "u", Label: "force-unlock"}}
			return e.partial + sdk.FormatLockInfo(e.lockInfo) + ui.RenderActionsBar(actions, width)
		}
		return e.partial + sdk.StyleError.Render("Error: "+e.errMsg)

	case sdk.StatusDone:
		return ui.ClipHeight(e.renderResources(width, height), height)

	default:
		return ""
	}
}

func (e *Plugin) CursorPosition() (int, int) {
	if e.status != sdk.StatusDone || !e.listOnTop() || len(e.filtered) == 0 {
		return 0, 0
	}
	return e.tree.Cursor() + 1, e.tree.VisibleCount()
}

// listActions are the actions of the list. An open filter has none: it takes their
// keys as text.
func (e *Plugin) listActions() []ui.ActionChip {
	if e.Filtering() {
		return nil
	}
	chips := e.detailActions()
	if e.PinnedCount() > 0 && !e.mutating {
		chips = append(chips, ui.ActionChip{Key: "!", Label: "batch"})
	}
	return chips
}

// openFilterLine renders the filter's input while it takes the keys, else "".
func (e *Plugin) openFilterLine() string {
	if !e.Filtering() {
		return ""
	}
	line := sdk.StyleKey.Render("/ ") + e.filter + "█"
	if e.pinnedOnly {
		line += " " + sdk.StyleSuccess.Render("[pinned]")
	}
	return line + "\n\n"
}

func (e *Plugin) renderResources(width, height int) string {
	e.viewWidth = width

	filterLine := e.openFilterLine()
	if !e.Filtering() && (e.filter != "" || e.pinnedOnly) {
		parts := []string{}
		if e.filter != "" {
			parts = append(parts, sdk.StyleKey.Render("ᗊ: ")+e.filter)
		}
		if e.pinnedOnly {
			parts = append(parts, sdk.StyleSuccess.Render("[pinned]"))
		}
		filterLine = strings.Join(parts, " ") + "\n\n"
	}

	if len(e.filtered) == 0 {
		noResources := sdk.StyleFaintItalic.Render("No resources found.")
		return filterLine + noResources
	}

	actions := e.listActions()

	filterHeight := 0
	if e.Filtering() || e.filter != "" || e.pinnedOnly {
		filterHeight = 2
	}
	maxVisible := ui.HeightBudget(height-filterHeight, ui.ActionsBarHeight)

	var rows []string
	if e.treeMode {
		rows = e.tree.RenderRows(tree.RenderOpts{
			RenderLeaf: func(node *tree.Node, pinned bool) string {
				r := node.Item.(resourceItem).resource
				full := node.Label + "  " + r.Type
				if r.Tainted {
					full += " " + sdk.StyleUpdate.Render("[tainted]")
				}
				if e.filter != "" {
					if score, ok := e.filterScores[r.Address]; ok {
						full += fmt.Sprintf(" [%d]", score)
					}
				}
				return full
			},
			RenderBranch: func(node *tree.Node, pinned bool) string {
				indicator := "▶"
				if node.Expanded {
					indicator = "▼"
				}
				path := sdk.StyleKey.Render(node.Label)
				count := sdk.StyleFaint.Render(fmt.Sprintf(" (%d)", node.Count))
				return fmt.Sprintf("%s %s%s", indicator, path, count)
			},
			PinIndicators: &tree.PinIndicators{
				None:    "[ ] ",
				Full:    sdk.StyleSuccess.Render("[*] "),
				Partial: sdk.StyleUpdate.Render("[-] "),
			},
			Pinned: e.PinnedLookup(),
		})
	} else {
		rows = e.buildFlatRows()
	}

	treeContent, offset := e.listPanel.RenderWindow(ui.RenderWindowParams{
		Rows:         rows,
		Width:        width,
		Height:       maxVisible,
		Cursor:       e.tree.Cursor(),
		ScrollOffset: e.listOffset,
	})
	e.listOffset = offset

	return filterLine + treeContent + ui.RenderActionsBar(actions, width)
}

func (e *Plugin) buildFlatRows() []string {
	rows := make([]string, 0, len(e.filtered))
	for _, r := range e.filtered {
		pinMark := "[ ] "
		if e.IsPinned(r.Address) {
			pinMark = sdk.StyleSuccess.Render("[*] ")
		}
		rows = append(rows, e.formatResourceRow(pinMark, r))
	}
	return rows
}

func (e *Plugin) formatResourceRow(pinMark string, r sdk.Resource) string {
	full := r.Address + "  " + r.Type
	if r.Tainted {
		full += " " + sdk.StyleUpdate.Render("[tainted]")
	}
	return pinMark + full
}

func (e *Plugin) detailActions() []ui.ActionChip {
	if e.mutating {
		return []ui.ActionChip{{Key: "e", Label: "edit"}}
	}
	return []ui.ActionChip{
		{Key: "d", Label: "delete"},
		{Key: "e", Label: "edit"},
		{Key: "t", Label: "taint"},
		{Key: "T", Label: "untaint"},
	}
}

func (e *Plugin) renderDetail(width, height int) string {
	e.viewWidth = width
	address := sdk.StyleKey.Render(e.detailAddr)

	actions := e.detailActions()

	headerLines := 2
	maxLines := ui.HeightBudget(height-headerLines, ui.ActionsBarHeight)

	lines := strings.Split(e.detail, "\n")

	maxScroll := len(lines) - maxLines
	if maxScroll < 0 {
		maxScroll = 0
	}
	if e.detailScroll > maxScroll {
		e.detailScroll = maxScroll
	}

	endIdx := e.detailScroll + maxLines
	if endIdx > len(lines) {
		endIdx = len(lines)
	}

	detail := e.detailPanel.Render(ui.RenderParams{
		Rows:         lines[e.detailScroll:endIdx],
		Width:        width,
		Height:       maxLines,
		TotalItems:   len(lines),
		ScrollOffset: e.detailScroll,
	})

	scrollInfo := ""
	if maxScroll > 0 {
		scrollInfo = sdk.StyleFaint.Render(fmt.Sprintf(" [%d/%d]", e.detailScroll+1, maxScroll+1))
	}

	pinIndicator := ""
	if e.IsPinned(e.detailAddr) {
		pinIndicator = " " + sdk.StyleSuccess.Render("[pinned]")
	}

	taintIndicator := ""
	if e.isTaintedAddress(e.detailAddr) {
		taintIndicator = " " + sdk.StyleUpdate.Render("[tainted]")
	}

	return ui.ClipHeight(address+taintIndicator+pinIndicator+scrollInfo+"\n\n"+detail+ui.RenderActionsBar(actions, width), height)
}

// --- Context actions ---
//
// Pins live on the immutable Context. Mutations route through deps.Pin /
// deps.ClearPins; the next ContextChangedEvent (OnlyPinsChanged=true)
// brings back the new set.

func (e *Plugin) clearAllPins() tea.Cmd {
	if e.pinnedOnly {
		e.pinnedOnly = false
		e.SetFilter(e.filter)
	}
	e.Log.Debug("state.pin.clear-all.request")
	return e.ClearPinsFn()
}

func (e *Plugin) togglePin(addresses ...string) tea.Cmd {
	e.Log.Debug("state.pin.toggle.request", "addresses", addresses)
	return e.PinFn(addresses...)
}

func (e *Plugin) isTaintedAddress(address string) bool {
	for _, r := range e.resources {
		if r.Address == address {
			return r.Tainted
		}
	}
	return false
}

// Stdout produces stdout content for standalone/CI mode.
func (e *Plugin) Stdout() ([]byte, error) {
	if e.input.JSON {
		type resourceJSON struct {
			Address string `json:"address"`
			Type    string `json:"type"`
			Tainted bool   `json:"tainted,omitempty"`
		}
		out := make([]resourceJSON, 0, len(e.resources))
		for _, r := range e.resources {
			out = append(out, resourceJSON{
				Address: r.Address,
				Type:    r.Type,
				Tainted: r.Tainted,
			})
		}
		return sdk.MarshalJSON(out), nil
	}

	var b strings.Builder
	for _, r := range e.resources {
		b.WriteString(r.Address)
		b.WriteByte('\n')
	}
	return []byte(b.String()), nil
}

// Stderr returns the post-quit stderr message: the captured error from a
// CLI-driven state subcommand, or nil when the run succeeded.
func (e *Plugin) Stderr() []byte {
	if e.status == sdk.StatusError && e.errMsg != "" {
		return []byte(e.partial + e.errMsg + "\n")
	}
	return nil
}

// ExitCode returns 1 when a CLI-driven state subcommand failed, 0 otherwise.
func (e *Plugin) ExitCode() int {
	if e.status == sdk.StatusError {
		return 1
	}
	return 0
}

package workspace

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// WorkspaceListMsg is sent when workspace list completes.
type WorkspaceListMsg struct {
	Workspaces []string
	Current    string
	Err        error
	run        context.Context // the operation that ended
}

// WorkspaceDeleteMsg is sent when workspace deletion completes.
type WorkspaceDeleteMsg struct {
	Err error
	run context.Context // the operation that ended
}

// WorkspaceSwitchMsg is sent when workspace switch completes.
type WorkspaceSwitchMsg struct {
	Name    string
	Err     error
	PopBack bool
	run     context.Context // the operation that ended
}

// WorkspaceCreateMsg is sent when workspace creation completes.
type WorkspaceCreateMsg struct {
	Name string
	Err  error
	run  context.Context // the operation that ended
}

// Plugin implements the workspace management feature.
type Plugin struct {
	sdk.PluginBase
	stack      *sdk.Stack
	timer      ui.Timer
	status     sdk.Status
	workspaces []string
	current    string
	selected   int
	page       int // the rows the list has room for
	errMsg     string
	loadingMsg string
	cancelFn   context.CancelFunc
	run        context.Context // the latest list or change, whose result alone counts
	// changing is set from the start of a select, create or delete until it fails or,
	// for the first two, until the App's Context names the new workspace.
	changing bool
	// keepsList is set while the App has yet to follow a switch that stays in the
	// list, so that its Context does not reset what is on the screen.
	keepsList bool

	reloadSettings func() error // PluginDeps.ReloadSettings
}

// New creates a new workspaces plugin.
func New(svc sdk.Service) sdk.Plugin {
	p := &Plugin{PluginBase: sdk.NewPluginBase("workspace", "Workspace", "Manage terraform workspace")}
	p.Svc = svc
	p.reloadSettings = func() error { return nil } // until Init, as PluginBase does
	p.stack = sdk.NewStack()
	p.stack.Push(&listFrame{plugin: p})
	return p
}

func (e *Plugin) Ready() bool        { return e.status == sdk.StatusDone }
func (e *Plugin) Status() sdk.Status { return e.status }
func (e *Plugin) Busy() bool         { return e.changing }
func (e *Plugin) Selected() int      { return e.selected }
func (e *Plugin) Current() string    { return e.current }
func (e *Plugin) Workspaces() []string {
	return e.workspaces
}
func (e *Plugin) Stack() *sdk.Stack { return e.stack }

// idle reports whether the list is shown and nothing changes it, so an action may
// start. A new list can arrive while the App has yet to follow a switch.
func (e *Plugin) idle() bool { return e.status == sdk.StatusDone && !e.changing }

// Configure applies plugin-specific options from config.
func (e *Plugin) Configure(cfg map[string]interface{}) error {
	return nil
}

// Init wires the plugin to its shared dependencies. Does not auto-load.
func (e *Plugin) Init(deps *sdk.PluginDeps) tea.Cmd {
	e.InitBase(deps)
	e.reloadSettings = deps.ReloadSettings
	e.reset()
	return nil
}

// HandleContextChanged implements sdk.ContextChangedHandler. Replaces the
// scoped service from the new Context's Service handle (already chdir-scoped
// by the app) and clears any in-memory workspace list.
func (e *Plugin) HandleContextChanged(ev sdk.ContextChangedEvent) tea.Cmd {
	if !e.HandleContextChangedDefault(ev) {
		return nil
	}
	if e.keepsList {
		e.keepsList, e.changing = false, false
		return nil
	}
	e.reset()
	return nil
}

// reset clears all plugin state to initial values.
func (e *Plugin) reset() {
	e.changing = false
	e.keepsList = false
	e.status = sdk.StatusIdle
	e.workspaces = nil
	e.current = ""
	e.errMsg = ""
	e.loadingMsg = ""
	e.selected = 0
	// What the picker loads or asks belongs to the old Context.
	e.run = nil
	e.timer.Stop()
	e.stack.Clear()
}

// Activate triggers workspace loading when the user enters the plugin.
func (e *Plugin) Activate() tea.Cmd {
	if e.status == sdk.StatusIdle || e.status == sdk.StatusError {
		e.status = sdk.StatusLoading
		return tea.Batch(e.loadWorkspaces(), e.timer.Start())
	}
	return nil
}

// Refresh reloads the workspace list.
func (e *Plugin) Refresh() tea.Cmd {
	e.status = sdk.StatusLoading
	e.errMsg = ""
	e.loadingMsg = "Loading workspaces..."
	return tea.Batch(e.loadWorkspaces(), e.timer.Start())
}

// Cancel aborts any in-flight terraform operation. It also drops the result of a list,
// which may have arrived already. A change keeps its result, because terraform may
// have made it before the cancel.
func (e *Plugin) Cancel() {
	e.abort()
	if e.changing || e.status != sdk.StatusLoading {
		return
	}
	e.run = nil
	e.timer.Stop()
	e.status = sdk.StatusIdle
}

func (e *Plugin) abort() {
	if e.cancelFn != nil {
		e.cancelFn()
		e.cancelFn = nil
	}
}

func (e *Plugin) loadWorkspaces() tea.Cmd {
	ctx := e.start()
	svc := e.Svc
	return func() tea.Msg {
		workspaces, err := svc.WorkspaceList(ctx)
		if err != nil {
			return WorkspaceListMsg{Err: err, run: ctx}
		}
		current, err := svc.Workspace(ctx)
		if err != nil {
			return WorkspaceListMsg{Err: err, run: ctx}
		}
		return WorkspaceListMsg{Workspaces: workspaces, Current: current, run: ctx}
	}
}

// superseded reports whether a newer operation replaced run.
func (e *Plugin) superseded(run context.Context) bool { return run != nil && run != e.run }

// start returns the context of a new operation, which supersedes the one that runs.
func (e *Plugin) start() context.Context {
	e.abort()
	ctx, cancel := context.WithCancel(context.Background())
	e.cancelFn, e.run = cancel, ctx
	return ctx
}

// Update processes messages and returns the updated plugin.
func (e *Plugin) Update(msg tea.Msg) (sdk.Plugin, tea.Cmd) {
	switch msg := msg.(type) {
	case ui.TimerTickMsg:
		return e, e.timer.Tick()

	case WorkspaceListMsg:
		if e.superseded(msg.run) {
			return e, nil
		}
		e.timer.Stop()
		if msg.Err != nil {
			e.status = sdk.StatusError
			e.errMsg = msg.Err.Error()
		} else {
			e.status = sdk.StatusDone
			e.workspaces = msg.Workspaces
			e.current = msg.Current
			// Select current workspace
			for i, ws := range e.workspaces {
				if ws == e.current {
					e.selected = i
					break
				}
			}
		}
		return e, nil

	case WorkspaceSwitchMsg:
		if e.superseded(msg.run) {
			return e, nil
		}
		e.timer.Stop()
		if msg.Err != nil {
			e.changing = false
			e.status = sdk.StatusError
			e.errMsg = msg.Err.Error()
			return e, nil
		}
		e.current = msg.Name
		if msg.PopBack {
			e.status = sdk.StatusIdle
			return e, e.requestContext(msg.Name, e.ID())
		}
		e.status = sdk.StatusDone
		e.keepsList = true
		return e, e.requestContext(msg.Name, "")

	case WorkspaceCreateMsg:
		if e.superseded(msg.run) {
			return e, nil
		}
		e.timer.Stop()
		if msg.Err != nil {
			e.changing = false
			e.status = sdk.StatusError
			e.errMsg = msg.Err.Error()
			return e, nil
		}
		e.current = msg.Name
		return e, tea.Batch(e.Refresh(), e.requestContext(msg.Name, e.ID()))

	case WorkspaceDeleteMsg:
		if e.superseded(msg.run) {
			return e, nil
		}
		e.timer.Stop()
		e.changing = false
		if msg.Err != nil {
			e.status = sdk.StatusError
			e.errMsg = msg.Err.Error()
			return e, nil
		}
		return e, e.Refresh()

	}
	return e, nil
}

// requestContext asks the App to follow terraform to the workspace name, and to
// close the picker closes, if any.
func (e *Plugin) requestContext(name, closes string) tea.Cmd {
	return func() tea.Msg {
		return sdk.ContextSwitchRequestMsg{Chdir: e.GetCtx().Chdir, Workspace: sdk.NewWorkspace(name), Selected: true, Closes: closes}
	}
}

// Move moves the selection.
func (e *Plugin) Move(m ui.Move) {
	e.selected = m.Apply(e.selected, len(e.workspaces), e.page)
}

// SelectedWorkspace returns the currently selected workspace name.
func (e *Plugin) SelectedWorkspace() string {
	if e.selected < len(e.workspaces) {
		return e.workspaces[e.selected]
	}
	return ""
}

// SwitchToSelected switches to the selected workspace and pops back, or deactivates if already current.
func (e *Plugin) SwitchToSelected() tea.Cmd {
	ws := e.SelectedWorkspace()
	if ws == "" {
		return nil
	}
	if ws == e.current {
		return func() tea.Msg { return sdk.DeactivateMsg{} }
	}
	if refused := e.refuseWithoutSettings(); refused != nil {
		return refused
	}
	e.status = sdk.StatusLoading
	e.loadingMsg = fmt.Sprintf("Switching to %s...", ws)
	return tea.Batch(e.selectWorkspace(ws, true), e.timer.Start())
}

// SelectCurrent selects the workspace under cursor and stays in the list.
func (e *Plugin) SelectCurrent() tea.Cmd {
	ws := e.SelectedWorkspace()
	if ws == "" || ws == e.current {
		return nil
	}
	if refused := e.refuseWithoutSettings(); refused != nil {
		return refused
	}
	e.status = sdk.StatusLoading
	e.loadingMsg = fmt.Sprintf("Selecting %s...", ws)
	return tea.Batch(e.selectWorkspace(ws, false), e.timer.Start())
}

// refuseWithoutSettings returns the refusal of a change to a workspace whose settings
// do not load, or nil.
func (e *Plugin) refuseWithoutSettings() tea.Cmd {
	err := e.reloadSettings()
	if err == nil {
		return nil
	}
	return func() tea.Msg { return sdk.ActionRefusedMsg{Reason: err.Error()} }
}

// unlessSelected drops err when terraform left workspace before for name in spite of it,
// as after a cancel that came too late. The App has to follow: it would otherwise run
// the settings of before on name.
func unlessSelected(svc sdk.Service, before, name string, err error) error {
	if err == nil || name == before {
		return err
	}
	if selected, showErr := svc.Workspace(context.Background()); showErr != nil || selected != name {
		return err
	}
	return nil
}

// startChange returns the context of a new terraform change.
func (e *Plugin) startChange() context.Context {
	e.changing = true
	return e.start()
}

func (e *Plugin) selectWorkspace(name string, popBack bool) tea.Cmd {
	ctx := e.startChange()
	svc, before := e.Svc, e.current
	return func() tea.Msg {
		err := unlessSelected(svc, before, name, svc.WorkspaceSelect(ctx, name))
		return WorkspaceSwitchMsg{Name: name, Err: err, PopBack: popBack, run: ctx}
	}
}

func (e *Plugin) createWorkspace(name string) tea.Cmd {
	ctx := e.startChange()
	svc, before := e.Svc, e.current
	return func() tea.Msg {
		err := unlessSelected(svc, before, name, svc.WorkspaceNew(ctx, name, sdk.WorkspaceNewOptions{}))
		return WorkspaceCreateMsg{Name: name, Err: err, run: ctx}
	}
}

// deleteWorkspace starts deletion of the named workspace with loading feedback.
func (e *Plugin) deleteWorkspace(name string) tea.Cmd {
	ctx := e.startChange()
	e.status = sdk.StatusLoading
	e.loadingMsg = fmt.Sprintf("Deleting %s...", name)
	svc := e.Svc
	return tea.Batch(func() tea.Msg {
		err := svc.WorkspaceDelete(ctx, name, sdk.WorkspaceDeleteOptions{})
		return WorkspaceDeleteMsg{Err: err, run: ctx}
	}, e.timer.Start())
}

// startCreate starts creation of a new workspace with loading feedback.
func (e *Plugin) startCreate(name string) tea.Cmd {
	if refused := e.refuseWithoutSettings(); refused != nil {
		return refused
	}
	e.status = sdk.StatusLoading
	e.loadingMsg = fmt.Sprintf("Creating %s...", name)
	return tea.Batch(e.createWorkspace(name), e.timer.Start())
}

// View renders the workspaces plugin.
func (e *Plugin) View(width, height int) string {
	if top := e.stack.Peek(); top.ID() != "list" {
		return top.View(width, height)
	}
	switch e.status {
	case sdk.StatusIdle, sdk.StatusLoading:
		msg := e.loadingMsg
		if msg == "" {
			msg = "Loading workspaces..."
		}
		return sdk.StyleFaintItalic.Render(msg + " " + e.timer.FormatElapsed())

	case sdk.StatusError:
		return sdk.StyleError.Render("Error: " + e.errMsg)

	case sdk.StatusDone:
		return e.renderWorkspaces(width, height)

	default:
		return ""
	}
}

func (e *Plugin) CursorPosition() (int, int) {
	if e.status != sdk.StatusDone || len(e.workspaces) == 0 {
		return 0, 0
	}
	return e.selected + 1, len(e.workspaces)
}

func (e *Plugin) workspaceActions() []ui.ActionChip {
	if !e.idle() {
		return nil
	}
	chips := []ui.ActionChip{
		{Key: "n", Label: "new"},
	}
	ws := e.SelectedWorkspace()
	if ws != "" && ws != e.current && ws != string(sdk.WorkspaceDefault) {
		chips = append(chips, ui.ActionChip{Key: "d", Label: "delete"})
	}
	return chips
}

func (e *Plugin) renderWorkspaces(width, height int) string {
	var b strings.Builder

	actions := e.workspaceActions()
	maxVisible := ui.HeightBudget(height, 3, ui.ActionsBarHeight)

	rows := make([]string, 0, len(e.workspaces))
	for i, ws := range e.workspaces {
		rows = append(rows, e.renderWorkspaceRow(ws, i))
	}

	panel := ui.NewContentPanel()
	panel.SelectedStyle = func(s string, w int) string {
		return sdk.StyleSelected.Width(w).Render(s)
	}

	// Each frame windows from the top, so the window ends at the cursor once the cursor
	// passes the height. Keeping the offset would make the window sticky when moving
	// up, which changes how this list scrolled before it used the panel.
	content, _ := panel.RenderWindow(ui.RenderWindowParams{
		Rows:   rows,
		Width:  width,
		Height: maxVisible,
		Cursor: e.selected,
	})
	e.page = maxVisible
	b.WriteString(content)
	b.WriteByte('\n')

	count := sdk.StyleFaint.Render(fmt.Sprintf("%d workspace(s)", len(e.workspaces)))
	currentInfo := sdk.StyleFaint.Render(fmt.Sprintf("Current: %s", e.current))

	return b.String() + "\n" + count + "  " + currentInfo + ui.RenderActionsBar(actions, width)
}

func isValidWorkspaceName(name string) bool {
	if len(name) == 0 {
		return false
	}
	for _, c := range name {
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		isPunct := c == '.' || c == '_' || c == '-'
		if !isAlpha && !isDigit && !isPunct {
			return false
		}
	}
	return true
}

func (e *Plugin) renderWorkspaceRow(ws string, idx int) string {
	indicator := "  "
	name := sdk.StyleFaint.Render(ws)
	if ws == e.current {
		indicator = sdk.StyleSuccess.Render("* ")
		name = sdk.StyleKey.Render(ws)
	}

	row := fmt.Sprintf("%s%s", indicator, name)

	// Show badge for default workspace
	if ws == string(sdk.WorkspaceDefault) {
		row += " " + sdk.StyleFaint.Render("(default)")
	}

	return row
}

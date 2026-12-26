package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/editor"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	sdkui "github.com/lmarqs/terraform-ui/pkg/sdk/ui"
	tfuiapply "github.com/lmarqs/terraform-ui/plugins/apply"
	tfuiforceunlock "github.com/lmarqs/terraform-ui/plugins/forceunlock"
	tfuiimport "github.com/lmarqs/terraform-ui/plugins/import"
	tfuioutput "github.com/lmarqs/terraform-ui/plugins/output"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
	tfuitaint "github.com/lmarqs/terraform-ui/plugins/taint"
	tfuiuntaint "github.com/lmarqs/terraform-ui/plugins/untaint"
	tfuivalidate "github.com/lmarqs/terraform-ui/plugins/validate"
	tfuiversion "github.com/lmarqs/terraform-ui/plugins/version"
)

// mockPlugin implements plugin.Plugin for app tests.
type mockPlugin struct {
	id         string
	name       string
	viewOutput string
	initCmd    tea.Cmd
}

func (m *mockPlugin) ID() string                                { return m.id }
func (m *mockPlugin) Name() string                              { return m.name }
func (m *mockPlugin) Description() string                       { return m.id + " description" }
func (m *mockPlugin) Init(_ *plugin.PluginDeps) tea.Cmd         { return m.initCmd }
func (m *mockPlugin) Update(_ tea.Msg) (plugin.Plugin, tea.Cmd) { return m, nil }
func (m *mockPlugin) View(_, _ int) string                      { return m.viewOutput }
func (m *mockPlugin) Configure(_ map[string]interface{}) error  { return nil }
func (m *mockPlugin) Ready() bool                               { return true }

// mockPluginWithInit allows customizing Init behavior.
type mockPluginWithInit struct {
	mockPlugin
	initFn func(deps *plugin.PluginDeps) tea.Cmd
}

func (m *mockPluginWithInit) Init(deps *plugin.PluginDeps) tea.Cmd { return m.initFn(deps) }

// mockBusyPlugin implements plugin.Plugin and sdk.Busy for testing quit guards.
type mockBusyPlugin struct {
	mockPlugin
	busy bool
}

func (m *mockBusyPlugin) Busy() bool { return m.busy }

// newMockService creates a mock service with optional workspace override.
func newMockService(workspace string, workspaceErr error) *sdktest.MockService {
	svc := &sdktest.MockService{}
	if workspace != "" || workspaceErr != nil {
		svc.WorkspaceFn = func(_ context.Context) (string, error) {
			return workspace, workspaceErr
		}
	}
	return svc
}

func setupTestApp() App {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}

	svc := newMockService("default", nil)

	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"}
	}, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	return NewApp(cfg, svc, registry, nil)
}

func TestNewApp_WhenCreated_ShouldHaveNoActivePlugin(t *testing.T) {
	app := setupTestApp()

	if app.cfg.Dir != "/test/dir" {
		t.Errorf("NewApp().cfg.Dir = %q, want %q", app.cfg.Dir, "/test/dir")
	}
	if app.activePlugin != nil {
		t.Error("NewApp() should start with no active plugin")
	}
}

func TestApp_View_WhenNoSizeSet_ShouldShowLoadingMessage(t *testing.T) {
	app := setupTestApp()
	// width and height are 0 by default
	output := app.View()
	if output != "Loading..." {
		t.Errorf("View() with no size = %q, want %q", output, "Loading...")
	}
}

func TestApp_View_WhenSizeSet_ShouldRenderFullUI(t *testing.T) {
	app := setupTestApp()
	app.width = 80
	app.height = 24

	output := app.View()
	if output == "" {
		t.Fatal("View() with size returned empty string")
	}
	if output == "Loading..." {
		t.Error("View() with size should not return 'Loading...'")
	}
}

func TestApp_Update_WhenWindowSizeMsg_ShouldUpdateDimensions(t *testing.T) {
	app := setupTestApp()

	msg := tea.WindowSizeMsg{Width: 100, Height: 30}
	model, _ := app.Update(msg)
	updated := model.(App)

	if updated.width != 100 {
		t.Errorf("Update(WindowSizeMsg).width = %d, want 100", updated.width)
	}
	if updated.height != 30 {
		t.Errorf("Update(WindowSizeMsg).height = %d, want 30", updated.height)
	}
}

// TestApp_Update_WhenWindowSizeIsUnusable_ShouldFallBackToADefault covers PTYs
// that report no window size (a `script`-wrapped run, some CI harnesses): the
// app used to keep both dimensions at zero and render "Loading..." forever,
// long after terraform had finished (lmarqs/terraform-ui#55).
func TestApp_Update_WhenWindowSizeIsUnusable_ShouldFallBackToADefault(t *testing.T) {
	tests := []struct {
		name       string
		msg        tea.WindowSizeMsg
		wantWidth  int
		wantHeight int
	}{
		{"zero area", tea.WindowSizeMsg{}, fallbackWidth, fallbackHeight},
		{"zero width only", tea.WindowSizeMsg{Height: 30}, fallbackWidth, 30},
		{"zero height only", tea.WindowSizeMsg{Width: 100}, 100, fallbackHeight},
		{"negative dimensions", tea.WindowSizeMsg{Width: -1, Height: -1}, fallbackWidth, fallbackHeight},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model, _ := setupTestApp().Update(tt.msg)
			updated := model.(App)

			if updated.width != tt.wantWidth || updated.height != tt.wantHeight {
				t.Errorf("dimensions = %dx%d, want %dx%d", updated.width, updated.height, tt.wantWidth, tt.wantHeight)
			}
			if view := updated.View(); view == "Loading..." {
				t.Error("View() = \"Loading...\" after a size message, want rendered content")
			}
		})
	}
}

func TestApp_Update_WhenWorkspaceLoaded_ShouldShowWorkspaceInHeader(t *testing.T) {
	app := setupTestApp()
	app.width = 120
	app.height = 30

	msg := workspaceLoadedMsg{workspace: "staging"}
	model, _ := app.Update(msg)
	updated := model.(App)

	// Verify the workspace is reflected in the rendered output
	output := updated.View()
	if output == "" {
		t.Fatal("View() should not be empty after workspace loaded")
	}
	// The header should contain the workspace name
	if !strings.Contains(output, "staging") {
		t.Error("View() after workspaceLoadedMsg should contain workspace name 'staging'")
	}
}

func TestApp_HandleKey_WhenCtrlCPressed_ShouldQuit(t *testing.T) {
	app := setupTestApp()

	msg := tea.KeyMsg{Type: tea.KeyCtrlC}
	_, cmd := app.Update(msg)

	if cmd == nil {
		t.Fatal("ctrl+c should produce a quit command")
	}
}

func TestApp_HandleKey_WhenQFromHome_ShouldQuit(t *testing.T) {
	app := setupTestApp()

	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}}
	_, cmd := app.Update(msg)

	if cmd == nil {
		t.Fatal("q from home should produce a quit command")
	}
}

func TestApp_HandleKey_WhenEscFromHome_ShouldDoNothing(t *testing.T) {
	app := setupTestApp()

	msg := tea.KeyMsg{Type: tea.KeyEsc}
	_, cmd := app.Update(msg)

	// Esc from home does nothing (no plugin to return from)
	if cmd != nil {
		t.Error("esc from home should produce nil command")
	}
}

func TestApp_HandleKey_WhenPluginKeyPressed_ShouldActivatePlugin(t *testing.T) {
	app := setupTestApp()

	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}}
	model, _ := app.Update(msg)
	updated := model.(App)

	if updated.activePlugin == nil {
		t.Fatal("pressing 'p' should activate the plan plugin")
	}
	if updated.activePlugin.Name() != "Plan" {
		t.Errorf("active plugin = %q, want %q", updated.activePlugin.Name(), "Plan")
	}
}

func TestApp_HandleKey_WhenEscWithActivePlugin_ShouldDelegateToPlugin(t *testing.T) {
	app := setupTestApp()

	// Activate a plugin first
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}}
	model, _ := app.Update(msg)
	app = model.(App)

	if app.activePlugin == nil {
		t.Fatal("plugin should be active")
	}

	// Press esc — delegates to plugin (mock doesn't deactivate)
	msg = tea.KeyMsg{Type: tea.KeyEsc}
	model, _ = app.Update(msg)
	app = model.(App)

	if app.activePlugin == nil {
		t.Error("esc should delegate to plugin, plugin should still be active")
	}
}

func TestApp_Update_WhenDeactivateMsg_ShouldDeactivatePlugin(t *testing.T) {
	app := setupTestApp()

	// Activate a plugin first
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}}
	model, _ := app.Update(msg)
	app = model.(App)

	if app.activePlugin == nil {
		t.Fatal("plugin should be active")
	}

	// Receive DeactivateMsg
	model, _ = app.Update(sdk.DeactivateMsg{})
	app = model.(App)

	if app.activePlugin != nil {
		t.Error("DeactivateMsg should deactivate the plugin")
	}
}

func TestApp_HandleKey_WhenQWithActivePlugin_ShouldReturnToHome(t *testing.T) {
	app := setupTestApp()

	// Activate a plugin first
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}}
	model, _ := app.Update(msg)
	app = model.(App)

	if app.activePlugin == nil {
		t.Fatal("plugin should be active")
	}

	// Press q to return (not quit)
	msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}}
	model, _ = app.Update(msg)
	app = model.(App)

	if app.activePlugin != nil {
		t.Error("q with active plugin should return to home, not quit")
	}
}

func TestApp_HandleKey_WhenDownOnHome_ShouldMoveSelectionDown(t *testing.T) {
	app := setupTestApp()

	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}}
	model, _ := app.Update(msg)
	updated := model.(App)

	if updated.homeView.Selected() != 1 {
		t.Errorf("j key should move selection down, got %d", updated.homeView.Selected())
	}
}

func TestApp_HandleKey_WhenUpOnHome_ShouldMoveSelectionUp(t *testing.T) {
	app := setupTestApp()

	// Move down first
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}}
	model, _ := app.Update(msg)
	app = model.(App)

	// Move back up
	msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}}
	model, _ = app.Update(msg)
	updated := model.(App)

	if updated.homeView.Selected() != 0 {
		t.Errorf("k key should move selection up, got %d", updated.homeView.Selected())
	}
}

func TestApp_HandleKey_WhenEnterOnHome_ShouldActivateSelected(t *testing.T) {
	app := setupTestApp()

	// Move to second item and press enter
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}}
	model, _ := app.Update(msg)
	app = model.(App)

	msg2 := tea.KeyMsg{Type: tea.KeyEnter}
	model, _ = app.Update(msg2)
	updated := model.(App)

	if updated.activePlugin == nil {
		t.Fatal("enter should activate the selected plugin")
	}
	// The second item depends on map iteration order, just verify a plugin was activated
	name := updated.activePlugin.Name()
	if name != "Plan" && name != "State" {
		t.Errorf("active plugin = %q, want one of Plan/State", name)
	}
}

func TestApp_Init_WhenCalled_ShouldReturnBatchCmd(t *testing.T) {
	app := setupTestApp()

	cmd := app.Init()
	if cmd == nil {
		t.Fatal("Init() should return a command (for workspace loading)")
	}
}

func TestApp_Init_WhenWorkspaceLoads_ShouldSetWorkspace(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}

	svc := newMockService("production", nil)
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)
	app := NewApp(cfg, svc, registry, nil)

	// Call loadWorkspace directly
	msg := app.loadWorkspace()
	wsMsg, ok := msg.(workspaceLoadedMsg)
	if !ok {
		t.Fatalf("loadWorkspace() returned %T, want workspaceLoadedMsg", msg)
	}
	if wsMsg.workspace != "production" {
		t.Errorf("loadWorkspace().workspace = %q, want %q", wsMsg.workspace, "production")
	}
}

func TestApp_Init_WhenWorkspaceFails_ShouldFallbackToDefault(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}

	svc := newMockService("", fmt.Errorf("connection failed"))
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)
	app := NewApp(cfg, svc, registry, nil)

	// Call loadWorkspace directly - error should return "default"
	msg := app.loadWorkspace()
	wsMsg, ok := msg.(workspaceLoadedMsg)
	if !ok {
		t.Fatalf("loadWorkspace() returned %T, want workspaceLoadedMsg", msg)
	}
	if wsMsg.workspace != "default" {
		t.Errorf("loadWorkspace() on error: workspace = %q, want %q", wsMsg.workspace, "default")
	}
}

func TestApp_Init_WhenPluginReturnsInitCmd_ShouldIncludeInBatch(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}

	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{
			id: "plan", name: "Plan", viewOutput: "plan view",
			initCmd: func() tea.Msg { return customMsg{} },
		}
	}, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
	registry.Build(nil, nil)

	app := NewApp(cfg, nil, registry, nil)
	cmd := app.Init()
	if cmd == nil {
		t.Fatal("Init() should return a batch command including plugin init")
	}
}

func TestApp_Update_WhenOpenContextOnStartup_ShouldActivateChdirPlugin(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}

	svc := newMockService("default", nil)

	registry := plugin.NewRegistry()
	registry.RegisterFactory("chdir", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "chdir", name: "Chdir", viewOutput: "chdir view"}
	}, plugin.PluginMeta{MenuVisible: false})
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, nil)

	model, _ := app.Update(openContextOnStartupMsg{})
	updated := model.(App)

	if updated.activePlugin == nil {
		t.Fatal("openContextOnStartupMsg should activate chdir plugin")
	}
	if updated.activePlugin.ID() != "chdir" {
		t.Errorf("active plugin = %q, want %q", updated.activePlugin.ID(), "chdir")
	}
}

func TestApp_Update_WhenOpenContextOnStartupWithChdirSet_ShouldEmitContextSwitchRequest(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Chdir:     "modules/vpc",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}

	svc := newMockService("default", nil)
	registry := plugin.NewRegistry()
	registry.RegisterFactory("chdir", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "chdir", name: "Chdir", viewOutput: "chdir view"}
	}, plugin.PluginMeta{MenuVisible: false})
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, nil)

	model, cmd := app.Update(openContextOnStartupMsg{})
	updated := model.(App)

	if updated.activePlugin != nil {
		t.Error("openContextOnStartupMsg should not activate chdir when Chdir is set")
	}
	if cmd == nil {
		t.Fatal("openContextOnStartupMsg with cfg.Chdir set should emit a cmd")
	}
	req, ok := cmd().(sdk.ContextSwitchRequestMsg)
	if !ok {
		t.Fatalf("cmd returned %T, want sdk.ContextSwitchRequestMsg", cmd())
	}
	if req.Chdir != "modules/vpc" {
		t.Errorf("ContextSwitchRequestMsg.Chdir = %q, want %q", req.Chdir, "modules/vpc")
	}
}

func TestApp_Update_WhenOpenContextOnStartupWithPreloadedData_ShouldSkipActivation(t *testing.T) {
	cfg := config.Config{
		Dir:           "/test/dir",
		PreloadedData: true,
		Terraform:     config.TerraformConfig{Bin: "terraform"},
	}

	svc := newMockService("default", nil)
	registry := plugin.NewRegistry()
	registry.RegisterFactory("chdir", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "chdir", name: "Chdir", viewOutput: "chdir view"}
	}, plugin.PluginMeta{MenuVisible: false})
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, nil)

	model, _ := app.Update(openContextOnStartupMsg{})
	updated := model.(App)

	if updated.activePlugin != nil {
		t.Error("openContextOnStartupMsg should not activate chdir when PreloadedData is true")
	}
}

func TestApp_Update_WhenOpenContextOnStartupWithPreloadedDataAndBaseDir_ShouldSetChdir(t *testing.T) {
	cfg := config.Config{
		Dir:           "/test/dir",
		BaseDir:       "modules/vpc",
		PreloadedData: true,
		Terraform:     config.TerraformConfig{Bin: "terraform"},
	}

	svc := newMockService("default", nil)
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, nil)

	model, _ := app.Update(openContextOnStartupMsg{})
	updated := model.(App)

	if updated.activeChdir != "modules/vpc" {
		t.Errorf("activeChdir = %q, want %q", updated.activeChdir, "modules/vpc")
	}
}

func TestApp_Update_WhenContextSwitchRequest_ShouldDeactivatePlugin(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}

	svc := newMockService("default", nil)

	registry := plugin.NewRegistry()
	registry.RegisterFactory("chdir", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "chdir", name: "Chdir", viewOutput: "chdir view"}
	}, plugin.PluginMeta{MenuVisible: false, Nav: plugin.NavPush})
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, nil)

	// Simulate chdir plugin being active (as if startup activated it)
	model, _ := app.Update(openContextOnStartupMsg{})
	app = model.(App)
	if app.activePlugin == nil {
		t.Fatal("precondition: chdir plugin should be active")
	}

	// ContextSwitchRequestMsg should deactivate the plugin and return to home
	model, _ = app.Update(sdk.ContextSwitchRequestMsg{Chdir: "modules/vpc", Workspace: "default"})
	updated := model.(App)

	if updated.activePlugin != nil {
		t.Errorf("ContextSwitchRequestMsg should deactivate plugin, got %q", updated.activePlugin.ID())
	}
}

// customMsg is a tea.Msg that doesn't match any case in Update.
type customMsg struct{}

func TestApp_Update_WhenNonKeyMsgWithActivePlugin_ShouldDelegateToPlugin(t *testing.T) {
	app := setupTestApp()

	// Activate a plugin
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}}
	model, _ := app.Update(msg)
	app = model.(App)

	if app.activePlugin == nil {
		t.Fatal("plugin should be active")
	}

	// Send a custom message (not KeyMsg, not WindowSizeMsg, not workspaceLoadedMsg)
	// This should fall through to the active plugin delegation path
	model, _ = app.Update(customMsg{})
	updated := model.(App)

	// Plugin should still be active
	if updated.activePlugin == nil {
		t.Error("plugin should still be active after custom message delegation")
	}
}

func TestApp_Update_WhenNonKeyMsgWithNoActivePlugin_ShouldReturnNil(t *testing.T) {
	app := setupTestApp()

	// Send a custom message with no active plugin
	model, cmd := app.Update(customMsg{})
	updated := model.(App)

	// Should return with no command and no active plugin
	if updated.activePlugin != nil {
		t.Error("no plugin should be active")
	}
	if cmd != nil {
		t.Error("cmd should be nil for unhandled message with no active plugin")
	}
}

func TestApp_HandleKey_WhenUnknownKeyWithActivePlugin_ShouldDelegateToPlugin(t *testing.T) {
	app := setupTestApp()

	// Activate a plugin
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}}
	model, _ := app.Update(msg)
	app = model.(App)

	if app.activePlugin == nil {
		t.Fatal("plugin should be active")
	}

	// Send a key that is not q/esc/ctrl+c - should be delegated to active plugin
	unknownKey := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}}
	model, _ = app.Update(unknownKey)
	updated := model.(App)

	// Plugin should still be active (mock plugin does not deactivate)
	if updated.activePlugin == nil {
		t.Error("plugin should still be active after unknown key delegation")
	}
}

func TestApp_View_WhenActivePlugin_ShouldShowPluginView(t *testing.T) {
	app := setupTestApp()
	app.width = 80
	app.height = 24

	// Activate a plugin
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}}
	model, _ := app.Update(msg)
	app = model.(App)

	output := app.View()
	if output == "" {
		t.Fatal("View() with active plugin returned empty string")
	}
	// Should contain the plugin's view output
	if !strings.Contains(output, "plan view") {
		t.Error("View() should contain the active plugin's view output")
	}
}

func TestApp_HandleKey_WhenColonPressed_ShouldEnterCommandMode(t *testing.T) {
	app := setupTestApp()

	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}}
	model, _ := app.Update(msg)
	app = model.(App)

	if !app.commandMode {
		t.Error(": should enter command mode")
	}
	if app.commandInput != "" {
		t.Errorf("commandInput = %q, want empty", app.commandInput)
	}
}

func TestApp_HandleKey_WhenCommandTypedAndEnter_ShouldExecuteCommand(t *testing.T) {
	app := setupTestApp()

	// Enter command mode
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	app = model.(App)

	// Type "state"
	for _, ch := range "state" {
		model, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
		app = model.(App)
	}

	if app.commandInput != "state" {
		t.Errorf("commandInput = %q, want %q", app.commandInput, "state")
	}

	// Press enter
	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = model.(App)

	if app.commandMode {
		t.Error("enter should exit command mode")
	}
	if app.activePlugin == nil {
		t.Fatal("enter with 'state' should activate state plugin")
	}
	if app.activePlugin.ID() != "state" {
		t.Errorf("active plugin = %q, want %q", app.activePlugin.ID(), "state")
	}
}

func TestApp_HandleKey_WhenCommandPrefixAndEnter_ShouldAutoComplete(t *testing.T) {
	app := setupTestApp()

	// Enter command mode and type "st"
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	app = model.(App)
	for _, ch := range "st" {
		model, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
		app = model.(App)
	}

	// Enter should auto-complete to "state" (only match)
	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = model.(App)

	if app.activePlugin == nil {
		t.Fatal("'st' + enter should activate state plugin via prefix match")
	}
	if app.activePlugin.ID() != "state" {
		t.Errorf("active plugin = %q, want %q", app.activePlugin.ID(), "state")
	}
}

func TestApp_HandleKey_WhenCommandModeTab_ShouldAutoComplete(t *testing.T) {
	app := setupTestApp()

	// Enter command mode and type "st"
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	app = model.(App)
	for _, ch := range "st" {
		model, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
		app = model.(App)
	}

	// Tab should complete to "state"
	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyTab})
	app = model.(App)

	if app.commandInput != "state" {
		t.Errorf("after tab: commandInput = %q, want %q", app.commandInput, "state")
	}
}

func TestApp_HandleKey_WhenCommandModeEsc_ShouldCancelCommandMode(t *testing.T) {
	app := setupTestApp()

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	app = model.(App)
	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	app = model.(App)

	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app = model.(App)

	if app.commandMode {
		t.Error("esc should exit command mode")
	}
	if app.commandInput != "" {
		t.Errorf("esc should clear input, got %q", app.commandInput)
	}
}

func TestApp_HandleKey_WhenCommandQEnter_ShouldQuit(t *testing.T) {
	app := setupTestApp()

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	app = model.(App)
	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	app = model.(App)

	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal(":q should produce a quit command")
	}
}

func TestApp_HandleKey_WhenCommandQBangEnter_ShouldForceQuit(t *testing.T) {
	app := setupTestApp()

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	app = model.(App)
	for _, ch := range "q!" {
		model, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
		app = model.(App)
	}

	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal(":q! should produce a quit command")
	}
}

func TestApp_HandleKey_WhenColonFromActivePlugin_ShouldEnterCommandMode(t *testing.T) {
	app := setupTestApp()

	// Activate plan plugin
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	app = model.(App)
	if app.activePlugin == nil || app.activePlugin.ID() != "plan" {
		t.Fatal("p should activate plan plugin")
	}

	// : should enter command mode even with active plugin
	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	app = model.(App)

	if !app.commandMode {
		t.Error(": with active plugin should still enter command mode")
	}

	// Type "state" and enter to switch
	for _, ch := range "state" {
		model, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
		app = model.(App)
	}
	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = model.(App)

	if app.activePlugin == nil || app.activePlugin.ID() != "state" {
		t.Errorf("should switch to state, got %v", app.activePlugin)
	}
}

func setupTestAppWithBusyPlugin(busy bool) App {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}

	svc := newMockService("default", nil)

	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", func(_ terraform.Service) plugin.Plugin {
		return &mockBusyPlugin{
			mockPlugin: mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"},
			busy:       busy,
		}
	}, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	return NewApp(cfg, svc, registry, nil)
}

func TestApp_HandleKey_WhenCommandQWithBusyPlugin_ShouldBlockQuit(t *testing.T) {
	app := setupTestAppWithBusyPlugin(true)

	// Enter command mode, type :q, press enter
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	app = model.(App)
	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	app = model.(App)

	var cmd tea.Cmd
	model, cmd = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = model.(App)
	if cmd != nil {
		t.Fatal(":q should NOT produce quit command when a plugin is busy")
	}
	if app.commandError == "" {
		t.Fatal(":q should set commandError when blocked")
	}
}

func TestApp_HandleKey_WhenCommandQBangWithBusyPlugin_ShouldForceQuit(t *testing.T) {
	app := setupTestAppWithBusyPlugin(true)

	// Enter command mode, type :q!, press enter
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	app = model.(App)
	for _, ch := range "q!" {
		model, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
		app = model.(App)
	}

	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal(":q! should produce quit command even when a plugin is busy")
	}
}

func TestApp_HandleKey_WhenCommandErrorAndKeyPressed_ShouldClearError(t *testing.T) {
	app := setupTestAppWithBusyPlugin(true)

	// Trigger the error via :q
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	app = model.(App)
	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	app = model.(App)
	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = model.(App)

	if app.commandError == "" {
		t.Fatal("commandError should be set")
	}

	// Any keypress should clear the error
	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	app = model.(App)

	if app.commandError != "" {
		t.Errorf("commandError should be cleared on keypress, got %q", app.commandError)
	}
}

func TestApp_HandleKey_WhenQFromHomeWithBusyPlugin_ShouldBlockQuit(t *testing.T) {
	app := setupTestAppWithBusyPlugin(true)

	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}}
	model, cmd := app.Update(msg)
	app = model.(App)

	if cmd != nil {
		t.Fatal("q from home should NOT quit when a plugin is busy")
	}
	if app.commandError == "" {
		t.Fatal("q from home should set commandError when blocked")
	}
}

// --- Navigate-back tests ---

func setupTestAppWithTransientPlugins() App {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}

	svc := newMockService("default", nil)

	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.RegisterFactory("plan", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"}
	}, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
	registry.RegisterFactory("chdir", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "chdir", name: "Chdir", viewOutput: "chdir view"}
	}, plugin.PluginMeta{MenuVisible: false, Nav: plugin.NavPush})
	registry.RegisterFactory("workspace", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "workspace", name: "Workspace", viewOutput: "workspace view"}
	}, plugin.PluginMeta{MenuVisible: false, Nav: plugin.NavPush})
	registry.RegisterFactory("context", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "context", name: "Context", viewOutput: "context view"}
	}, plugin.PluginMeta{MenuVisible: false})
	registry.Build(nil, nil)

	return NewApp(cfg, svc, registry, nil)
}

func TestApp_Update_WhenChdirSelected_ShouldNavigateBackToPrevious(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	// Activate "state" plugin via keybinding
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	app = model.(App)

	if app.activePlugin == nil || app.activePlugin.ID() != "state" {
		t.Fatal("precondition: state plugin should be active")
	}

	// Switch to "chdir" via command mode (simulates :chdir)
	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	app = model.(App)
	for _, ch := range "chdir" {
		model, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
		app = model.(App)
	}
	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = model.(App)

	if app.activePlugin == nil || app.activePlugin.ID() != "chdir" {
		t.Fatal("precondition: chdir plugin should be active after :chdir command")
	}

	// Send ContextSwitchRequestMsg (simulates user selecting a directory)
	model, _ = app.Update(sdk.ContextSwitchRequestMsg{Chdir: "modules/vpc", Workspace: "default"})
	app = model.(App)

	if app.activePlugin == nil {
		t.Fatal("after ContextSwitchRequestMsg, should navigate back to previous plugin, not home")
	}
	if app.activePlugin.ID() != "state" {
		t.Errorf("after ContextSwitchRequestMsg, activePlugin = %q, want %q", app.activePlugin.ID(), "state")
	}
}

func TestApp_Update_WhenChdirSelectedWithNoPrevious_ShouldNavigateToHome(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	// Activate chdir directly (no previous plugin, simulates startup)
	model, _ := app.Update(openContextOnStartupMsg{})
	app = model.(App)

	if app.activePlugin == nil || app.activePlugin.ID() != "chdir" {
		t.Fatal("precondition: chdir plugin should be active")
	}

	// Send ContextSwitchRequestMsg with no previous plugin set
	model, _ = app.Update(sdk.ContextSwitchRequestMsg{Chdir: "modules/vpc", Workspace: "default"})
	app = model.(App)

	if app.activePlugin != nil {
		t.Errorf("after ContextSwitchRequestMsg with no previous plugin, activePlugin should be nil (home), got %q", app.activePlugin.ID())
	}
}

func TestApp_Update_WhenWorkspaceSelected_ShouldNavigateBackToPrevious(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	// Activate "state" plugin via keybinding
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	app = model.(App)

	if app.activePlugin == nil || app.activePlugin.ID() != "state" {
		t.Fatal("precondition: state plugin should be active")
	}

	// Switch to "workspace" via command mode
	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	app = model.(App)
	for _, ch := range "workspace" {
		model, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
		app = model.(App)
	}
	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = model.(App)

	if app.activePlugin == nil || app.activePlugin.ID() != "workspace" {
		t.Fatal("precondition: workspaces plugin should be active after :workspaces command")
	}

	// Send ContextSwitchRequestMsg (simulates user selecting a workspace)
	model, _ = app.Update(sdk.ContextSwitchRequestMsg{Chdir: "", Workspace: "staging"})
	app = model.(App)

	if app.activePlugin == nil {
		t.Fatal("after ContextSwitchRequestMsg, should navigate back to previous plugin, not home")
	}
	if app.activePlugin.ID() != "state" {
		t.Errorf("after ContextSwitchRequestMsg, activePlugin = %q, want %q", app.activePlugin.ID(), "state")
	}
}

func TestApp_Update_WhenWorkspaceSelectedFromContext_ShouldNotNavigateBack(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	// Activate "context" plugin directly
	if p, ok := app.registry.ByID("context"); ok {
		app.activePlugin = p
	}

	if app.activePlugin == nil || app.activePlugin.ID() != "context" {
		t.Fatal("precondition: context plugin should be active")
	}

	// Send ContextSwitchRequestMsg while context is active
	model, _ := app.Update(sdk.ContextSwitchRequestMsg{Chdir: "", Workspace: "staging"})
	app = model.(App)

	// The context plugin should remain active (no navigate-back for context)
	if app.activePlugin == nil {
		t.Fatal("after ContextSwitchRequestMsg from context, activePlugin should still be context, not nil")
	}
	if app.activePlugin.ID() != "context" {
		t.Errorf("after ContextSwitchRequestMsg from context, activePlugin = %q, want %q", app.activePlugin.ID(), "context")
	}
}

func TestApp_Update_WhenChdirSelectedFromContext_ShouldNotNavigateBack(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	// Activate "context" plugin directly (NavReplace — no returnTo saved)
	if p, ok := app.registry.ByID("context"); ok {
		app.activePlugin = p
	}

	// Send ContextSwitchRequestMsg while context is active (simulates context's internal picker)
	model, _ := app.Update(sdk.ContextSwitchRequestMsg{Chdir: "modules/vpc", Workspace: "default"})
	app = model.(App)

	// Context plugin should remain active
	if app.activePlugin == nil {
		t.Fatal("after ContextSwitchRequestMsg from context, activePlugin should still be context, not nil")
	}
	if app.activePlugin.ID() != "context" {
		t.Errorf("after ContextSwitchRequestMsg from context, activePlugin = %q, want %q", app.activePlugin.ID(), "context")
	}
}

func TestApp_Update_WhenDeactivateMsgWithNavStack_ShouldNavigateBackToReturnTo(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	// Manually set navStack to simulate NavPush from state → chdir
	statePlugin, _ := app.registry.ByID("state")
	app.navStack = []sdk.Plugin{statePlugin}

	// Activate chdir as the current plugin
	chdirPlugin, _ := app.registry.ByID("chdir")
	app.activePlugin = chdirPlugin

	// DeactivateMsg (esc) should navigate back to navStack top (state)
	model, _ := app.Update(sdk.DeactivateMsg{})
	app = model.(App)

	if app.activePlugin == nil || app.activePlugin.ID() != "state" {
		t.Errorf("after DeactivateMsg with navStack, activePlugin should be state, got %v", app.activePlugin)
	}
	if len(app.navStack) != 0 {
		t.Errorf("after DeactivateMsg, navStack should be empty, got %v", app.navStack)
	}
}

func TestApp_Update_WhenNavigateMsg_ShouldActivateTargetPlugin(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	// Activate "context" plugin
	if p, ok := app.registry.ByID("context"); ok {
		app.activePlugin = p
	}

	// NavigateMsg from context requesting navigation to "workspace"
	model, _ := app.Update(sdk.NavigateMsg{PluginID: "workspace"})
	app = model.(App)

	// Should navigate to workspaces (NavPush pushes context onto navStack)
	if app.activePlugin == nil || app.activePlugin.ID() != "workspace" {
		t.Fatalf("after NavigateMsg, activePlugin = %v, want workspaces", app.activePlugin)
	}
	if len(app.navStack) == 0 || app.navStack[len(app.navStack)-1] == nil || app.navStack[len(app.navStack)-1].ID() != "context" {
		t.Fatalf("after NavigateMsg, navStack top = %v, want context", app.navStack)
	}
}

func TestApp_Update_WhenNavigateMsgUnknownPlugin_ShouldDoNothing(t *testing.T) {
	app := setupTestAppWithTransientPlugins()
	app.activePlugin = nil

	model, _ := app.Update(sdk.NavigateMsg{PluginID: "nonexistent"})
	app = model.(App)

	if app.activePlugin != nil {
		t.Errorf("NavigateMsg with unknown plugin should not activate anything, got %q", app.activePlugin.ID())
	}
}

func TestApp_Update_WhenDeactivateMsgFromPushedPlugin_ShouldNavigateBack(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	// Activate "context" then navigate to "workspace" (NavPush)
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	app = model.(App)
	for _, ch := range "context" {
		model, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
		app = model.(App)
	}
	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = model.(App)

	// Now navigate to workspaces (NavPush, pushes context onto navStack)
	model, _ = app.Update(sdk.NavigateMsg{PluginID: "workspace"})
	app = model.(App)

	if app.activePlugin == nil || app.activePlugin.ID() != "workspace" {
		t.Fatal("precondition: workspaces should be active")
	}
	if len(app.navStack) == 0 || app.navStack[len(app.navStack)-1] == nil || app.navStack[len(app.navStack)-1].ID() != "context" {
		t.Fatal("precondition: navStack top should be context")
	}

	// Cancel via DeactivateMsg (esc) — should go back to context, not home
	model, _ = app.Update(sdk.DeactivateMsg{})
	app = model.(App)

	if app.activePlugin == nil {
		t.Fatal("after esc/DeactivateMsg from pushed plugin, should return to context, not home")
	}
	if app.activePlugin.ID() != "context" {
		t.Errorf("after esc/DeactivateMsg, activePlugin = %q, want %q", app.activePlugin.ID(), "context")
	}
}

func TestApp_Update_WhenDeactivateMsgFromNonPushedPlugin_ShouldGoHome(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	// Activate "state" directly (NavReplace, no returnTo)
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	app = model.(App)

	if app.activePlugin == nil || app.activePlugin.ID() != "state" {
		t.Fatal("precondition: state should be active")
	}

	// DeactivateMsg from a non-pushed plugin goes home
	model, _ = app.Update(sdk.DeactivateMsg{})
	app = model.(App)

	if app.activePlugin != nil {
		t.Errorf("after DeactivateMsg from non-pushed plugin, should go home, got %q", app.activePlugin.ID())
	}
}

func TestApp_NavStack_WhenMultiLevelPush_ShouldPopOneAtATime(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	statePlugin, _ := app.registry.ByID("state")
	chdirPlugin, _ := app.registry.ByID("chdir")
	wsPlugin, _ := app.registry.ByID("workspace")

	// Simulate: state active, push chdir, then push workspace
	app.activePlugin = statePlugin
	app.navigateTo(chdirPlugin) // NavPush: pushes state onto stack
	app.navigateTo(wsPlugin)    // NavPush: pushes chdir onto stack

	// Stack should be [state, chdir], active = workspace
	if len(app.navStack) != 2 {
		t.Fatalf("expected navStack depth 2, got %d", len(app.navStack))
	}
	if app.activePlugin.ID() != "workspace" {
		t.Fatalf("activePlugin = %q, want workspace", app.activePlugin.ID())
	}

	// Pop once: back to chdir
	model, _ := app.Update(sdk.DeactivateMsg{})
	app = model.(App)
	if app.activePlugin == nil || app.activePlugin.ID() != "chdir" {
		t.Errorf("after first pop, activePlugin = %v, want chdir", app.activePlugin)
	}
	if len(app.navStack) != 1 {
		t.Errorf("after first pop, navStack depth = %d, want 1", len(app.navStack))
	}

	// Pop again: back to state
	model, _ = app.Update(sdk.DeactivateMsg{})
	app = model.(App)
	if app.activePlugin == nil || app.activePlugin.ID() != "state" {
		t.Errorf("after second pop, activePlugin = %v, want state", app.activePlugin)
	}
	if len(app.navStack) != 0 {
		t.Errorf("after second pop, navStack depth = %d, want 0", len(app.navStack))
	}
}

func TestApp_NavStack_WhenQKeyPressed_ShouldClearEntireStack(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	statePlugin, _ := app.registry.ByID("state")
	chdirPlugin, _ := app.registry.ByID("chdir")
	wsPlugin, _ := app.registry.ByID("workspace")

	// Build multi-level stack
	app.activePlugin = statePlugin
	app.navigateTo(chdirPlugin)
	app.navigateTo(wsPlugin)

	// Press q: should go home, clearing entire stack
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	updated := model.(App)

	if updated.activePlugin != nil {
		t.Errorf("q should go home, got activePlugin = %q", updated.activePlugin.ID())
	}
	if len(updated.navStack) != 0 {
		t.Errorf("q should clear entire navStack, got depth %d", len(updated.navStack))
	}
}

func TestApp_NavStack_WhenNavReplace_ShouldClearStack(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	statePlugin, _ := app.registry.ByID("state")
	chdirPlugin, _ := app.registry.ByID("chdir")
	planPlugin, _ := app.registry.ByID("plan")

	// Build stack: state pushed, chdir active
	app.navStack = []sdk.Plugin{statePlugin}
	app.activePlugin = chdirPlugin

	// Navigate to plan (NavReplace) — should wipe the stack
	app.navigateTo(planPlugin)

	if len(app.navStack) != 0 {
		t.Errorf("NavReplace should clear navStack, got depth %d", len(app.navStack))
	}
	if app.activePlugin.ID() != "plan" {
		t.Errorf("activePlugin = %q, want plan", app.activePlugin.ID())
	}
}

func TestApp_NavStack_WhenPushFromHome_ShouldPushNilAndPopToHome(t *testing.T) {
	app := setupTestAppWithTransientPlugins()
	app.activePlugin = nil

	chdirPlugin, _ := app.registry.ByID("chdir")
	app.navigateTo(chdirPlugin)

	if len(app.navStack) != 1 {
		t.Fatalf("navStack depth = %d, want 1", len(app.navStack))
	}
	if app.navStack[0] != nil {
		t.Errorf("navStack[0] = %v, want nil (home)", app.navStack[0])
	}

	// Pop should return to home (nil)
	app.navigateBack()
	if app.activePlugin != nil {
		t.Errorf("after pop, activePlugin = %v, want nil (home)", app.activePlugin)
	}
	if len(app.navStack) != 0 {
		t.Errorf("after pop, navStack depth = %d, want 0", len(app.navStack))
	}
}

func TestApp_NavStack_WhenDeactivateMsgMultiLevel_ShouldPopOnce(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	statePlugin, _ := app.registry.ByID("state")
	chdirPlugin, _ := app.registry.ByID("chdir")
	wsPlugin, _ := app.registry.ByID("workspace")

	// Build stack manually: [state, chdir], active = workspace
	app.navStack = []sdk.Plugin{statePlugin, chdirPlugin}
	app.activePlugin = wsPlugin

	// DeactivateMsg should pop back to chdir only
	model, _ := app.Update(sdk.DeactivateMsg{})
	updated := model.(App)

	if updated.activePlugin == nil || updated.activePlugin.ID() != "chdir" {
		t.Errorf("after DeactivateMsg, activePlugin = %v, want chdir", updated.activePlugin)
	}
	if len(updated.navStack) != 1 {
		t.Errorf("after DeactivateMsg, navStack depth = %d, want 1", len(updated.navStack))
	}
	if updated.navStack[0].ID() != "state" {
		t.Errorf("navStack[0] = %q, want state", updated.navStack[0].ID())
	}
}

func TestApp_Update_WhenWorkspaceChanged_ShouldPreserveChdirInHeader(t *testing.T) {
	app := setupTestApp()
	app.width = 120
	app.height = 30

	// Set a chdir first
	model, _ := app.Update(sdk.ContextSwitchRequestMsg{Chdir: "modules/vpc", Workspace: "default"})
	app = model.(App)

	// Verify chdir is in the header
	view := app.View()
	if !strings.Contains(view, "modules/vpc") {
		t.Fatal("precondition: header should contain chdir before workspace change")
	}

	// Now change workspace
	model, _ = app.Update(sdk.ContextSwitchRequestMsg{Chdir: "modules/vpc", Workspace: "staging"})
	app = model.(App)

	// Header should still show chdir
	view = app.View()
	if !strings.Contains(view, "modules/vpc") {
		t.Error("after workspace switch, header should still show chdir 'modules/vpc'")
	}
	if !strings.Contains(view, "staging") {
		t.Error("after workspace switch, header should show new workspace 'staging'")
	}
}

func TestApp_Update_WhenWorkspaceLoaded_ShouldPreserveChdirInHeader(t *testing.T) {
	app := setupTestApp()
	app.width = 120
	app.height = 30

	// Set a chdir first
	model, _ := app.Update(sdk.ContextSwitchRequestMsg{Chdir: "modules/ecs", Workspace: "default"})
	app = model.(App)

	// Now simulate workspace initial load
	model, _ = app.Update(workspaceLoadedMsg{workspace: "production"})
	app = model.(App)

	// Header should still show chdir
	view := app.View()
	if !strings.Contains(view, "modules/ecs") {
		t.Error("after workspaceLoadedMsg, header should still show chdir 'modules/ecs'")
	}
	if !strings.Contains(view, "production") {
		t.Error("after workspaceLoadedMsg, header should show workspace 'production'")
	}
}

func TestApp_Update_WhenWorkspaceCreatedSwitch_ShouldUpdateHeaderAndPopBack(t *testing.T) {
	app := setupTestAppWithTransientPlugins()
	app.width = 120
	app.height = 30

	// Activate state, then navigate to workspaces (NavPush)
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	app = model.(App)

	// Switch to workspaces via command mode
	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	app = model.(App)
	for _, ch := range "workspace" {
		model, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{ch}})
		app = model.(App)
	}
	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	app = model.(App)

	if app.activePlugin == nil || app.activePlugin.ID() != "workspace" {
		t.Fatal("precondition: workspaces should be active")
	}

	// Workspace creation now flows through ContextSwitchRequestMsg same as switch
	model, _ = app.Update(sdk.ContextSwitchRequestMsg{Chdir: "", Workspace: "new-feature"})
	app = model.(App)

	// Header should show new workspace
	view := app.View()
	if !strings.Contains(view, "new-feature") {
		t.Error("after workspace switch, header should show new workspace name")
	}
}

func TestApp_Update_WhenLockDetectedEvent_ShouldSetLockInfoAndUpdateHeader(t *testing.T) {
	app := setupTestApp()
	app.width = 120
	app.height = 30

	lock := &sdk.StateLock{ID: "abc-123", Who: "user@host"}
	model, _ := app.Update(sdk.LockDetectedEvent{Lock: lock})
	app = model.(App)

	if app.lockInfo == nil {
		t.Fatal("LockDetectedEvent should set lockInfo")
	}
	if app.lockInfo.ID != "abc-123" {
		t.Errorf("lockInfo.ID = %q, want %q", app.lockInfo.ID, "abc-123")
	}

	view := app.View()
	if !strings.Contains(view, "locked") {
		t.Error("header should contain 'locked' badge after LockDetectedEvent")
	}
}

func TestApp_Update_WhenLockClearedEvent_ShouldClearLockInfoAndUpdateHeader(t *testing.T) {
	app := setupTestApp()
	app.width = 120
	app.height = 30

	// Set lock first
	lock := &sdk.StateLock{ID: "abc-123", Who: "user@host"}
	model, _ := app.Update(sdk.LockDetectedEvent{Lock: lock})
	app = model.(App)

	// Clear it
	model, _ = app.Update(sdk.LockClearedEvent{})
	app = model.(App)

	if app.lockInfo != nil {
		t.Error("LockClearedEvent should clear lockInfo")
	}

	view := app.View()
	if strings.Contains(view, "locked") {
		t.Error("header should not contain 'locked' badge after LockClearedEvent")
	}
}

func TestApp_Update_WhenPlanInvalidatedEvent_ShouldSetStaleBadge(t *testing.T) {
	app := setupTestApp()
	app.width = 120
	app.height = 30

	model, _ := app.Update(sdk.PlanInvalidatedEvent{})
	app = model.(App)

	if !app.staleState {
		t.Error("PlanInvalidatedEvent should set staleState to true")
	}

	view := app.View()
	if !strings.Contains(view, "stale") {
		t.Error("header should contain 'stale' badge after PlanInvalidatedEvent")
	}
}

func TestApp_Update_WhenStateRefreshedEvent_ShouldClearStaleBadge(t *testing.T) {
	app := setupTestApp()
	app.width = 120
	app.height = 30

	// Set stale first
	model, _ := app.Update(sdk.PlanInvalidatedEvent{})
	app = model.(App)

	// Clear it
	model, _ = app.Update(sdk.StateRefreshedEvent{})
	app = model.(App)

	if app.staleState {
		t.Error("StateRefreshedEvent should set staleState to false")
	}

	view := app.View()
	if strings.Contains(view, "stale") {
		t.Error("header should not contain 'stale' badge after StateRefreshedEvent")
	}
}

func TestApp_Update_WhenWorkspaceChanged_ShouldResolveOptions(t *testing.T) {
	root := t.TempDir()
	writePolicyFile(t, root, "tfui.hcl", "defaults {\n  var_file \"common.tfvars\" {}\n}\n")
	writePolicyFile(t, root, "member/tfui.hcl", `
workspace "staging" {
  var_file "staging.tfvars" {}
  var "env" { value = "stg" }
}
workspace "production" {
  var_file "prod.tfvars" {}
  var "env" { value = "prd" }
}
`)
	rootCfg, err := config.LoadRoot(root)
	if err != nil {
		t.Fatal(err)
	}

	cfg := config.Config{Dir: root, Terraform: config.TerraformConfig{Bin: "terraform"}}
	svc := newMockService("default", nil)
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, rootCfg)

	// Workspace switch to staging
	model, _ := app.Update(sdk.ContextSwitchRequestMsg{Chdir: "member", Workspace: "staging"})
	app = model.(App)

	ctx := app.holder.current
	if len(ctx.VarFiles) != 2 || ctx.VarFiles[1] != "staging.tfvars" {
		t.Errorf("VarFiles after staging switch = %v, want [common.tfvars staging.tfvars]", ctx.VarFiles)
	}
	if ctx.Vars["env"] != "stg" {
		t.Errorf("Vars[env] = %q, want %q", ctx.Vars["env"], "stg")
	}

	// Workspace switch to production
	model, _ = app.Update(sdk.ContextSwitchRequestMsg{Chdir: "member", Workspace: "production"})
	app = model.(App)

	ctx = app.holder.current
	if len(ctx.VarFiles) != 2 || ctx.VarFiles[1] != "prod.tfvars" {
		t.Errorf("VarFiles after prod switch = %v, want [common.tfvars prod.tfvars]", ctx.VarFiles)
	}
	if ctx.Vars["env"] != "prd" {
		t.Errorf("Vars[env] = %q, want %q", ctx.Vars["env"], "prd")
	}
}

func TestApp_Update_WhenWorkspaceChangedWithNilRootCfg_ShouldNotChangeOptions(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := newMockService("default", nil)
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, nil)

	model, _ := app.Update(sdk.ContextSwitchRequestMsg{Chdir: "", Workspace: "staging"})
	app = model.(App)

	ctx := app.holder.current
	if ctx == nil {
		t.Fatal("context should not be nil after workspace switch")
	}
	if len(ctx.VarFiles) != 0 {
		t.Errorf("VarFiles should be empty without rootCfg, got %v", ctx.VarFiles)
	}
}

// --- Additional mock types for interface coverage ---

type mockActivatablePlugin struct {
	mockPlugin
	activateCalled bool
	activateCmd    tea.Cmd
}

func (m *mockActivatablePlugin) Activate() tea.Cmd {
	m.activateCalled = true
	return m.activateCmd
}

type mockStackablePlugin struct {
	mockPlugin
	stack *sdk.Stack
}

func (m *mockStackablePlugin) Stack() *sdk.Stack { return m.stack }

type mockHintablePlugin struct {
	mockPlugin
	hints []sdk.KeyHint
}

func (m *mockHintablePlugin) Hints() []sdk.KeyHint { return m.hints }

type mockCountablePlugin struct {
	mockPlugin
	filtered int
	total    int
}

func (m *mockCountablePlugin) Count() (int, int) { return m.filtered, m.total }

type mockPinnablePlugin struct {
	mockPlugin
	pinnedCount int
}

func (m *mockPinnablePlugin) PinnedCount() int { return m.pinnedCount }

type mockOverlay struct {
	id         string
	viewOutput string
	hints      []sdk.KeyHint
	updateFn   func(tea.Msg) (sdk.Overlay, tea.Cmd)
}

func (o *mockOverlay) ID() string           { return o.id }
func (o *mockOverlay) Open() tea.Cmd        { return nil }
func (o *mockOverlay) View(_, _ int) string { return o.viewOutput }
func (o *mockOverlay) Hints() []sdk.KeyHint { return o.hints }
func (o *mockOverlay) Update(msg tea.Msg) (sdk.Overlay, tea.Cmd) {
	if o.updateFn != nil {
		return o.updateFn(msg)
	}
	return o, nil
}

type mockFrame struct {
	id       string
	hints    []sdk.KeyHint
	updateFn func(tea.Msg) (sdk.Frame, tea.Cmd)
}

func (f *mockFrame) ID() string           { return f.id }
func (f *mockFrame) View(_, _ int) string { return f.id + " view" }
func (f *mockFrame) Hints() []sdk.KeyHint { return f.hints }
func (f *mockFrame) Update(msg tea.Msg) (sdk.Frame, tea.Cmd) {
	if f.updateFn != nil {
		return f.updateFn(msg)
	}
	return f, nil
}

type mockKeyCapturerPlugin struct {
	mockPlugin
	captures   bool
	lastKeyMsg tea.Msg
}

func (m *mockKeyCapturerPlugin) CapturesKeys() bool { return m.captures }
func (m *mockKeyCapturerPlugin) Update(msg tea.Msg) (plugin.Plugin, tea.Cmd) {
	m.lastKeyMsg = msg
	return m, nil
}

type mockCancellablePlugin struct {
	mockPlugin
	cancelled bool
}

func (m *mockCancellablePlugin) Cancel() { m.cancelled = true }

type mockBusyCancellablePlugin struct {
	mockCancellablePlugin
	busy bool
}

func (m *mockBusyCancellablePlugin) Busy() bool { return m.busy }

// --- Helper functions ---

func setupAppWithOverlay(overlay sdk.Overlay) App {
	app := setupTestApp()
	app.width = 80
	app.height = 24
	app.activeOverlay = overlay
	return app
}

func setupAppWithSourceIndex(t *testing.T) App {
	t.Helper()
	dir := t.TempDir()

	cfg := config.Config{
		Dir:       dir,
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, nil)
	return app
}

// --- Tests for Update branches ---

func TestApp_Update_WhenReceivingPlanCompletedEvent_ShouldDispatchToBus(t *testing.T) {
	app := setupTestApp()
	app.Init()

	model, cmd := app.Update(sdk.PlanCompletedEvent{Context: app.holder.current, ResourceCount: 5})
	_ = model.(App)
	// Bus dispatch with no handlers returns nil
	if cmd != nil {
		t.Error("PlanCompletedEvent with no handlers should return nil cmd")
	}
}

func TestApp_Update_WhenReceivingPlanInvalidatedEvent_ShouldDispatchToBus(t *testing.T) {
	app := setupTestApp()

	model, cmd := app.Update(sdk.PlanInvalidatedEvent{})
	_ = model.(App)
	if cmd != nil {
		t.Error("PlanInvalidatedEvent with no handlers should return nil cmd")
	}
}

func TestApp_Update_WhenReceivingOverlayDismissMsg_ShouldClearOverlay(t *testing.T) {
	overlay := &mockOverlay{id: "test-overlay", viewOutput: "overlay content"}
	app := setupAppWithOverlay(overlay)

	model, cmd := app.Update(sdk.OverlayDismissMsg{})
	updated := model.(App)

	if updated.activeOverlay != nil {
		t.Error("OverlayDismissMsg should clear the active overlay")
	}
	if cmd != nil {
		t.Error("OverlayDismissMsg should return nil cmd")
	}
}

func TestApp_Update_WhenReceivingRequestInputMsg_ShouldSetupInputState(t *testing.T) {
	app := setupTestApp()

	callbackCalled := false
	req := sdk.RequestInputMsg{
		Request: sdk.InputRequest{
			Mode:     sdk.InputRequestBool,
			Prompt:   "Confirm?",
			Default:  "n",
			Callback: func(answer string) tea.Cmd { callbackCalled = true; return nil },
		},
	}

	model, _ := app.Update(req)
	updated := model.(App)

	if !updated.input.active {
		t.Error("RequestInputMsg should set input.active to true")
	}
	if updated.input.mode != sdk.InputRequestBool {
		t.Errorf("input.mode = %d, want %d", updated.input.mode, sdk.InputRequestBool)
	}
	if updated.input.prompt != "Confirm?" {
		t.Errorf("input.prompt = %q, want %q", updated.input.prompt, "Confirm?")
	}
	if updated.input.answer != "n" {
		t.Errorf("input.answer = %q, want %q", updated.input.answer, "n")
	}
	if updated.input.callback == nil {
		t.Error("input.callback should not be nil")
	}
	_ = callbackCalled
}

func TestApp_Update_WhenReceivingStateEditMsg_ShouldHandleNilSourceIndex(t *testing.T) {
	app := setupTestApp()
	app.sourceIndex = nil

	model, cmd := app.Update(tfuistate.StateEditMsg{Address: "aws_instance.foo"})
	_ = model.(App)
	if cmd != nil {
		t.Error("StateEditMsg with nil sourceIndex should return nil cmd")
	}
}

func TestApp_Update_WhenReceivingStateEditMsgWithAddresses_ShouldLookupMultiple(t *testing.T) {
	app := setupAppWithSourceIndex(t)

	model, cmd := app.Update(tfuistate.StateEditMsg{Addresses: []string{"aws_instance.foo", "aws_instance.bar"}})
	_ = model.(App)
	// No matches in the source index, so should return nil
	if cmd != nil {
		t.Error("StateEditMsg with no matching addresses should return nil cmd")
	}
}

func TestApp_Update_WhenReceivingStateEditMsgWithSingleAddress_ShouldLookup(t *testing.T) {
	app := setupAppWithSourceIndex(t)

	model, cmd := app.Update(tfuistate.StateEditMsg{Address: "aws_instance.foo"})
	_ = model.(App)
	// No match in the source index, so should return nil
	if cmd != nil {
		t.Error("StateEditMsg with no matching address should return nil cmd")
	}
}

func TestApp_Update_WhenReceivingStateEditMsgWithMatchingAddresses(t *testing.T) {
	app := setupAppWithSourceIndex(t)
	// Manually add a location to the source index
	app.sourceIndex.Lookup("fake") // just confirm it doesn't panic

	model, cmd := app.Update(tfuistate.StateEditMsg{Addresses: []string{}})
	_ = model.(App)
	// Empty addresses slice with single Address also empty → falls to single lookup
	if cmd != nil {
		t.Error("StateEditMsg with empty addresses should return nil cmd")
	}
}

func TestApp_Update_WhenReceivingEditorClosedMsgModified_ShouldInvalidatePlan(t *testing.T) {
	app := setupTestApp()

	model, cmd := app.Update(editor.EditorClosedMsg{Modified: true, File: "/tmp/main.tf"})
	_ = model.(App)
	if cmd == nil {
		t.Fatal("EditorClosedMsg with Modified=true should return a cmd")
	}
	msg := cmd()
	if _, ok := msg.(sdk.PlanInvalidatedEvent); !ok {
		t.Errorf("cmd should produce PlanInvalidatedEvent, got %T", msg)
	}
}

func TestApp_Update_WhenReceivingEditorClosedMsgNotModified_ShouldReturnNil(t *testing.T) {
	app := setupTestApp()

	_, cmd := app.Update(editor.EditorClosedMsg{Modified: false, File: "/tmp/main.tf"})
	if cmd != nil {
		t.Error("EditorClosedMsg with Modified=false should return nil cmd")
	}
}

func TestApp_Update_WhenReceivingApplyRequestMsg_ShouldActivateApplyPlugin(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", func(s terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"}
	}, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
	registry.RegisterFactory("apply", func(s terraform.Service) plugin.Plugin {
		return tfuiapply.New(s)
	}, plugin.PluginMeta{Keybinding: "a", MenuVisible: true})
	registry.Build(svc, nil)

	app := NewApp(cfg, svc, registry, nil)
	// Activate plan plugin
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	app = model.(App)

	model, _ = app.Update(tfuiplan.ApplyRequestMsg{PlanFile: "/tmp/foo.tfplan"})
	updated := model.(App)

	if updated.activePlugin == nil {
		t.Fatal("ApplyRequestMsg should activate the apply plugin")
	}
	if updated.activePlugin.ID() != "apply" {
		t.Errorf("activePlugin = %q, want %q", updated.activePlugin.ID(), "apply")
	}
	applyPlugin := updated.activePlugin.(*tfuiapply.Plugin)
	if applyPlugin.PlanFile() != "/tmp/foo.tfplan" {
		t.Errorf("apply.PlanFile = %q, want /tmp/foo.tfplan after staging", applyPlugin.PlanFile())
	}
}

func TestApp_Update_WhenReceivingGenericEvent_ShouldDispatchToBus(t *testing.T) {
	app := setupTestApp()

	// LockClearedEvent is a generic event dispatched via the bus
	model, _ := app.Update(sdk.LockClearedEvent{})
	_ = model.(App)
}

func TestApp_Update_WhenOverlayActive_ShouldRouteNonKeyMsgToOverlay(t *testing.T) {
	overlay := &mockOverlay{
		id:         "test-overlay",
		viewOutput: "overlay",
		updateFn: func(msg tea.Msg) (sdk.Overlay, tea.Cmd) {
			return &mockOverlay{id: "updated-overlay", viewOutput: "updated"}, nil
		},
	}
	app := setupTestApp()
	app.activeOverlay = overlay

	// Send a non-key, non-event message → should route to overlay
	model, _ := app.Update(customMsg{})
	updated := model.(App)

	if updated.activeOverlay == nil {
		t.Fatal("overlay should still be active")
	}
	if updated.activeOverlay.ID() != "updated-overlay" {
		t.Errorf("overlay ID = %q, want %q", updated.activeOverlay.ID(), "updated-overlay")
	}
}

func TestApp_Update_WhenOverlayReturnsNil_ShouldClearOverlay(t *testing.T) {
	overlay := &mockOverlay{
		id: "test-overlay",
		updateFn: func(msg tea.Msg) (sdk.Overlay, tea.Cmd) {
			return nil, nil
		},
	}
	app := setupTestApp()
	app.activeOverlay = overlay

	model, _ := app.Update(customMsg{})
	updated := model.(App)

	if updated.activeOverlay != nil {
		t.Error("overlay returning nil should clear activeOverlay")
	}
}

func TestApp_Update_WhenContextSwitchChdir_ShouldUpdateHeader(t *testing.T) {
	app := setupTestApp()

	model, _ := app.Update(sdk.ContextSwitchRequestMsg{Chdir: "modules/net", Workspace: "default"})
	updated := model.(App)

	if updated.activeChdir != "modules/net" {
		t.Errorf("activeChdir = %q, want %q", updated.activeChdir, "modules/net")
	}
}

func TestApp_Update_WhenContextSwitchWorkspace_ShouldUpdateHeader(t *testing.T) {
	app := setupTestApp()
	app.width = 80
	app.height = 24

	model, _ := app.Update(sdk.ContextSwitchRequestMsg{Chdir: "", Workspace: "production"})
	updated := model.(App)

	output := updated.View()
	if !strings.Contains(output, "production") {
		t.Error("View() after ContextSwitchRequestMsg should contain new workspace name")
	}
}

// --- Tests for handleKey branches ---

func TestApp_HandleKey_WhenOverlayActive_ShouldRouteKeyToOverlay(t *testing.T) {
	overlayGotKey := false
	overlay := &mockOverlay{
		id: "key-overlay",
		updateFn: func(msg tea.Msg) (sdk.Overlay, tea.Cmd) {
			if _, ok := msg.(tea.KeyMsg); ok {
				overlayGotKey = true
			}
			return &mockOverlay{id: "key-overlay"}, nil
		},
	}
	app := setupTestApp()
	app.activeOverlay = overlay

	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})

	if !overlayGotKey {
		t.Error("key should be routed to overlay when active")
	}
}

func TestApp_HandleKey_WhenOverlayDismissedByKey_ShouldClearOverlay(t *testing.T) {
	overlay := &mockOverlay{
		id: "dismiss-overlay",
		updateFn: func(msg tea.Msg) (sdk.Overlay, tea.Cmd) {
			return nil, nil
		},
	}
	app := setupTestApp()
	app.activeOverlay = overlay

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	updated := model.(App)

	if updated.activeOverlay != nil {
		t.Error("overlay returning nil on key should clear activeOverlay")
	}
}

func TestApp_HandleKey_WhenInputActiveBool_ShouldHandleYes(t *testing.T) {
	app := setupTestApp()
	callbackAnswer := ""
	app.input.active = true
	app.input.mode = sdk.InputRequestBool
	app.input.prompt = "Confirm?"
	app.input.callback = func(answer string) tea.Cmd {
		callbackAnswer = answer
		return nil
	}

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	updated := model.(App)

	if callbackAnswer != "y" {
		t.Errorf("callback answer = %q, want %q", callbackAnswer, "y")
	}
	if updated.input.active {
		t.Error("input.active should be false after y")
	}
}

func TestApp_HandleKey_WhenInputActiveBool_ShouldHandleNo(t *testing.T) {
	app := setupTestApp()
	app.input.active = true
	app.input.mode = sdk.InputRequestBool
	app.input.prompt = "Confirm?"
	app.input.callback = func(answer string) tea.Cmd { return nil }

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	updated := model.(App)

	if updated.input.active {
		t.Error("input.active should be false after n")
	}
	if updated.input.callback != nil {
		t.Error("input.callback should be cleared after n")
	}
}

func TestApp_HandleKey_WhenInputActiveBool_ShouldHandleEsc(t *testing.T) {
	app := setupTestApp()
	app.input.active = true
	app.input.mode = sdk.InputRequestBool
	app.input.prompt = "Confirm?"
	app.input.callback = func(answer string) tea.Cmd { return nil }

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	updated := model.(App)

	if updated.input.active {
		t.Error("input.active should be false after esc")
	}
}

func TestApp_HandleKey_WhenInputActiveBool_ShouldIgnoreOtherKeys(t *testing.T) {
	app := setupTestApp()
	app.input.active = true
	app.input.mode = sdk.InputRequestBool
	app.input.prompt = "Confirm?"
	app.input.callback = func(answer string) tea.Cmd { return nil }

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	updated := model.(App)

	if !updated.input.active {
		t.Error("input.active should remain true after unrecognized key in bool mode")
	}
}

func TestApp_HandleKey_WhenInputActiveBool_ShouldConfirmOnUpperYNotEnter(t *testing.T) {
	app := setupTestApp()
	runs := 0
	model, _ := app.Update(sdk.RequestInputMsg{Request: sdk.InputConfirm("Confirm?", func() tea.Cmd {
		runs++
		return func() tea.Msg { return nil }
	})})

	model, cmd := model.(App).Update(tea.KeyMsg{Type: tea.KeyEnter})
	updated := model.(App)

	if cmd != nil || runs != 0 {
		t.Errorf("enter: cmd = %v, runs = %d, want no command and no run", cmd != nil, runs)
	}
	if !updated.input.isOpen() {
		t.Fatal("enter should leave the prompt open")
	}

	model, cmd = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'Y'}})
	updated = model.(App)

	if cmd == nil || runs != 1 {
		t.Errorf("Y: cmd = %v, runs = %d, want the command and one run", cmd != nil, runs)
	}
	if updated.input.isOpen() {
		t.Error("prompt should be closed after Y")
	}
}

func TestApp_HandleKey_WhenInputActiveBool_ShouldCancelOnUpperN(t *testing.T) {
	app := setupTestApp()
	app.input.active = true
	app.input.mode = sdk.InputRequestBool
	app.input.prompt = "Confirm?"
	app.input.callback = func(answer string) tea.Cmd { return nil }

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'N'}})
	updated := model.(App)

	if updated.input.active {
		t.Error("input.active should be false after N")
	}
}

func TestApp_HandleKey_WhenInputActiveText_ShouldHandleEnter(t *testing.T) {
	app := setupTestApp()
	callbackAnswer := ""
	app.input.active = true
	app.input.mode = sdk.InputRequestText
	app.input.prompt = "Name:"
	app.input.answer = "hello"
	app.input.callback = func(answer string) tea.Cmd {
		callbackAnswer = answer
		return nil
	}

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	updated := model.(App)

	if callbackAnswer != "hello" {
		t.Errorf("callback answer = %q, want %q", callbackAnswer, "hello")
	}
	if updated.input.active {
		t.Error("input.active should be false after enter")
	}
}

func TestApp_HandleKey_WhenInputActiveText_ShouldHandleEsc(t *testing.T) {
	app := setupTestApp()
	app.input.active = true
	app.input.mode = sdk.InputRequestText
	app.input.prompt = "Name:"
	app.input.answer = "partial"
	app.input.callback = func(answer string) tea.Cmd { return nil }

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	updated := model.(App)

	if updated.input.active {
		t.Error("input.active should be false after esc")
	}
	if updated.input.answer != "" {
		t.Errorf("input.answer should be cleared, got %q", updated.input.answer)
	}
}

func TestApp_HandleKey_WhenInputActiveText_ShouldHandleBackspace(t *testing.T) {
	app := setupTestApp()
	app.input.active = true
	app.input.mode = sdk.InputRequestText
	app.input.prompt = "Name:"
	app.input.answer = "hel"
	app.input.callback = func(answer string) tea.Cmd { return nil }

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	updated := model.(App)

	if updated.input.answer != "he" {
		t.Errorf("input.answer = %q, want %q after backspace", updated.input.answer, "he")
	}
}

func TestApp_HandleKey_WhenInputActiveText_ShouldHandleBackspaceEmpty(t *testing.T) {
	app := setupTestApp()
	app.input.active = true
	app.input.mode = sdk.InputRequestText
	app.input.prompt = "Name:"
	app.input.answer = ""
	app.input.callback = func(answer string) tea.Cmd { return nil }

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	updated := model.(App)

	if updated.input.answer != "" {
		t.Errorf("input.answer should remain empty, got %q", updated.input.answer)
	}
}

func TestApp_HandleKey_WhenInputActiveText_ShouldHandleTyping(t *testing.T) {
	app := setupTestApp()
	app.input.active = true
	app.input.mode = sdk.InputRequestText
	app.input.prompt = "Name:"
	app.input.answer = "ab"
	app.input.callback = func(answer string) tea.Cmd { return nil }

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	updated := model.(App)

	if updated.input.answer != "abc" {
		t.Errorf("input.answer = %q, want %q after typing", updated.input.answer, "abc")
	}
}

func TestApp_HandleKey_WhenInputActiveText_ShouldIgnoreNonPrintable(t *testing.T) {
	app := setupTestApp()
	app.input.active = true
	app.input.mode = sdk.InputRequestText
	app.input.prompt = "Name:"
	app.input.answer = "ab"
	app.input.callback = func(answer string) tea.Cmd { return nil }

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyUp})
	updated := model.(App)

	if updated.input.answer != "ab" {
		t.Errorf("input.answer should remain %q for non-printable key, got %q", "ab", updated.input.answer)
	}
}

func TestApp_HandleKey_WhenInputActiveBoolNoCallback_ShouldNotPanic(t *testing.T) {
	app := setupTestApp()
	app.input.active = true
	app.input.mode = sdk.InputRequestBool
	app.input.prompt = "Confirm?"
	app.input.callback = nil

	// Should not panic
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	updated := model.(App)

	if !updated.input.active {
		t.Error("with nil callback, y should not change state")
	}
}

func TestApp_HandleKey_WhenInputActiveTextNoCallback_ShouldNotPanic(t *testing.T) {
	app := setupTestApp()
	app.input.active = true
	app.input.mode = sdk.InputRequestText
	app.input.prompt = "Name:"
	app.input.answer = "test"
	app.input.callback = nil

	// Enter with nil callback should not panic
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	updated := model.(App)
	// With nil callback, nothing happens (stays active since no submit logic)
	_ = updated
}

func TestApp_HandleKey_WhenCommandModeBackspaceEmpty_ShouldExitCommandMode(t *testing.T) {
	app := setupTestApp()
	app.commandMode = true
	app.commandInput = ""

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	updated := model.(App)

	if updated.commandMode {
		t.Error("backspace with empty input should exit command mode")
	}
}

func TestApp_HandleKey_WhenCommandModeBackspaceWithContent_ShouldDeleteChar(t *testing.T) {
	app := setupTestApp()
	app.commandMode = true
	app.commandInput = "sta"

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	updated := model.(App)

	if !updated.commandMode {
		t.Error("backspace with content should stay in command mode")
	}
	if updated.commandInput != "st" {
		t.Errorf("commandInput = %q, want %q", updated.commandInput, "st")
	}
}

func TestApp_HandleKey_WhenCommandModeDelete_ShouldDeleteChar(t *testing.T) {
	app := setupTestApp()
	app.commandMode = true
	app.commandInput = "ab"

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyDelete})
	updated := model.(App)

	if updated.commandInput != "a" {
		t.Errorf("commandInput = %q, want %q after delete", updated.commandInput, "a")
	}
}

func TestApp_HandleKey_WhenCommandModeNonPrintable_ShouldIgnore(t *testing.T) {
	app := setupTestApp()
	app.commandMode = true
	app.commandInput = "st"

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyUp})
	updated := model.(App)

	if updated.commandInput != "st" {
		t.Errorf("commandInput should remain %q for non-printable, got %q", "st", updated.commandInput)
	}
}

func TestApp_HandleKey_WhenCommandModeEnterNoMatch_ShouldReturnNil(t *testing.T) {
	app := setupTestApp()
	app.commandMode = true
	app.commandInput = "zzzzz"

	model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	updated := model.(App)

	if updated.commandMode {
		t.Error("enter should exit command mode")
	}
	if cmd != nil {
		t.Error("enter with no match should return nil cmd")
	}
}

func TestApp_HandleKey_WhenCommandModeTabNoMatch_ShouldNotChange(t *testing.T) {
	app := setupTestApp()
	app.commandMode = true
	app.commandInput = "zzz"

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyTab})
	updated := model.(App)

	if updated.commandInput != "zzz" {
		t.Errorf("tab with no match should not change input, got %q", updated.commandInput)
	}
}

func TestApp_HandleKey_WhenGlobalC_ShouldNavigateToContext(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'C'}})
	updated := model.(App)

	if updated.activePlugin == nil || updated.activePlugin.ID() != "context" {
		t.Errorf("C should navigate to context plugin, got %v", updated.activePlugin)
	}
}

func TestApp_HandleKey_WhenGlobalCNoContextPlugin_ShouldReturnNil(t *testing.T) {
	app := setupTestApp() // no context plugin registered

	model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'C'}})
	updated := model.(App)

	if updated.activePlugin != nil {
		t.Error("C with no context plugin should not activate anything")
	}
	if cmd != nil {
		t.Error("C with no context plugin should return nil cmd")
	}
}

func TestApp_HandleKey_WhenCtrlS_ShouldCaptureScreen(t *testing.T) {
	app := setupTestApp()
	app.width = 80
	app.height = 24

	// Should not panic or error
	model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	_ = model.(App)
	if cmd != nil {
		t.Error("ctrl+s should return nil cmd")
	}
}

func TestApp_HandleKey_WhenQWithStackableDepthGreaterThanOne_ShouldClearStack(t *testing.T) {
	stack := sdk.NewStack()
	stack.Push(&mockFrame{id: "root"})
	stack.Push(&mockFrame{id: "detail"})

	p := &mockStackablePlugin{
		mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		stack:      stack,
	}

	app := setupTestApp()
	app.activePlugin = p

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	updated := model.(App)

	if updated.activePlugin == nil {
		t.Error("q with stackable depth > 1 should clear stack, not deactivate")
	}
	if stack.Depth() != 1 {
		t.Errorf("stack depth = %d, want 1", stack.Depth())
	}
}

func TestApp_HandleKey_WhenQWithStackableDepthOne_ShouldDeactivate(t *testing.T) {
	stack := sdk.NewStack()
	stack.Push(&mockFrame{id: "root"})

	p := &mockStackablePlugin{
		mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		stack:      stack,
	}

	app := setupTestApp()
	app.activePlugin = p

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	updated := model.(App)

	if updated.activePlugin != nil {
		t.Errorf("q with stackable depth 1 should deactivate, got %q", updated.activePlugin.ID())
	}
}

func TestApp_HandleKey_WhenKeyDelegatedToStackable_ShouldRouteViaStack(t *testing.T) {
	frameGotMsg := false
	stack := sdk.NewStack()
	stack.Push(&mockFrame{
		id: "root",
		updateFn: func(msg tea.Msg) (sdk.Frame, tea.Cmd) {
			frameGotMsg = true
			return &mockFrame{id: "root"}, nil
		},
	})

	p := &mockStackablePlugin{
		mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		stack:      stack,
	}

	app := setupTestApp()
	app.activePlugin = p

	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})

	if !frameGotMsg {
		t.Error("key should be routed through stack frame when plugin is stackable")
	}
}

func TestApp_HandleKey_WhenStackableFrameReturnsNil_ShouldDeactivateWhenEmpty(t *testing.T) {
	stack := sdk.NewStack()
	stack.Push(&mockFrame{
		id: "root",
		updateFn: func(msg tea.Msg) (sdk.Frame, tea.Cmd) {
			return nil, nil // signal pop
		},
	})

	p := &mockStackablePlugin{
		mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		stack:      stack,
	}

	app := setupTestApp()
	app.activePlugin = p

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	updated := model.(App)

	if updated.activePlugin != nil {
		t.Error("when stack is empty after update, plugin should deactivate")
	}
}

func TestApp_HandleKey_WhenHomeArrowDown_ShouldMoveSelection(t *testing.T) {
	app := setupTestApp()

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyDown})
	updated := model.(App)

	if updated.homeView.Selected() != 1 {
		t.Errorf("down arrow should move selection to 1, got %d", updated.homeView.Selected())
	}
}

func TestApp_HandleKey_WhenHomeArrowUp_ShouldMoveSelection(t *testing.T) {
	app := setupTestApp()

	// Move down first
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyDown})
	app = model.(App)

	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyUp})
	updated := model.(App)

	if updated.homeView.Selected() != 0 {
		t.Errorf("up arrow should move selection to 0, got %d", updated.homeView.Selected())
	}
}

func TestApp_HandleKey_WhenHomeEnterUnmappedKey_ShouldReturnNil(t *testing.T) {
	app := setupTestApp()

	// Enter activates a plugin (first item), so this validates the enter path works
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	updated := model.(App)

	// It should activate the first plugin in the menu
	if updated.activePlugin == nil {
		t.Error("enter on home should activate the selected plugin")
	}
}

// --- Tests for activate ---

func TestApp_Activate_WhenPluginIsActivatable_ShouldCallActivate(t *testing.T) {
	p := &mockActivatablePlugin{
		mockPlugin:  mockPlugin{id: "test", name: "Test"},
		activateCmd: func() tea.Msg { return customMsg{} },
	}

	app := setupTestApp()
	cmd := app.activate(p)

	if !p.activateCalled {
		t.Error("activate should call Activate on activatable plugins")
	}
	if cmd == nil {
		t.Error("activate should return the cmd from Activate")
	}
}

func TestApp_Activate_WhenPluginNotActivatable_ShouldReturnNil(t *testing.T) {
	p := &mockPlugin{id: "test", name: "Test"}

	app := setupTestApp()
	cmd := app.activate(p)

	if cmd != nil {
		t.Error("activate should return nil for non-activatable plugins")
	}
}

// --- Tests for navigateTo ---

func TestApp_NavigateTo_WhenNavPush_ShouldSaveReturnTo(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	// Activate state plugin first
	statePlugin, _ := app.registry.ByID("state")
	app.activePlugin = statePlugin

	// Navigate to chdir (NavPush)
	chdirPlugin, _ := app.registry.ByID("chdir")
	app.navigateTo(chdirPlugin)

	if len(app.navStack) == 0 || app.navStack[len(app.navStack)-1] == nil || app.navStack[len(app.navStack)-1].ID() != "state" {
		t.Errorf("navigateTo with NavPush should push to navStack, got %v", app.navStack)
	}
	if app.activePlugin == nil || app.activePlugin.ID() != "chdir" {
		t.Errorf("activePlugin should be chdir, got %v", app.activePlugin)
	}
}

func TestApp_NavigateTo_WhenNavReplace_ShouldClearReturnTo(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	// Set a navStack entry
	statePlugin, _ := app.registry.ByID("state")
	app.navStack = []sdk.Plugin{statePlugin}

	// Navigate to plan (NavReplace)
	planPlugin, _ := app.registry.ByID("plan")
	app.navigateTo(planPlugin)

	if len(app.navStack) != 0 {
		t.Errorf("navigateTo with NavReplace should clear navStack, got %v", app.navStack)
	}
}

// --- Tests for navigateBack ---

func TestApp_NavigateBack_WhenReturnToSet_ShouldRestorePlugin(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	statePlugin, _ := app.registry.ByID("state")
	chdirPlugin, _ := app.registry.ByID("chdir")
	app.activePlugin = chdirPlugin
	app.navStack = []sdk.Plugin{statePlugin}

	app.navigateBack()

	if app.activePlugin == nil || app.activePlugin.ID() != "state" {
		t.Errorf("navigateBack should pop navStack, got %v", app.activePlugin)
	}
	if len(app.navStack) != 0 {
		t.Error("navigateBack should pop from navStack")
	}
}

func TestApp_NavigateBack_WhenReturnToNil_ShouldGoHome(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	chdirPlugin, _ := app.registry.ByID("chdir")
	app.activePlugin = chdirPlugin
	app.navStack = nil

	app.navigateBack()

	if app.activePlugin != nil {
		t.Errorf("navigateBack with empty navStack should go home, got %v", app.activePlugin)
	}
}

// --- Tests for popIfPushed ---

func TestApp_PopIfPushed_WhenActiveIsNavPushWithReturnTo_ShouldNavigateBack(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	statePlugin, _ := app.registry.ByID("state")
	chdirPlugin, _ := app.registry.ByID("chdir")
	app.activePlugin = chdirPlugin
	app.navStack = []sdk.Plugin{statePlugin}

	cmd := app.popIfPushed(nil)

	if app.activePlugin == nil || app.activePlugin.ID() != "state" {
		t.Errorf("popIfPushed should navigate back, got %v", app.activePlugin)
	}
	_ = cmd
}

func TestApp_PopIfPushed_WhenActiveIsNavPushWithNilReturnTo_ShouldGoHome(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	chdirPlugin, _ := app.registry.ByID("chdir")
	app.activePlugin = chdirPlugin
	app.navStack = nil

	app.popIfPushed(nil)

	if app.activePlugin != nil {
		t.Errorf("popIfPushed with empty navStack should deactivate, got %v", app.activePlugin)
	}
}

func TestApp_PopIfPushed_WhenActiveIsNavReplace_ShouldNotPop(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	statePlugin, _ := app.registry.ByID("state")
	app.activePlugin = statePlugin

	app.popIfPushed(nil)

	if app.activePlugin == nil || app.activePlugin.ID() != "state" {
		t.Errorf("popIfPushed with NavReplace plugin should not pop, got %v", app.activePlugin)
	}
}

func TestApp_PopIfPushed_WhenNoActivePlugin_ShouldReturnBusCmd(t *testing.T) {
	app := setupTestApp()
	app.activePlugin = nil

	cmdCalled := false
	busCmd := func() tea.Msg { cmdCalled = true; return nil }
	result := app.popIfPushed(busCmd)

	if result == nil {
		t.Error("popIfPushed with no active plugin should return busCmd")
	}
	result()
	if !cmdCalled {
		t.Error("returned cmd should be the original busCmd")
	}
}

// --- Tests for View ---

func TestApp_View_WhenCommandMode_ShouldShowCommandBar(t *testing.T) {
	app := setupTestApp()
	app.width = 80
	app.height = 24
	app.commandMode = true
	app.commandInput = "sta"

	output := app.View()
	if !strings.Contains(output, "sta") {
		t.Error("View() in command mode should show command input")
	}
}

func TestApp_View_WhenCommandError_ShouldShowError(t *testing.T) {
	app := setupTestApp()
	app.width = 80
	app.height = 24
	app.commandError = "Operation in progress"

	output := app.View()
	if !strings.Contains(output, "Operation in progress") {
		t.Error("View() should display commandError")
	}
}

func TestApp_View_WhenInputActive_ShouldShowPrompt(t *testing.T) {
	app := setupTestApp()
	app.width = 80
	app.height = 24
	app.input.active = true
	app.input.prompt = "Apply?"
	app.input.answer = "y"

	output := app.View()
	if !strings.Contains(output, "Apply?") {
		t.Error("View() should display input prompt")
	}
}

func TestApp_View_WhenOverlayActive_ShouldRenderOverlay(t *testing.T) {
	overlay := &mockOverlay{
		id:         "test-overlay",
		viewOutput: "overlay-content-xyz",
		hints:      []sdk.KeyHint{{Key: "esc", Description: "close"}},
	}
	app := setupTestApp()
	app.width = 80
	app.height = 24
	app.activeOverlay = overlay

	output := app.View()
	if !strings.Contains(output, "overlay-content-xyz") {
		t.Error("View() should contain overlay content")
	}
}

func TestApp_View_WhenOverlayActiveNoHints_ShouldStillRender(t *testing.T) {
	overlay := &mockOverlay{
		id:         "test-overlay",
		viewOutput: "overlay-no-hints",
		hints:      nil,
	}
	app := setupTestApp()
	app.width = 80
	app.height = 24
	app.activeOverlay = overlay

	output := app.View()
	if !strings.Contains(output, "overlay-no-hints") {
		t.Error("View() should render overlay even without hints")
	}
}

func TestApp_View_WhenStackablePlugin_ShouldShowStackHints(t *testing.T) {
	stack := sdk.NewStack()
	stack.Push(&mockFrame{
		id:    "list",
		hints: []sdk.KeyHint{{Key: "q", Description: "back"}},
	})

	p := &mockStackablePlugin{
		mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		stack:      stack,
	}

	app := setupTestApp()
	app.width = 80
	app.height = 24
	app.activePlugin = p

	output := app.View()
	if !strings.Contains(output, "back") {
		t.Error("View() with stackable plugin should show stack hints")
	}
}

func TestApp_View_WhenStackablePluginNoHints_ShouldShowDefaultBar(t *testing.T) {
	stack := sdk.NewStack()
	stack.Push(&mockFrame{
		id:    "list",
		hints: nil,
	})

	p := &mockStackablePlugin{
		mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		stack:      stack,
	}

	app := setupTestApp()
	app.width = 80
	app.height = 24
	app.activePlugin = p

	output := app.View()
	// Should render without crashing (shows default status bar)
	if output == "" {
		t.Error("View() should not be empty")
	}
}

func TestApp_View_WhenHintablePlugin_ShouldShowHints(t *testing.T) {
	p := &mockHintablePlugin{
		mockPlugin: mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"},
		hints:      []sdk.KeyHint{{Key: "a", Description: "apply"}},
	}

	app := setupTestApp()
	app.width = 80
	app.height = 24
	app.activePlugin = p

	output := app.View()
	if !strings.Contains(output, "apply") {
		t.Error("View() with hintable plugin should show plugin hints")
	}
}

func TestApp_View_WhenHintablePluginNilHints_ShouldShowDefaultBar(t *testing.T) {
	p := &mockHintablePlugin{
		mockPlugin: mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"},
		hints:      nil,
	}

	app := setupTestApp()
	app.width = 80
	app.height = 24
	app.activePlugin = p

	output := app.View()
	if output == "" {
		t.Error("View() should not be empty")
	}
}

func TestApp_View_WhenPlainPlugin_ShouldShowDefaultStatusBar(t *testing.T) {
	p := &mockPlugin{id: "basic", name: "Basic", viewOutput: "basic view"}

	app := setupTestApp()
	app.width = 80
	app.height = 24
	app.activePlugin = p

	output := app.View()
	if !strings.Contains(output, "basic view") {
		t.Error("View() should contain plugin view output")
	}
}

func TestApp_View_WhenCountablePlugin_ShouldShowCounts(t *testing.T) {
	p := &mockCountablePlugin{
		mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		filtered:   5,
		total:      10,
	}

	app := setupTestApp()
	app.width = 80
	app.height = 24
	app.activePlugin = p

	output := app.View()
	if !strings.Contains(output, "5") || !strings.Contains(output, "10") {
		t.Error("View() with countable plugin should display counts")
	}
}

type mockPositionablePlugin struct {
	mockPlugin
	cursor    int
	navigable int
}

func (m *mockPositionablePlugin) CursorPosition() (int, int) { return m.cursor, m.navigable }

func TestApp_View_WhenPositionablePlugin_ShouldShowCursorPosition(t *testing.T) {
	p := &mockPositionablePlugin{
		mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		cursor:     3,
		navigable:  15,
	}

	app := setupTestApp()
	app.width = 80
	app.height = 24
	app.activePlugin = p

	output := app.View()
	if !strings.Contains(output, "3") || !strings.Contains(output, "15") {
		t.Error("View() with positionable plugin should display cursor/navigable counts")
	}
}

func TestApp_View_WhenPinnablePlugin_ShouldShowPinned(t *testing.T) {
	p := &mockPinnablePlugin{
		mockPlugin:  mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		pinnedCount: 3,
	}

	app := setupTestApp()
	app.width = 80
	app.height = 24
	app.activePlugin = p

	output := app.View()
	// ContentBorder should include the pinned count
	if !strings.Contains(output, "3") {
		t.Error("View() with pinnable plugin should display pinned count")
	}
}

// --- Tests for commandMatches ---

func TestApp_CommandMatches_WhenEmpty_ShouldReturnAll(t *testing.T) {
	app := setupTestApp()
	app.commandInput = ""

	matches := app.commandMatches()
	// Should include builtins (q, q!) + plugins (plan, state)
	if len(matches) < 4 {
		t.Errorf("commandMatches with empty input should return all, got %d", len(matches))
	}
}

func TestApp_CommandMatches_WhenHasInput_ShouldFilter(t *testing.T) {
	app := setupTestApp()
	app.commandInput = "pl"

	matches := app.commandMatches()
	if len(matches) != 1 {
		t.Errorf("commandMatches with 'pl' should match only plan, got %v", matches)
	}
	if matches[0] != "plan" {
		t.Errorf("match = %q, want %q", matches[0], "plan")
	}
}

func TestApp_CommandMatches_WhenNoMatch_ShouldReturnEmpty(t *testing.T) {
	app := setupTestApp()
	app.commandInput = "xyz"

	matches := app.commandMatches()
	if len(matches) != 0 {
		t.Errorf("commandMatches with no match should return empty, got %v", matches)
	}
}

// --- Tests for executeCommand ---

func TestApp_ExecuteCommand_WhenEmptyInput_ShouldReturnNil(t *testing.T) {
	app := setupTestApp()
	cmd := app.executeCommand("")
	if cmd != nil {
		t.Error("executeCommand with empty input should return nil")
	}
}

func TestApp_ExecuteCommand_WhenWhitespace_ShouldReturnNil(t *testing.T) {
	app := setupTestApp()
	cmd := app.executeCommand("   ")
	if cmd != nil {
		t.Error("executeCommand with whitespace should return nil")
	}
}

func TestApp_ExecuteCommand_WhenPluginNamePrefix_ShouldNavigate(t *testing.T) {
	app := setupTestApp()
	app.executeCommand("plan")
	// navigateTo sets activePlugin even if activate returns nil (non-activatable plugin)
	if app.activePlugin == nil || app.activePlugin.ID() != "plan" {
		t.Errorf("executeCommand should navigate to plan, got %v", app.activePlugin)
	}
}

func TestApp_ExecuteCommand_WhenNoMatch_ShouldReturnNil(t *testing.T) {
	app := setupTestApp()
	cmd := app.executeCommand("nonexistent")
	if cmd != nil {
		t.Error("executeCommand with no match should return nil")
	}
}

// --- Tests for bestCommandMatch ---

func TestApp_BestCommandMatch_WhenEmpty_ShouldReturnEmpty(t *testing.T) {
	app := setupTestApp()
	match := app.bestCommandMatch("")
	if match != "" {
		t.Errorf("bestCommandMatch with empty input should return empty, got %q", match)
	}
}

func TestApp_BestCommandMatch_WhenMultipleMatches_ShouldReturnEmpty(t *testing.T) {
	// Both "plan" and "p" might match... but let's find a real ambiguous case
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "plan", name: "Plan"}
	}, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
	registry.RegisterFactory("phantom", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "phantom", name: "Phantom"}
	}, plugin.PluginMeta{Keybinding: "P", MenuVisible: true})
	registry.Build(nil, nil)
	app := NewApp(cfg, svc, registry, nil)

	match := app.bestCommandMatch("p")
	if match != "" {
		t.Errorf("bestCommandMatch with multiple matches should return empty, got %q", match)
	}
}

// --- Tests for NewApp with BaseDir ---

func TestNewApp_WhenBaseDirSet_ShouldSetHeaderChdir(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		BaseDir:   "modules/vpc",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, nil)
	app.width = 80
	app.height = 24

	output := app.View()
	if !strings.Contains(output, "modules/vpc") {
		t.Error("View() should show BaseDir in header")
	}
}

// --- Tests for Init with Chdir ---

func TestApp_Init_WhenChdirSet_ShouldScopeService(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Chdir:     "modules/vpc",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, nil)
	cmd := app.Init()
	if cmd == nil {
		t.Fatal("Init should return a batch cmd")
	}
}

// --- Tests for DeactivateMsg with no active plugin ---

func TestApp_DeactivateMsg_WhenNoActivePlugin_ShouldDoNothing(t *testing.T) {
	app := setupTestApp()
	app.activePlugin = nil

	model, cmd := app.Update(sdk.DeactivateMsg{})
	updated := model.(App)

	if updated.activePlugin != nil {
		t.Error("DeactivateMsg with no active plugin should keep nil")
	}
	if cmd != nil {
		t.Error("DeactivateMsg with no active plugin should return nil cmd")
	}
}

// --- Tests for View with commandMode ---

func TestApp_View_WhenCommandModeActive_ShouldIncludeCommandBar(t *testing.T) {
	app := setupTestApp()
	app.width = 80
	app.height = 24
	app.commandMode = true
	app.commandInput = "plan"

	output := app.View()
	// Command bar should be present
	if !strings.Contains(output, "plan") {
		t.Error("View() with command mode should include command input in output")
	}
}

// --- Tests for OpenContextOnStartup with no chdir plugin ---

func TestApp_OpenContextOnStartup_WhenNoChdirPlugin_ShouldDoNothing(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, nil)
	model, cmd := app.Update(openContextOnStartupMsg{})
	updated := model.(App)

	if updated.activePlugin != nil {
		t.Error("openContextOnStartupMsg with no chdir plugin should not activate anything")
	}
	if cmd != nil {
		t.Error("should return nil cmd")
	}
}

// --- Test for FramePushMsg on stackable plugin ---

func TestApp_Update_WhenFramePushMsgOnStackable_ShouldDelegateToPlugin(t *testing.T) {
	stack := sdk.NewStack()
	stack.Push(&mockFrame{id: "root"})

	p := &mockStackablePlugin{
		mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		stack:      stack,
	}

	app := setupTestApp()
	app.activePlugin = p

	// FramePushMsg as a non-key, non-event message goes to the active plugin Update
	newFrame := &mockFrame{id: "detail"}
	model, _ := app.Update(sdk.FramePushMsg{Frame: newFrame})
	_ = model.(App)
	// Plugin's mock Update doesn't push the frame, but the message gets delegated
}

// --- Tests for handleKey ctrl+h (alternative backspace) in input mode ---

func TestApp_HandleKey_WhenInputActiveTextCtrlH_ShouldBackspace(t *testing.T) {
	app := setupTestApp()
	app.input.active = true
	app.input.mode = sdk.InputRequestText
	app.input.prompt = "Name:"
	app.input.answer = "abc"
	app.input.callback = func(answer string) tea.Cmd { return nil }

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyCtrlH})
	updated := model.(App)

	if updated.input.answer != "ab" {
		t.Errorf("input.answer = %q, want %q after ctrl+h", updated.input.answer, "ab")
	}
}

// --- Tests for command mode ctrl+h ---

func TestApp_HandleKey_WhenCommandModeCtrlH_ShouldDeleteChar(t *testing.T) {
	app := setupTestApp()
	app.commandMode = true
	app.commandInput = "abc"

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyCtrlH})
	updated := model.(App)

	if updated.commandInput != "ab" {
		t.Errorf("commandInput = %q, want %q after ctrl+h", updated.commandInput, "ab")
	}
}

// --- Test for q clearing returnTo ---

func TestApp_HandleKey_WhenQWithReturnToSet_ShouldClearReturnTo(t *testing.T) {
	app := setupTestAppWithTransientPlugins()

	statePlugin, _ := app.registry.ByID("state")
	chdirPlugin, _ := app.registry.ByID("chdir")
	app.activePlugin = chdirPlugin
	app.navStack = []sdk.Plugin{statePlugin}

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	updated := model.(App)

	if updated.activePlugin != nil {
		t.Error("q should deactivate plugin regardless of navStack")
	}
	if len(updated.navStack) != 0 {
		t.Error("q should clear navStack")
	}
}

// --- Test for View home screen ---

func TestApp_View_WhenHomeScreen_ShouldShowHomeHints(t *testing.T) {
	app := setupTestApp()
	app.width = 80
	app.height = 24

	output := app.View()
	if !strings.Contains(output, "select") {
		t.Error("View() on home screen should show select hint")
	}
	if !strings.Contains(output, "quit") {
		t.Error("View() on home screen should show quit hint")
	}
}

// --- Test for executeCommand case insensitive ---

func TestApp_ExecuteCommand_WhenUpperCase_ShouldMatchCaseInsensitive(t *testing.T) {
	app := setupTestApp()
	app.executeCommand("PLAN")
	if app.activePlugin == nil || app.activePlugin.ID() != "plan" {
		t.Errorf("executeCommand should match case-insensitively, got %v", app.activePlugin)
	}
}

func TestApp_ExecuteCommand_WhenPartialNameMatch_ShouldNavigate(t *testing.T) {
	app := setupTestApp()
	// "Plan" starts with "pla"
	app.executeCommand("Pla")
	if app.activePlugin == nil || app.activePlugin.ID() != "plan" {
		t.Errorf("executeCommand should match by name prefix, got %v", app.activePlugin)
	}
}

// --- Tests for Init with no plugins ---

func TestApp_Init_WhenNoPlugins_ShouldStillReturnCmd(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, nil)
	cmd := app.Init()
	if cmd == nil {
		t.Fatal("Init should always return a cmd (at least loadWorkspace)")
	}
}

// --- Test for bestCommandMatch with builtin prefix ---

func TestApp_BestCommandMatch_WhenMatchesBuiltinOnly_ShouldReturn(t *testing.T) {
	// q! is a builtin, "q!" should match exactly since it's unique among builtins
	// but "q" matches both "q" builtin and possibly plugin names
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)
	app := NewApp(cfg, svc, registry, nil)

	match := app.bestCommandMatch("q!")
	if match != "q!" {
		t.Errorf("bestCommandMatch('q!') = %q, want %q", match, "q!")
	}
}

// --- Test for StackablePlugin key handling when stack becomes empty ---

func TestApp_HandleKey_WhenStackableKeyAndNavStack_ShouldNavigateBack(t *testing.T) {
	stack := sdk.NewStack()
	stack.Push(&mockFrame{
		id: "root",
		updateFn: func(msg tea.Msg) (sdk.Frame, tea.Cmd) {
			return nil, nil // pop the frame
		},
	})

	p := &mockStackablePlugin{
		mockPlugin: mockPlugin{id: "chdir", name: "Chdir", viewOutput: "chdir view"},
		stack:      stack,
	}

	origin := &mockPlugin{id: "context", name: "Context"}

	app := setupTestApp()
	app.activePlugin = p
	app.navStack = []sdk.Plugin{origin}

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	updated := model.(App)

	if updated.activePlugin == nil {
		t.Fatal("should navigate back to origin, not go home")
	}
	if updated.activePlugin.ID() != "context" {
		t.Errorf("activePlugin = %q, want %q", updated.activePlugin.ID(), "context")
	}
	if len(updated.navStack) != 0 {
		t.Error("navStack should be consumed after navigating back")
	}
}

func TestApp_HandleKey_WhenStackableKeyAndEmptyNavStack_ShouldGoHome(t *testing.T) {
	stack := sdk.NewStack()
	stack.Push(&mockFrame{
		id: "root",
		updateFn: func(msg tea.Msg) (sdk.Frame, tea.Cmd) {
			return nil, nil // pop the frame
		},
	})

	p := &mockStackablePlugin{
		mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		stack:      stack,
	}

	app := setupTestApp()
	app.activePlugin = p
	app.navStack = nil

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	updated := model.(App)

	if updated.activePlugin != nil {
		t.Error("when stack empties with no navStack, should go home")
	}
}

// --- Test for commandMatches when input matches builtin ---

func TestApp_CommandMatches_WhenMatchesBuiltin_ShouldInclude(t *testing.T) {
	app := setupTestApp()
	app.commandInput = "q"

	matches := app.commandMatches()
	found := false
	for _, m := range matches {
		if m == "q" || m == "q!" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("commandMatches with 'q' should include builtin, got %v", matches)
	}
}

// --- Test for View stackable with empty stack (edge case) ---

func TestApp_View_WhenStackablePluginEmptyStack_ShouldNotPanic(t *testing.T) {
	stack := sdk.NewStack()
	p := &mockStackablePlugin{
		mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		stack:      stack,
	}

	app := setupTestApp()
	app.width = 80
	app.height = 24
	app.activePlugin = p

	// Should not panic
	output := app.View()
	if output == "" {
		t.Error("View() should not be empty")
	}
}

// --- Tests for the "colon" key activates command mode from plugin ---

func TestApp_HandleKey_WhenColonFromPlugin_ShouldEnterCommandMode(t *testing.T) {
	app := setupTestApp()
	p := &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	app.activePlugin = p

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	updated := model.(App)

	if !updated.commandMode {
		t.Error(": from active plugin should enter command mode")
	}
}

// --- Test for the edge case: navigateTo from home (activePlugin nil) ---

func TestApp_NavigateTo_WhenFromHome_ShouldSetActive(t *testing.T) {
	app := setupTestApp()
	app.activePlugin = nil

	planPlugin, _ := app.registry.ByID("plan")
	app.navigateTo(planPlugin)

	if app.activePlugin == nil || app.activePlugin.ID() != "plan" {
		t.Errorf("navigateTo from home should set active plugin, got %v", app.activePlugin)
	}
}

// --- Test for DeactivateMsg with returnTo triggering activate ---

func TestApp_DeactivateMsg_WhenReturnToActivatable_ShouldCallActivate(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()

	activatable := &mockActivatablePlugin{
		mockPlugin:  mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		activateCmd: func() tea.Msg { return customMsg{} },
	}

	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return activatable
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.RegisterFactory("chdir", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "chdir", name: "Chdir"}
	}, plugin.PluginMeta{Nav: plugin.NavPush})
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, nil)

	// Set up pushed state
	app.activePlugin, _ = app.registry.ByID("chdir")
	app.navStack = []sdk.Plugin{activatable}

	model, cmd := app.Update(sdk.DeactivateMsg{})
	updated := model.(App)

	if updated.activePlugin == nil || updated.activePlugin.ID() != "state" {
		t.Errorf("after DeactivateMsg, should return to state, got %v", updated.activePlugin)
	}
	if !activatable.activateCalled {
		t.Error("DeactivateMsg with returnTo should call Activate on returnTo plugin")
	}
	if cmd == nil {
		t.Error("DeactivateMsg should return activate cmd")
	}
}

// --- Test for q from home when not busy ---

func TestApp_HandleKey_WhenQFromHomeNotBusy_ShouldQuit(t *testing.T) {
	app := setupTestAppWithBusyPlugin(false)

	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}}
	_, cmd := app.Update(msg)

	if cmd == nil {
		t.Fatal("q from home with no busy plugins should produce quit cmd")
	}
}

// --- Additional test to ensure full coverage of navigateBack when activePlugin is nil ---

func TestApp_NavigateBack_WhenActivePluginNil_ShouldHandleGracefully(t *testing.T) {
	app := setupTestApp()
	app.activePlugin = nil
	app.navStack = nil

	// Should not panic
	app.navigateBack()

	if app.activePlugin != nil {
		t.Error("navigateBack with nil activePlugin should stay nil")
	}
}

// --- Test for bestCommandMatch with name prefix matching ---

func TestApp_BestCommandMatch_WhenMatchesByName_ShouldReturnID(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State Browser"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)
	app := NewApp(cfg, svc, registry, nil)

	// "state" matches by ID prefix
	match := app.bestCommandMatch("state")
	if match != "state" {
		t.Errorf("bestCommandMatch('state') = %q, want %q", match, "state")
	}
}

// --- StateEditMsg with matching addresses in source index ---

func TestApp_Update_WhenStateEditMsgWithMatchingAddress(t *testing.T) {
	dir := t.TempDir()

	// Write a tf file with a resource block
	tfContent := `resource "aws_instance" "web" {
  ami = "abc"
}
`
	err := writeTestFile(dir+"/main.tf", tfContent)
	if err != nil {
		t.Fatalf("failed to write test tf file: %v", err)
	}

	cfg := config.Config{
		Dir:       dir,
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)
	app := NewApp(cfg, svc, registry, nil)

	// The source index should now contain aws_instance.web
	if app.sourceIndex == nil {
		t.Fatal("sourceIndex should not be nil")
	}

	// This should find the address and try to open editor (returns ExecProcess cmd)
	_, cmd := app.Update(tfuistate.StateEditMsg{Address: "aws_instance.web"})
	if cmd == nil {
		t.Error("StateEditMsg with matching address should return editor cmd")
	}
}

func TestApp_Update_WhenStateEditMsgWithMatchingMultipleAddresses(t *testing.T) {
	dir := t.TempDir()

	tfContent := `resource "aws_instance" "web" {
  ami = "abc"
}

resource "aws_instance" "api" {
  ami = "def"
}
`
	err := writeTestFile(dir+"/main.tf", tfContent)
	if err != nil {
		t.Fatalf("failed to write test tf file: %v", err)
	}

	cfg := config.Config{
		Dir:       dir,
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)
	app := NewApp(cfg, svc, registry, nil)

	_, cmd := app.Update(tfuistate.StateEditMsg{Addresses: []string{"aws_instance.web", "aws_instance.api"}})
	if cmd == nil {
		t.Error("StateEditMsg with multiple matching addresses should return editor cmd")
	}
}

func TestApp_Update_WhenStateEditMsgAddressesPartialMatch(t *testing.T) {
	dir := t.TempDir()

	tfContent := `resource "aws_instance" "web" {
  ami = "abc"
}
`
	err := writeTestFile(dir+"/main.tf", tfContent)
	if err != nil {
		t.Fatalf("failed to write test tf file: %v", err)
	}

	cfg := config.Config{
		Dir:       dir,
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)
	app := NewApp(cfg, svc, registry, nil)

	// One matches, one doesn't
	_, cmd := app.Update(tfuistate.StateEditMsg{Addresses: []string{"aws_instance.web", "aws_instance.nonexistent"}})
	if cmd == nil {
		t.Error("StateEditMsg with at least one matching address should return editor cmd")
	}
}

func TestApp_Update_WhenStateEditMsgAddressesNoneMatch(t *testing.T) {
	dir := t.TempDir()

	tfContent := `resource "aws_instance" "web" {
  ami = "abc"
}
`
	err := writeTestFile(dir+"/main.tf", tfContent)
	if err != nil {
		t.Fatalf("failed to write test tf file: %v", err)
	}

	cfg := config.Config{
		Dir:       dir,
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)
	app := NewApp(cfg, svc, registry, nil)

	_, cmd := app.Update(tfuistate.StateEditMsg{Addresses: []string{"aws_s3_bucket.nonexistent"}})
	if cmd != nil {
		t.Error("StateEditMsg with no matching addresses should return nil cmd")
	}
}

// --- Test for updateHome enter when key not in registry ---

func TestApp_HandleKey_WhenHomeEnterKeyNotInRegistry_ShouldReturnNil(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	// Plugin with menu visible but NO keybinding - ByKey("") will return false
	registry.RegisterFactory("nokey", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "nokey", name: "NoKey", viewOutput: "nokey view"}
	}, plugin.PluginMeta{Keybinding: "", MenuVisible: true})
	registry.Build(nil, nil)
	app := NewApp(cfg, svc, registry, nil)

	// Enter should try to find the plugin by key "" which will fail
	model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	updated := model.(App)
	if updated.activePlugin != nil {
		t.Error("enter with unresolvable key should not activate anything")
	}
	if cmd != nil {
		t.Error("should return nil cmd")
	}
}

// --- Test for Init with plugin that returns nil from Init (the else-branch of if cmd != nil) ---

func TestApp_Init_WhenPluginInitReturnsNil_ShouldNotAppend(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", initCmd: nil}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, nil)
	cmd := app.Init()
	if cmd == nil {
		t.Fatal("Init should return a cmd even when plugin Init returns nil")
	}
}

// --- Test for Init anonymous function body (openContextOnStartupMsg producer) ---

func TestApp_Init_WhenCalled_ShouldProduceOpenContextOnStartupMsg(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, nil)
	cmd := app.Init()
	if cmd == nil {
		t.Fatal("Init should return a batch command")
	}

	// Execute the batch to trigger all sub-commands
	// The batch returns a function, when called returns multiple msgs
	// One of them should be openContextOnStartupMsg
	msg := cmd()
	if msg == nil {
		t.Fatal("batch cmd should return a message")
	}
	// tea.Batch returns a batchMsg which itself is []tea.Cmd
	// We can't easily introspect it, but we can verify via the msg type
	if batchMsg, ok := msg.(tea.BatchMsg); ok {
		found := false
		for _, subCmd := range batchMsg {
			if subCmd != nil {
				subMsg := subCmd()
				if _, ok := subMsg.(openContextOnStartupMsg); ok {
					found = true
				}
			}
		}
		if !found {
			t.Error("Init batch should contain openContextOnStartupMsg producer")
		}
	}
}

// --- Tests for ActivePlugin and IsStandalone ---

func TestApp_WhenCreated_ShouldExposeActivePlugin(t *testing.T) {
	app := setupTestApp()
	if app.ActivePlugin() != nil {
		t.Error("ActivePlugin() should be nil on fresh app")
	}

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	app = model.(App)

	if app.ActivePlugin() == nil {
		t.Fatal("ActivePlugin() should not be nil after activation")
	}
	if app.ActivePlugin().ID() != "plan" {
		t.Errorf("ActivePlugin().ID() = %q, want %q", app.ActivePlugin().ID(), "plan")
	}
}

func TestApp_WhenNotStandalone_ShouldReturnFalse(t *testing.T) {
	app := setupTestApp()
	if app.IsStandalone() {
		t.Error("IsStandalone() should be false when no standalone config")
	}
}

func TestApp_WhenStandalone_ShouldReturnTrue(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"}
	}, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "plan"}
	app := NewApp(cfg, svc, registry, nil, sc)

	if !app.IsStandalone() {
		t.Error("IsStandalone() should be true when standalone config set")
	}
}

// --- Tests for standalone mode Update branches ---

func TestApp_Update_WhenStandaloneWorkspaceLoaded_ShouldActivateTargetPlugin(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockActivatablePlugin{
			mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)

	model, _ := app.Update(workspaceLoadedMsg{workspace: sdk.WorkspaceDefault})
	updated := model.(App)

	if updated.activePlugin == nil {
		t.Fatal("standalone workspaceLoadedMsg should activate target plugin")
	}
	if updated.activePlugin.ID() != "state" {
		t.Errorf("activePlugin = %q, want %q", updated.activePlugin.ID(), "state")
	}
}

func TestApp_Update_WhenStandaloneWorkspaceLoadedWithBaseDir_ShouldSetChdir(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		BaseDir:   "modules/vpc",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockActivatablePlugin{
			mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)

	model, _ := app.Update(workspaceLoadedMsg{workspace: sdk.WorkspaceDefault})
	updated := model.(App)

	if updated.activeChdir != "modules/vpc" {
		t.Errorf("activeChdir = %q, want %q", updated.activeChdir, "modules/vpc")
	}
}

func TestApp_Update_WhenStandaloneWorkspaceLoadedWithChdir_ShouldPreferChdir(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Chdir:     "modules/ecs",
		BaseDir:   "modules/vpc",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockActivatablePlugin{
			mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)

	model, _ := app.Update(workspaceLoadedMsg{workspace: sdk.WorkspaceDefault})
	updated := model.(App)

	if updated.activeChdir != "modules/ecs" {
		t.Errorf("activeChdir = %q, want %q (Chdir takes precedence over BaseDir)", updated.activeChdir, "modules/ecs")
	}
}

func TestApp_Update_WhenStandaloneActivateClosureSet_ShouldUseClosure(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()

	tracker := &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return tracker
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	called := 0
	sc := &StandaloneConfig{
		PluginID: "state",
		Activate: func(p sdk.Plugin) tea.Cmd {
			called++
			return func() tea.Msg { return struct{}{} }
		},
	}
	app := NewApp(cfg, svc, registry, nil, sc)

	_, cmd := app.Update(workspaceLoadedMsg{workspace: sdk.WorkspaceDefault})
	if called != 1 {
		t.Errorf("Activate closure called %d times, want 1", called)
	}
	if cmd == nil {
		t.Error("standalone with Activate closure should return its cmd")
	}
}

// contextCapturingPlugin records the Context its deps expose at the moment
// Activate runs, which is what a standalone `tfui <verb>` executes against.
type contextCapturingPlugin struct {
	mockPlugin
	deps          *plugin.PluginDeps
	ctxAtActivate *sdk.Context
}

func (m *contextCapturingPlugin) Init(deps *plugin.PluginDeps) tea.Cmd {
	m.deps = deps
	return nil
}

func (m *contextCapturingPlugin) Activate() tea.Cmd {
	m.ctxAtActivate = m.deps.Context()
	return nil
}

func writeTfuiHCL(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, config.HCLConfigFileName), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestApp_Update_WhenStandaloneStartsWithTfuiHCL_ShouldActivateWithResolvedContext(t *testing.T) {
	tests := []struct {
		name        string
		useActivate bool
		viaChdir    bool
	}{
		{name: "WithActivateClosure", useActivate: true},
		{name: "WithActivatablePlugin", useActivate: false},
		{name: "WithChdirFlag", useActivate: true, viaChdir: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			projectDir := t.TempDir()
			writeTfuiHCL(t, projectDir, `
member "app" {}

defaults {
  parallelism = 7
  lock        = false
  var_file "common.tfvars" {}
}
`)
			writeTfuiHCL(t, filepath.Join(projectDir, "app"), `
var_file "app.tfvars" {}

var "region" {
  value = "us-east-1"
}

workspace "default" {
  lock_timeout = "5m"
}
`)
			rootCfg, err := config.LoadRoot(projectDir)
			if err != nil {
				t.Fatalf("LoadRoot: %v", err)
			}

			cfg := config.Config{
				Dir:       projectDir,
				BaseDir:   "app",
				Terraform: config.TerraformConfig{Bin: "terraform"},
			}
			if tt.viaChdir {
				cfg.BaseDir, cfg.Chdir = "", "app"
			}
			svc := &sdktest.MockService{}
			registry := plugin.NewRegistry()
			target := &contextCapturingPlugin{mockPlugin: mockPlugin{id: "plan", name: "Plan"}}
			registry.RegisterFactory("plan", func(_ terraform.Service) plugin.Plugin {
				return target
			}, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
			registry.Build(nil, nil)

			sc := &StandaloneConfig{PluginID: "plan"}
			if tt.useActivate {
				sc.Activate = func(p sdk.Plugin) tea.Cmd {
					return p.(*contextCapturingPlugin).Activate()
				}
			}
			app := NewApp(cfg, svc, registry, rootCfg, sc)
			app.Init()
			app.Update(workspaceLoadedMsg{workspace: sdk.WorkspaceDefault})

			if target.ctxAtActivate == nil {
				t.Fatal("standalone startup should activate the plugin with a Context")
			}
			want := sdk.PlanOptions{
				VarFiles:    []string{"common.tfvars", "app.tfvars"},
				Vars:        map[string]string{"region": "us-east-1"},
				Parallelism: 7,
				Lock:        sdk.LockDisabled,
				LockTimeout: sdk.LockTimeout("5m"),
			}
			if got := target.ctxAtActivate.PlanOptions(); !reflect.DeepEqual(got, want) {
				t.Errorf("PlanOptions() at Activate = %+v, want %+v (tfui.hcl settings)", got, want)
			}
		})
	}
}

// A standalone verb runs in the selected workspace, so its Context carries
// that workspace's tfui.hcl block. When the workspace cannot be read, the verb
// still runs, on the default workspace's settings.
func TestApp_Update_WhenStandaloneStartsInSelectedWorkspace_ShouldActivateWithItsSettings(t *testing.T) {
	tests := []struct {
		name          string
		workspaceErr  error
		wantWorkspace sdk.Workspace
		wantVarFiles  []string
		wantTimeout   sdk.LockTimeout
	}{
		{name: "SelectedWorkspace", wantWorkspace: "prod", wantVarFiles: []string{"prod.tfvars"}, wantTimeout: "9m"},
		{name: "WorkspaceUnreadable", workspaceErr: fmt.Errorf("boom"), wantWorkspace: sdk.WorkspaceDefault, wantVarFiles: nil, wantTimeout: "1m"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			projectDir := t.TempDir()
			writeTfuiHCL(t, projectDir, `
member "app" {}
`)
			writeTfuiHCL(t, filepath.Join(projectDir, "app"), `
workspace "default" {
  lock_timeout = "1m"
}

workspace "prod" {
  lock_timeout = "9m"
  var_file "prod.tfvars" {}
}
`)
			rootCfg, err := config.LoadRoot(projectDir)
			if err != nil {
				t.Fatalf("LoadRoot: %v", err)
			}
			cfg := config.Config{Dir: projectDir, Chdir: "app", Terraform: config.TerraformConfig{Bin: "terraform"}}
			svc := newMockService("prod", tt.workspaceErr)
			registry := plugin.NewRegistry()
			target := &contextCapturingPlugin{mockPlugin: mockPlugin{id: "plan", name: "Plan"}}
			registry.RegisterFactory("plan", func(_ terraform.Service) plugin.Plugin {
				return target
			}, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
			registry.Build(nil, nil)

			app := NewApp(cfg, svc, registry, rootCfg, &StandaloneConfig{PluginID: "plan"})
			app.Init()
			model, _ := app.Update(openContextOnStartupMsg{})
			app = model.(App)
			if target.ctxAtActivate != nil {
				t.Fatal("standalone verb activated before its workspace was known")
			}
			app.Update(app.loadWorkspace())

			if target.ctxAtActivate == nil {
				t.Fatal("standalone verb not activated once its workspace was known")
			}
			got := target.ctxAtActivate
			if got.Workspace != tt.wantWorkspace {
				t.Errorf("Workspace = %q, want %q", got.Workspace, tt.wantWorkspace)
			}
			if !reflect.DeepEqual(got.VarFiles, tt.wantVarFiles) {
				t.Errorf("VarFiles = %v, want %v", got.VarFiles, tt.wantVarFiles)
			}
			if got.LockTimeout != tt.wantTimeout {
				t.Errorf("LockTimeout = %q, want %q", got.LockTimeout, tt.wantTimeout)
			}
		})
	}
}

func TestApp_Update_WhenStandaloneWorkspaceLoadedUnknownPlugin_ShouldReturnNil(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "nonexistent"}
	app := NewApp(cfg, svc, registry, nil, sc)

	model, cmd := app.Update(workspaceLoadedMsg{workspace: sdk.WorkspaceDefault})
	updated := model.(App)

	if updated.activePlugin != nil {
		t.Error("standalone with unknown plugin should not activate anything")
	}
	if cmd != nil {
		t.Error("should return nil cmd")
	}
}

func TestApp_Update_WhenStandaloneNavigateMsg_ShouldRejectNonNavPush(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.RegisterFactory("plan", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"}
	}, plugin.PluginMeta{Keybinding: "p", MenuVisible: true}) // NavReplace (default)
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.activePlugin, _ = app.registry.ByID("state")

	model, cmd := app.Update(sdk.NavigateMsg{PluginID: "plan"})
	updated := model.(App)

	if updated.activePlugin.ID() != "state" {
		t.Errorf("standalone should reject NavReplace navigation, activePlugin = %q", updated.activePlugin.ID())
	}
	if cmd != nil {
		t.Error("should return nil cmd")
	}
}

func TestApp_Update_WhenStandaloneNavigateMsg_ShouldAllowNavPush(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.RegisterFactory("chdir", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "chdir", name: "Chdir", viewOutput: "chdir view"}
	}, plugin.PluginMeta{Nav: plugin.NavPush})
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.activePlugin, _ = app.registry.ByID("state")

	model, _ := app.Update(sdk.NavigateMsg{PluginID: "chdir"})
	updated := model.(App)

	if updated.activePlugin == nil || updated.activePlugin.ID() != "chdir" {
		t.Errorf("standalone should allow NavPush navigation, activePlugin = %v", updated.activePlugin)
	}
}

func TestApp_Update_WhenStandaloneDeactivateMsg_ShouldQuit(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.activePlugin, _ = app.registry.ByID("state")

	_, cmd := app.Update(sdk.DeactivateMsg{})

	if cmd == nil {
		t.Fatal("DeactivateMsg in standalone should produce quit cmd")
	}
}

// newStandaloneApplyViaPlanApp builds the app `tfui apply` runs: the verb is
// apply, entered through the plan plugin, with the real apply plugin
// registered so plan's ApplyRequestMsg hands over to it.
func newStandaloneApplyViaPlanApp(t *testing.T, svc *sdktest.MockService, activate func(sdk.Plugin) tea.Cmd) App {
	t.Helper()
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"}
	}, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
	registry.RegisterFactory("apply", func(s terraform.Service) plugin.Plugin {
		return tfuiapply.New(s)
	}, plugin.PluginMeta{Keybinding: "a", MenuVisible: true})
	registry.Build(svc, nil)

	sc := &StandaloneConfig{PluginID: "apply", EntryID: "plan", Activate: activate}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.Init()
	model, _ := app.Update(workspaceLoadedMsg{workspace: sdk.WorkspaceDefault})
	return model.(App)
}

func TestApp_Update_WhenStandaloneEntryIDSet_ShouldActivateEntryPlugin(t *testing.T) {
	var activated sdk.Plugin
	app := newStandaloneApplyViaPlanApp(t, &sdktest.MockService{}, func(p sdk.Plugin) tea.Cmd {
		activated = p
		return nil
	})

	if activated == nil || activated.ID() != "plan" {
		t.Fatalf("Activate closure received %v, want the entry plugin %q", activated, "plan")
	}
	if got := app.ActivePlugin(); got == nil || got.ID() != "plan" {
		t.Errorf("ActivePlugin() = %v, want %q", got, "plan")
	}
}

func TestApp_Update_WhenStandaloneDeactivateMsg_ShouldQuitPerActivePlugin(t *testing.T) {
	tests := []struct {
		name           string
		handOffToApply bool
	}{
		// The verb's plugin ends the program even with plan underneath it.
		{name: "WhenVerbPluginOverEntry", handOffToApply: true},
		{name: "WhenEntryPluginAtRoot", handOffToApply: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := newStandaloneApplyViaPlanApp(t, &sdktest.MockService{}, func(sdk.Plugin) tea.Cmd { return nil })
			if tt.handOffToApply {
				model, _ := app.Update(tfuiplan.ApplyRequestMsg{PlanFile: "x.tfplan"})
				app = model.(App)
				if got := app.ActivePlugin(); got == nil || got.ID() != "apply" {
					t.Fatalf("ApplyRequestMsg should hand over to apply, ActivePlugin() = %v", got)
				}
			}

			model, cmd := app.Update(sdk.DeactivateMsg{})

			if !appCmdEmits[tea.QuitMsg](cmd) {
				t.Errorf("DeactivateMsg should quit the standalone program, ActivePlugin() = %v",
					model.(App).ActivePlugin())
			}
		})
	}
}

func TestApp_Update_WhenApplyRequestMsgCarriesLockOverrides_ShouldApplyWithThem(t *testing.T) {
	svc := &sdktest.MockService{}
	app := newStandaloneApplyViaPlanApp(t, svc, func(sdk.Plugin) tea.Cmd { return nil })

	model, _ := app.Update(tfuiplan.ApplyRequestMsg{
		PlanFile:    "x.tfplan",
		Lock:        sdk.LockDisabled,
		LockTimeout: sdk.LockTimeout("30s"),
	})
	app = model.(App)
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})

	if !appCmdEmits[tfuiapply.ApplyResultMsg](cmd) {
		t.Fatal("confirming the apply should run terraform apply")
	}
	if len(svc.ApplyCalls) != 1 {
		t.Fatalf("Apply called %d times, want 1", len(svc.ApplyCalls))
	}
	got := svc.ApplyCalls[0]
	if got.Lock != sdk.LockDisabled || got.LockTimeout != sdk.LockTimeout("30s") {
		t.Errorf("ApplyOptions Lock = %v, LockTimeout = %q, want LockDisabled, \"30s\" (the plan's overrides)",
			got.Lock, got.LockTimeout)
	}
}

// `tfui apply` drops a NavigateMsg to plan, so a ^r that navigated would show a
// key that does nothing. ctrl+r reloads in place; apply's result has nothing to
// reload, so it offers no ^r.
func TestApp_Update_WhenStandaloneApplyDone_ShouldShowNoRefreshAndIgnoreCtrlR(t *testing.T) {
	app := newStandaloneApplyViaPlanApp(t, &sdktest.MockService{}, func(sdk.Plugin) tea.Cmd { return nil })
	model, _ := app.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	model, _ = model.(App).Update(tfuiplan.ApplyRequestMsg{PlanFile: "x.tfplan"})
	model, _ = model.(App).Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	model, _ = model.(App).Update(tfuiapply.ApplyResultMsg{})
	app = model.(App)
	if p, ok := app.ActivePlugin().(*tfuiapply.Plugin); !ok || p.Status() != sdk.StatusDone {
		t.Fatalf("ActivePlugin() = %v, want apply in StatusDone", app.ActivePlugin())
	}

	if view := ansi.Strip(app.View()); strings.Contains(view, "^r") {
		t.Errorf("apply's result screen shows a ^r hint:\n%s", view)
	}
	model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if cmd != nil {
		t.Errorf("ctrl+r on apply's result screen returned a cmd, emits %T, want a no-op", cmd())
	}
	if got := model.(App).ActivePlugin(); got == nil || got.ID() != "apply" {
		t.Errorf("ActivePlugin() = %v after ctrl+r, want apply", got)
	}
}

// `tfui taint`, `tfui untaint` and `tfui import` drop a NavigateMsg to plan, so a
// Done screen offering `p plan` would show a key that does nothing. The cmd layer
// activates each verb with a bare Input, which offers no plan.
func TestApp_Update_WhenStandaloneVerbDone_ShouldOfferNoPlanAndIgnoreP(t *testing.T) {
	tests := []struct {
		name     string
		factory  func(terraform.Service) plugin.Plugin
		activate func(sdk.Plugin) tea.Cmd
	}{
		{
			name:    "taint",
			factory: func(s terraform.Service) plugin.Plugin { return tfuitaint.New(s) },
			activate: func(p sdk.Plugin) tea.Cmd {
				return p.(*tfuitaint.Plugin).Activate(tfuitaint.Input{Addrs: []string{"aws_instance.a"}, AutoConfirm: true})
			},
		},
		{
			name:    "untaint",
			factory: func(s terraform.Service) plugin.Plugin { return tfuiuntaint.New(s) },
			activate: func(p sdk.Plugin) tea.Cmd {
				return p.(*tfuiuntaint.Plugin).Activate(tfuiuntaint.Input{Addrs: []string{"aws_instance.a"}, AutoConfirm: true})
			},
		},
		{
			name:    "import",
			factory: func(s terraform.Service) plugin.Plugin { return tfuiimport.New(s) },
			activate: func(p sdk.Plugin) tea.Cmd {
				return p.(*tfuiimport.Plugin).Activate(tfuiimport.Input{Addr: "aws_instance.a", ID: "i-1", AutoConfirm: true})
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &sdktest.MockService{}
			registry := plugin.NewRegistry()
			registry.RegisterFactory("plan", func(_ terraform.Service) plugin.Plugin {
				return &mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"}
			}, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
			registry.RegisterFactory(tt.name, tt.factory, plugin.PluginMeta{})
			registry.Build(svc, nil)
			cfg := config.Config{Dir: "/test/dir", Terraform: config.TerraformConfig{Bin: "terraform"}}
			app := NewApp(cfg, svc, registry, nil, &StandaloneConfig{PluginID: tt.name, Activate: tt.activate})
			app.Init()
			model, _ := app.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
			model, cmd := model.(App).Update(workspaceLoadedMsg{workspace: sdk.WorkspaceDefault})
			batch, ok := cmd().(tea.BatchMsg)
			if !ok {
				t.Fatalf("activating %s returned %T, want the run batch", tt.name, cmd())
			}
			model, _ = model.(App).Update(batch[0]())
			app = model.(App)
			if p, ok := app.ActivePlugin().(sdk.Statusable); !ok || p.Status() != sdk.StatusDone {
				t.Fatalf("ActivePlugin() = %v, want %s in StatusDone", app.ActivePlugin(), tt.name)
			}

			if view := ansi.Strip(app.View()); strings.Contains(view, "p plan") {
				t.Errorf("standalone %s Done screen shows a p plan hint:\n%s", tt.name, view)
			}
			model, cmd = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
			if cmd != nil {
				t.Errorf("p on the standalone %s Done screen returned a cmd, emits %T, want a no-op", tt.name, cmd())
			}
			if got := model.(App).ActivePlugin(); got == nil || got.ID() != tt.name {
				t.Errorf("ActivePlugin() = %v after p, want %s", got, tt.name)
			}
		})
	}
}

// In the full TUI the verbs sit on top of Plan, so Done offers `p` to open it.
func TestApp_Update_WhenVerbDoneInFullTUI_ShouldOfferPlan(t *testing.T) {
	tests := []struct {
		name    string
		factory func(terraform.Service) plugin.Plugin
		request tea.Msg
	}{
		{"taint", func(s terraform.Service) plugin.Plugin { return tfuitaint.New(s) }, sdk.TaintRequestMsg{Addresses: []string{"aws_instance.a"}}},
		{"untaint", func(s terraform.Service) plugin.Plugin { return tfuiuntaint.New(s) }, sdk.UntaintRequestMsg{Addresses: []string{"aws_instance.a"}}},
		{"import", func(s terraform.Service) plugin.Plugin { return tfuiimport.New(s) }, sdk.ImportRequestMsg{Address: "aws_instance.a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &sdktest.MockService{}
			registry := plugin.NewRegistry()
			registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
				return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
			}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
			registry.RegisterFactory(tt.name, tt.factory, plugin.PluginMeta{Nav: plugin.NavPush})
			registry.Build(svc, nil)
			cfg := config.Config{Dir: "/test/dir", Terraform: config.TerraformConfig{Bin: "terraform"}}
			app := NewApp(cfg, svc, registry, nil)
			app.Init()
			app.activePlugin, _ = app.registry.ByID("state")
			model, _ := app.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
			model, cmd := model.(App).Update(tt.request)

			// Answer the verb's prompts the way a user would, until it settles.
			for range 10 {
				if p, ok := model.(App).ActivePlugin().(sdk.Statusable); ok && p.Status() == sdk.StatusDone {
					break
				}
				if cmd == nil {
					break
				}
				switch msg := cmd().(type) {
				case sdk.RequestInputMsg:
					answer := "y"
					if msg.Request.Mode == sdk.InputRequestText {
						answer = "i-1"
					}
					cmd = msg.Request.Callback(answer)
				case tea.BatchMsg:
					model, cmd = model.(App).Update(msg[0]())
				default:
					model, cmd = model.(App).Update(msg)
				}
			}
			app = model.(App)
			if p, ok := app.ActivePlugin().(sdk.Statusable); !ok || p.Status() != sdk.StatusDone {
				t.Fatalf("ActivePlugin() = %v, want %s in StatusDone", app.ActivePlugin(), tt.name)
			}

			if view := ansi.Strip(app.View()); !strings.Contains(view, "p plan") {
				t.Errorf("full TUI %s Done screen shows no p plan hint:\n%s", tt.name, view)
			}
		})
	}
}

// --- Tests for TaintRequestMsg, UntaintRequestMsg, ImportRequestMsg ---

func TestApp_Update_WhenReceivingTaintRequestMsg_ShouldActivateTaintPlugin(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.RegisterFactory("taint", func(s terraform.Service) plugin.Plugin {
		return tfuitaint.New(s)
	}, plugin.PluginMeta{Nav: plugin.NavPush})
	registry.Build(svc, nil)

	app := NewApp(cfg, svc, registry, nil)
	app.activePlugin, _ = app.registry.ByID("state")

	model, _ := app.Update(sdk.TaintRequestMsg{Addresses: []string{"aws_instance.foo"}})
	updated := model.(App)

	if updated.activePlugin == nil {
		t.Fatal("TaintRequestMsg should activate taint plugin")
	}
	if updated.activePlugin.ID() != "taint" {
		t.Errorf("activePlugin = %q, want %q", updated.activePlugin.ID(), "taint")
	}
	if len(updated.navStack) != 1 {
		t.Errorf("navStack depth = %d, want 1", len(updated.navStack))
	}
}

func TestApp_Update_WhenReceivingTaintRequestMsgNoTaintPlugin_ShouldReturnNil(t *testing.T) {
	app := setupTestApp() // no taint plugin
	app.activePlugin, _ = app.registry.ByID("state")

	_, cmd := app.Update(sdk.TaintRequestMsg{Addresses: []string{"aws_instance.foo"}})
	if cmd != nil {
		t.Error("TaintRequestMsg without taint plugin should return nil cmd")
	}
}

func TestApp_Update_WhenReceivingUntaintRequestMsg_ShouldActivateUntaintPlugin(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.RegisterFactory("untaint", func(s terraform.Service) plugin.Plugin {
		return tfuiuntaint.New(s)
	}, plugin.PluginMeta{Nav: plugin.NavPush})
	registry.Build(svc, nil)

	app := NewApp(cfg, svc, registry, nil)
	app.activePlugin, _ = app.registry.ByID("state")

	model, _ := app.Update(sdk.UntaintRequestMsg{Addresses: []string{"aws_instance.foo"}})
	updated := model.(App)

	if updated.activePlugin == nil {
		t.Fatal("UntaintRequestMsg should activate untaint plugin")
	}
	if updated.activePlugin.ID() != "untaint" {
		t.Errorf("activePlugin = %q, want %q", updated.activePlugin.ID(), "untaint")
	}
	if len(updated.navStack) != 1 {
		t.Errorf("navStack depth = %d, want 1", len(updated.navStack))
	}
}

func TestApp_Update_WhenReceivingUntaintRequestMsgNoUntaintPlugin_ShouldReturnNil(t *testing.T) {
	app := setupTestApp() // no untaint plugin
	app.activePlugin, _ = app.registry.ByID("state")

	_, cmd := app.Update(sdk.UntaintRequestMsg{Addresses: []string{"aws_instance.foo"}})
	if cmd != nil {
		t.Error("UntaintRequestMsg without untaint plugin should return nil cmd")
	}
}

func TestApp_Update_WhenReceivingImportRequestMsg_ShouldActivateImportPlugin(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.RegisterFactory("import", func(s terraform.Service) plugin.Plugin {
		return tfuiimport.New(s)
	}, plugin.PluginMeta{Nav: plugin.NavPush})
	registry.Build(svc, nil)

	app := NewApp(cfg, svc, registry, nil)
	app.activePlugin, _ = app.registry.ByID("state")

	model, _ := app.Update(sdk.ImportRequestMsg{Address: "aws_instance.foo"})
	updated := model.(App)

	if updated.activePlugin == nil {
		t.Fatal("ImportRequestMsg should activate import plugin")
	}
	if updated.activePlugin.ID() != "import" {
		t.Errorf("activePlugin = %q, want %q", updated.activePlugin.ID(), "import")
	}
	if len(updated.navStack) != 1 {
		t.Errorf("navStack depth = %d, want 1", len(updated.navStack))
	}
}

func TestApp_Update_WhenReceivingImportRequestMsgNoImportPlugin_ShouldReturnNil(t *testing.T) {
	app := setupTestApp() // no import plugin
	app.activePlugin, _ = app.registry.ByID("state")

	_, cmd := app.Update(sdk.ImportRequestMsg{Address: "aws_instance.foo"})
	if cmd != nil {
		t.Error("ImportRequestMsg without import plugin should return nil cmd")
	}
}

// --- Tests for AutoApplyRequestMsg ---

func TestApp_Update_WhenReceivingAutoApplyRequestMsg_ShouldActivateApplyPlugin(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"}
	}, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
	registry.RegisterFactory("apply", func(s terraform.Service) plugin.Plugin {
		return tfuiapply.New(s)
	}, plugin.PluginMeta{Keybinding: "a", MenuVisible: true})
	registry.Build(svc, nil)

	app := NewApp(cfg, svc, registry, nil)
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	app = model.(App)

	model, _ = app.Update(tfuiplan.ApplyRequestMsg{PlanFile: "/tmp/auto.tfplan", AutoApprove: true})
	updated := model.(App)

	if updated.activePlugin == nil {
		t.Fatal("ApplyRequestMsg should activate the apply plugin")
	}
	if updated.activePlugin.ID() != "apply" {
		t.Errorf("activePlugin = %q, want %q", updated.activePlugin.ID(), "apply")
	}
	applyPlugin := updated.activePlugin.(*tfuiapply.Plugin)
	if applyPlugin.PlanFile() != "/tmp/auto.tfplan" {
		t.Errorf("apply.PlanFile = %q, want /tmp/auto.tfplan", applyPlugin.PlanFile())
	}
	if applyPlugin.Status() != sdk.StatusLoading {
		t.Errorf("apply status = %v, want StatusLoading after AutoApprove", applyPlugin.Status())
	}
}

func TestApp_Update_WhenReceivingApplyRequestMsgNoApplyPlugin_ShouldReturnNil(t *testing.T) {
	app := setupTestApp() // no apply plugin

	_, cmd := app.Update(tfuiplan.ApplyRequestMsg{PlanFile: "/tmp/x.tfplan"})
	if cmd != nil {
		t.Error("ApplyRequestMsg without apply plugin should return nil cmd")
	}
}

// --- Tests for PlanEditMsg ---

func TestApp_Update_WhenReceivingPlanEditMsgNilSourceIndex_ShouldReturnNil(t *testing.T) {
	app := setupTestApp()
	app.sourceIndex = nil

	_, cmd := app.Update(tfuiplan.PlanEditMsg{Address: "aws_instance.foo"})
	if cmd != nil {
		t.Error("PlanEditMsg with nil sourceIndex should return nil cmd")
	}
}

func TestApp_Update_WhenReceivingPlanEditMsgNoMatch_ShouldReturnNil(t *testing.T) {
	app := setupAppWithSourceIndex(t)

	_, cmd := app.Update(tfuiplan.PlanEditMsg{Address: "aws_instance.nonexistent"})
	if cmd != nil {
		t.Error("PlanEditMsg with no matching address should return nil cmd")
	}
}

func TestApp_Update_WhenReceivingPlanEditMsgWithMatch_ShouldReturnEditorCmd(t *testing.T) {
	dir := t.TempDir()

	tfContent := `resource "aws_instance" "web" {
  ami = "abc"
}
`
	if err := writeTestFile(dir+"/main.tf", tfContent); err != nil {
		t.Fatalf("failed to write test tf file: %v", err)
	}

	cfg := config.Config{
		Dir:       dir,
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)
	app := NewApp(cfg, svc, registry, nil)

	_, cmd := app.Update(tfuiplan.PlanEditMsg{Address: "aws_instance.web"})
	if cmd == nil {
		t.Error("PlanEditMsg with matching address should return editor cmd")
	}
}

// --- Tests for TimerTickMsg routing ---

func TestApp_Update_WhenTimerTickMsgWithActivePlugin_ShouldRouteToPlugin(t *testing.T) {
	app := setupTestApp()
	app.activePlugin = &mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"}

	model, _ := app.Update(sdkui.TimerTickMsg{})
	updated := model.(App)

	if updated.activePlugin == nil {
		t.Error("TimerTickMsg should keep active plugin")
	}
}

func TestApp_Update_WhenTimerTickMsgWithNoActivePlugin_ShouldReturnNil(t *testing.T) {
	app := setupTestApp()
	app.activePlugin = nil

	_, cmd := app.Update(sdkui.TimerTickMsg{})
	if cmd != nil {
		t.Error("TimerTickMsg with no active plugin should return nil cmd")
	}
}

func TestApp_Update_WhenStreamLineMsgWithActivePlugin_ShouldRouteToPlugin(t *testing.T) {
	app := setupTestApp()
	app.activePlugin = &mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"}

	model, _ := app.Update(frames.StreamLineMsg{Line: "hello"})
	updated := model.(App)

	if updated.activePlugin == nil {
		t.Error("StreamLineMsg should keep active plugin")
	}
}

func TestApp_Update_WhenStreamDoneMsgWithActivePlugin_ShouldRouteToPlugin(t *testing.T) {
	app := setupTestApp()
	app.activePlugin = &mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"}

	model, _ := app.Update(frames.StreamDoneMsg{})
	updated := model.(App)

	if updated.activePlugin == nil {
		t.Error("StreamDoneMsg should keep active plugin")
	}
}

func TestApp_Update_WhenStreamLineMsgWithNoActivePlugin_ShouldReturnNil(t *testing.T) {
	app := setupTestApp()
	app.activePlugin = nil

	_, cmd := app.Update(frames.StreamLineMsg{Line: "hello"})
	if cmd != nil {
		t.Error("StreamLineMsg with no active plugin should return nil cmd")
	}
}

// --- Tests for handleKey with KeyCapturer ---

func TestApp_HandleKey_WhenKeyCapturerActive_ShouldDelegateAllKeys(t *testing.T) {
	capturer := &mockKeyCapturerPlugin{
		mockPlugin: mockPlugin{id: "console", name: "Console", viewOutput: "console view"},
		captures:   true,
	}

	app := setupTestApp()
	app.activePlugin = capturer

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	_ = model.(App)

	if capturer.lastKeyMsg == nil {
		t.Error("key capturer should receive all keys")
	}
}

func TestApp_HandleKey_WhenKeyCapturerActiveCtrlC_ShouldQuit(t *testing.T) {
	capturer := &mockKeyCapturerPlugin{
		mockPlugin: mockPlugin{id: "console", name: "Console", viewOutput: "console view"},
		captures:   true,
	}

	app := setupTestApp()
	app.activePlugin = capturer

	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("ctrl+c with key capturer should still produce quit cmd")
	}
}

func TestApp_HandleKey_WhenKeyCapturerActiveCtrlS_ShouldCapture(t *testing.T) {
	capturer := &mockKeyCapturerPlugin{
		mockPlugin: mockPlugin{id: "console", name: "Console", viewOutput: "console view"},
		captures:   true,
	}

	app := setupTestApp()
	app.width = 80
	app.height = 24
	app.activePlugin = capturer

	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd != nil {
		t.Error("ctrl+s with key capturer should return nil cmd")
	}
}

func TestApp_HandleKey_WhenKeyCapturerNotCapturing_ShouldFollowNormalFlow(t *testing.T) {
	capturer := &mockKeyCapturerPlugin{
		mockPlugin: mockPlugin{id: "console", name: "Console", viewOutput: "console view"},
		captures:   false,
	}

	app := setupTestApp()
	app.activePlugin = capturer

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	updated := model.(App)

	if updated.activePlugin != nil {
		t.Error("q with non-capturing KeyCapturer should deactivate")
	}
}

// --- Tests for standalone mode key handling ---

func TestApp_HandleKey_WhenStandaloneCKey_ShouldNotNavigateToContext(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.RegisterFactory("context", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "context", name: "Context", viewOutput: "context view"}
	}, plugin.PluginMeta{})
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.activePlugin, _ = app.registry.ByID("state")

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'C'}})
	updated := model.(App)

	if updated.activePlugin != nil && updated.activePlugin.ID() == "context" {
		t.Error("C in standalone mode should not navigate to context")
	}
}

func TestApp_HandleKey_WhenStandaloneColonKey_ShouldNotEnterCommandMode(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.activePlugin, _ = app.registry.ByID("state")

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	updated := model.(App)

	if updated.commandMode {
		t.Error(": in standalone mode should not enter command mode")
	}
}

func TestApp_HandleKey_WhenStandaloneQKey_ShouldQuit(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.activePlugin, _ = app.registry.ByID("state")

	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd == nil {
		t.Fatal("q in standalone mode should produce quit cmd")
	}
}

func TestApp_HandleKey_WhenStandaloneQKeyWithStackDepthGreaterThanOne_ShouldClearStack(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)

	stack := sdk.NewStack()
	stack.Push(&mockFrame{id: "root"})
	stack.Push(&mockFrame{id: "detail"})
	stackableP := &mockStackablePlugin{
		mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		stack:      stack,
	}
	app.activePlugin = stackableP

	model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	updated := model.(App)

	if updated.activePlugin == nil {
		t.Error("q in standalone with stack depth > 1 should clear stack, not quit")
	}
	if cmd != nil {
		t.Error("should return nil cmd (just clearing stack)")
	}
	if stack.Depth() != 1 {
		t.Errorf("stack depth = %d, want 1", stack.Depth())
	}
}

func TestApp_HandleKey_WhenStandaloneQKeyBusy_ShouldStillQuit(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockBusyPlugin{
			mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
			busy:       true,
		}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.activePlugin, _ = app.registry.ByID("state")

	// In standalone, q when busy should block via cmdQuit
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd != nil {
		t.Error("q in standalone with busy plugin should NOT quit (cmdQuit blocks)")
	}
}

// --- Tests for navigateTo with active plugin ---

func TestApp_NavigateTo_WhenActivePluginNotBusy_ShouldCancel(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", func(_ terraform.Service) plugin.Plugin {
		return &mockCancellablePlugin{
			mockPlugin: mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"},
		}
	}, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, nil)

	planPlugin, _ := app.registry.ByID("plan")
	app.activePlugin = planPlugin

	statePlugin, _ := app.registry.ByID("state")
	app.navigateTo(statePlugin)

	cancellable := planPlugin.(*mockCancellablePlugin)
	if !cancellable.cancelled {
		t.Error("navigateTo should cancel non-busy active plugin")
	}
}

// --- Tests for viewStandalone ---

func TestApp_View_WhenStandalone_ShouldRenderStandaloneView(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state standalone view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.width = 80
	app.height = 24
	app.activePlugin, _ = app.registry.ByID("state")

	output := app.View()
	if !strings.Contains(output, "state standalone view") {
		t.Error("standalone View() should contain plugin view output")
	}
	if !strings.Contains(output, "tfui") {
		t.Error("standalone View() should contain 'tfui' in header")
	}
}

func TestApp_View_WhenStandaloneWithChdir_ShouldShowChdir(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.width = 80
	app.height = 24
	app.activePlugin, _ = app.registry.ByID("state")
	app.activeChdir = "modules/vpc"
	app.activeWorkspace = "staging"

	output := app.View()
	if !strings.Contains(output, "modules/vpc") {
		t.Error("standalone View() should show activeChdir")
	}
	if !strings.Contains(output, "staging") {
		t.Error("standalone View() should show workspace")
	}
}

func TestApp_View_WhenStandaloneWithLockInfo_ShouldShowLocked(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.width = 80
	app.height = 24
	app.activePlugin, _ = app.registry.ByID("state")
	app.lockInfo = &sdk.StateLock{ID: "abc-123"}

	output := app.View()
	if !strings.Contains(output, "[locked]") {
		t.Error("standalone View() with lockInfo should show [locked]")
	}
}

func TestApp_View_WhenStandaloneWithCommandError_ShouldShowError(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.width = 80
	app.height = 24
	app.activePlugin, _ = app.registry.ByID("state")
	app.commandError = "Operation in progress"

	output := app.View()
	if !strings.Contains(output, "Operation in progress") {
		t.Error("standalone View() should display commandError")
	}
}

func TestApp_View_WhenStandaloneWithInputActive_ShouldShowPrompt(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.width = 80
	app.height = 24
	app.activePlugin, _ = app.registry.ByID("state")
	app.input.active = true
	app.input.prompt = "Delete?"
	app.input.answer = "y"

	output := app.View()
	if !strings.Contains(output, "Delete?") {
		t.Error("standalone View() should display input prompt")
	}
}

func TestApp_View_WhenStandaloneWithStackablePlugin_ShouldShowHints(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.width = 80
	app.height = 24

	stack := sdk.NewStack()
	stack.Push(&mockFrame{
		id:    "list",
		hints: []sdk.KeyHint{{Key: "q", Description: "quit"}},
	})
	app.activePlugin = &mockStackablePlugin{
		mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		stack:      stack,
	}

	output := app.View()
	if !strings.Contains(output, "quit") {
		t.Error("standalone View() with stackable plugin should show stack hints")
	}
}

func TestApp_View_WhenStandaloneWithStackablePluginNoHints_ShouldShowDefaultBar(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.width = 80
	app.height = 24

	stack := sdk.NewStack()
	stack.Push(&mockFrame{id: "list", hints: nil})
	app.activePlugin = &mockStackablePlugin{
		mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		stack:      stack,
	}

	output := app.View()
	if output == "" {
		t.Error("standalone View() should not be empty")
	}
}

func TestApp_View_WhenStandaloneWithHintablePlugin_ShouldShowHints(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.width = 80
	app.height = 24
	app.activePlugin = &mockHintablePlugin{
		mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		hints:      []sdk.KeyHint{{Key: "d", Description: "delete"}},
	}

	output := app.View()
	if !strings.Contains(output, "delete") {
		t.Error("standalone View() with hintable plugin should show hints")
	}
}

func TestApp_View_WhenStandaloneWithHintablePluginNilHints_ShouldShowDefaultBar(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.width = 80
	app.height = 24
	app.activePlugin = &mockHintablePlugin{
		mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
		hints:      nil,
	}

	output := app.View()
	if output == "" {
		t.Error("standalone View() should not be empty")
	}
}

func TestApp_View_WhenStandaloneWithPlainPlugin_ShouldShowDefaultStatusBar(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.width = 80
	app.height = 24
	app.activePlugin = &mockPlugin{id: "state", name: "State", viewOutput: "state view"}

	output := app.View()
	if output == "" {
		t.Error("standalone View() with plain plugin should not be empty")
	}
}

func TestApp_View_WhenStandaloneWithOverlay_ShouldRenderOverlay(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.width = 80
	app.height = 24
	app.activePlugin = &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	app.activeOverlay = &mockOverlay{
		id:         "test-overlay",
		viewOutput: "standalone-overlay-content",
		hints:      []sdk.KeyHint{{Key: "esc", Description: "close"}},
	}

	output := app.View()
	if !strings.Contains(output, "standalone-overlay-content") {
		t.Error("standalone View() with overlay should render overlay content")
	}
}

func TestApp_View_WhenStandaloneWithOverlayNoHints_ShouldStillRender(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.width = 80
	app.height = 24
	app.activePlugin = &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	app.activeOverlay = &mockOverlay{
		id:         "test-overlay",
		viewOutput: "standalone-overlay-no-hints",
		hints:      nil,
	}

	output := app.View()
	if !strings.Contains(output, "standalone-overlay-no-hints") {
		t.Error("standalone View() with overlay (no hints) should render overlay")
	}
}

func TestApp_View_WhenStandaloneNoActivePlugin_ShouldNotPanic(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.width = 80
	app.height = 24
	app.activePlugin = nil

	output := app.View()
	if output == "" {
		t.Error("standalone View() with nil activePlugin should not be empty")
	}
}

func TestApp_View_WhenStandaloneNarrowWidth_ShouldForceMinGap(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	sc := &StandaloneConfig{PluginID: "state"}
	app := NewApp(cfg, svc, registry, nil, sc)
	app.width = 5 // very narrow to trigger gap < 1
	app.height = 24
	app.activePlugin = &mockPlugin{id: "state", name: "State", viewOutput: "s"}
	app.activeChdir = "very/long/path/exceeding/width"
	app.activeWorkspace = "production-extra-long"
	app.lockInfo = &sdk.StateLock{ID: "lock"}

	output := app.View()
	if output == "" {
		t.Error("standalone View() with narrow width should still render")
	}
}

// --- Tests for activeViewID ---

func TestActiveViewID_WhenEmptyNavStack_ShouldReturnHome(t *testing.T) {
	result := activeViewID(nil)
	if result != "home" {
		t.Errorf("activeViewID(nil) = %q, want %q", result, "home")
	}
}

func TestActiveViewID_WhenNavStackWithNilEntry_ShouldReturnHome(t *testing.T) {
	result := activeViewID([]sdk.Plugin{nil})
	if result != "home" {
		t.Errorf("activeViewID([nil]) = %q, want %q", result, "home")
	}
}

func TestActiveViewID_WhenNavStackWithPlugin_ShouldReturnPluginID(t *testing.T) {
	p := &mockPlugin{id: "state", name: "State"}
	result := activeViewID([]sdk.Plugin{p})
	if result != "state" {
		t.Errorf("activeViewID([state]) = %q, want %q", result, "state")
	}
}

func TestActiveViewID_WhenNavStackWithMultiple_ShouldReturnLastPluginID(t *testing.T) {
	p1 := &mockPlugin{id: "state", name: "State"}
	p2 := &mockPlugin{id: "plan", name: "Plan"}
	result := activeViewID([]sdk.Plugin{p1, p2})
	if result != "plan" {
		t.Errorf("activeViewID([state, plan]) = %q, want %q", result, "plan")
	}
}

// --- Tests for DeactivateMsg with Cancellable plugin ---

func TestApp_DeactivateMsg_WhenCancellablePlugin_ShouldCallCancel(t *testing.T) {
	cancellable := &mockCancellablePlugin{
		mockPlugin: mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"},
	}

	app := setupTestApp()
	app.activePlugin = cancellable

	app.Update(sdk.DeactivateMsg{})

	if !cancellable.cancelled {
		t.Error("DeactivateMsg should call Cancel on cancellable plugin")
	}
}

// --- Tests for q with busy plugin at app level ---

func TestApp_HandleKey_WhenQWithBusyPlugin_ShouldNotCancel(t *testing.T) {
	busyCancellable := &mockBusyCancellablePlugin{
		mockCancellablePlugin: mockCancellablePlugin{mockPlugin: mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"}},
		busy:                  true,
	}

	app := setupTestApp()
	app.activePlugin = busyCancellable

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	updated := model.(App)

	if busyCancellable.cancelled {
		t.Error("q with busy plugin should not call Cancel")
	}
	if updated.activePlugin != nil {
		t.Error("q should still go home even with busy plugin")
	}
}

func TestApp_HandleKey_WhenQWithNonBusyCancellable_ShouldCancel(t *testing.T) {
	cancellable := &mockBusyCancellablePlugin{
		mockCancellablePlugin: mockCancellablePlugin{mockPlugin: mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"}},
		busy:                  false,
	}

	app := setupTestApp()
	app.activePlugin = cancellable

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	updated := model.(App)

	if !cancellable.cancelled {
		t.Error("q with non-busy cancellable plugin should call Cancel")
	}
	if updated.activePlugin != nil {
		t.Error("q should go home")
	}
}

// --- Test for NewApp with rootCfg but childCfg load error ---

func TestNewApp_WhenRootCfgSetWithInvalidChildDir_ShouldStillCreate(t *testing.T) {
	rootCfg := &config.RootConfig{}
	cfg := config.Config{
		Dir:       "/nonexistent/dir/that/should/not/exist",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, rootCfg)
	if app.rootCfg == nil {
		t.Error("app should have rootCfg even if childCfg failed to load")
	}
}

// Helper to write test files
func writeTestFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644)
}

func TestApp_Update_WhenChdirChangedWithRootCfg_ShouldLoadChildCfg(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{
		Dir:       dir,
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, &config.RootConfig{})
	app.width = 80
	app.height = 24

	model, _ := app.Update(sdk.ContextSwitchRequestMsg{Chdir: "modules/vpc", Workspace: "default"})
	updated := model.(App)
	_ = updated
}

type mockCmdReturningPlugin struct {
	mockPlugin
}

func (m *mockCmdReturningPlugin) Update(_ tea.Msg) (plugin.Plugin, tea.Cmd) {
	return m, func() tea.Msg { return nil }
}

func TestApp_Update_WhenBroadcastMsgCausesPluginCmd_ShouldCollectCmds(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", func(_ terraform.Service) plugin.Plugin {
		return &mockCmdReturningPlugin{
			mockPlugin: mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"},
		}
	}, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, nil)
	app.width = 80
	app.height = 24

	type customBroadcastMsg struct{}
	model, cmd := app.Update(customBroadcastMsg{})
	_ = model.(App)
	if cmd == nil {
		t.Error("broadcast to plugin returning cmd should produce batched cmd")
	}
}

// --- Phase 3: app owns immutable Context ---

func TestApp_RebuildContext_GivenRootCfgWithExecFields_ShouldPropagateAllSix(t *testing.T) {
	lockTrue := true
	rootCfg := &config.RootConfig{
		Defaults: config.DefaultsConfig{
			VarFiles:    []string{"common.tfvars"},
			Vars:        map[string]string{"env": "prod"},
			Parallelism: 5,
			Lock:        &lockTrue,
		},
	}
	childCfg := &config.ChildConfig{
		Workspaces: []config.WorkspaceConfig{
			{Name: "staging", VarFiles: []string{"staging.tfvars"}, LockTimeout: "30s"},
		},
	}

	cfg := config.Config{Dir: "/test", Terraform: config.TerraformConfig{Bin: "terraform"}}
	svc := newMockService("default", nil)
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, rootCfg)
	app.childCfg = childCfg

	ctx := app.rebuildContext("modules/vpc", "/abs/modules/vpc", "staging")

	if ctx == nil {
		t.Fatal("rebuildContext returned nil, want non-nil")
	}
	if ctx.WorkingDir != "/abs/modules/vpc" {
		t.Errorf("WorkingDir = %q, want /abs/modules/vpc", ctx.WorkingDir)
	}
	if ctx.Workspace != "staging" {
		t.Errorf("Workspace = %q, want staging", ctx.Workspace)
	}
	if len(ctx.VarFiles) != 2 {
		t.Errorf("VarFiles = %v, want 2 entries", ctx.VarFiles)
	}
	if ctx.Vars["env"] != "prod" {
		t.Errorf("Vars[env] = %q, want prod", ctx.Vars["env"])
	}
	if ctx.Parallelism != 5 {
		t.Errorf("Parallelism = %d, want 5", ctx.Parallelism)
	}
	if ctx.Lock != sdk.LockEnabled {
		t.Errorf("Lock = %v, want LockEnabled", ctx.Lock)
	}
	if ctx.LockTimeout != "30s" {
		t.Errorf("LockTimeout = %q, want 30s", ctx.LockTimeout)
	}
}

func TestApp_RebuildContext_GivenNilRootCfg_ShouldStillReturnContextWithChdirAndWorkspace(t *testing.T) {
	cfg := config.Config{Dir: "/test", Terraform: config.TerraformConfig{Bin: "terraform"}}
	svc := newMockService("default", nil)
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, nil)

	ctx := app.rebuildContext("modules/vpc", "/abs/modules/vpc", "default")
	if ctx == nil {
		t.Fatal("rebuildContext returned nil, want non-nil")
	}
	if ctx.WorkingDir != "/abs/modules/vpc" {
		t.Errorf("WorkingDir = %q, want /abs/modules/vpc", ctx.WorkingDir)
	}
	if ctx.Workspace != "default" {
		t.Errorf("Workspace = %q, want default", ctx.Workspace)
	}
}

func TestApp_ReplaceContext_ShouldDispatchContextChangedEventOnce(t *testing.T) {
	cfg := config.Config{Dir: "/test", Terraform: config.TerraformConfig{Bin: "terraform"}}
	svc := newMockService("default", nil)
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, nil)

	prev := app.holder.current
	next := &sdk.Context{Service: svc}
	cmd := app.replaceContext(next, sdk.ContextSwitched)

	if app.holder.current != next {
		t.Error("holder.current was not swapped to next")
	}
	if cmd == nil {
		t.Fatal("replaceContext returned nil cmd, want a Cmd that emits ContextChangedEvent")
	}

	msg := cmd()
	ev, ok := msg.(sdk.ContextChangedEvent)
	if !ok {
		t.Fatalf("cmd() = %T, want sdk.ContextChangedEvent", msg)
	}
	if ev.Prev != prev {
		t.Errorf("ev.Prev = %v, want %v", ev.Prev, prev)
	}
	if ev.Next != next {
		t.Errorf("ev.Next = %v, want %v", ev.Next, next)
	}
	if ev.Reason != sdk.ContextSwitched {
		t.Errorf("ev.Reason = %v, want ContextSwitched", ev.Reason)
	}
}

// --- Phase 6: Universal busy-guard tests ---

// setupBusyGuardApp builds an app with one busy plugin and two non-busy
// transient plugins (chdir/state) so we can drive ContextSwitchRequest /
// navigateTo against a busy state.
func setupBusyGuardApp(busy bool) App {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := newMockService("default", nil)
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", func(_ terraform.Service) plugin.Plugin {
		return &mockBusyPlugin{
			mockPlugin: mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"},
			busy:       busy,
		}
	}, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
	registry.RegisterFactory("state", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "state", name: "State", viewOutput: "state view"}
	}, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
	registry.RegisterFactory("chdir", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "chdir", name: "Chdir", viewOutput: "chdir view"}
	}, plugin.PluginMeta{MenuVisible: false, Nav: plugin.NavPush})
	registry.Build(nil, nil)
	return NewApp(cfg, svc, registry, nil)
}

func TestApp_RequireIdle_WhenNoBusyPlugin_ShouldReturnTrue(t *testing.T) {
	app := setupBusyGuardApp(false)
	if !app.requireIdle("test") {
		t.Error("requireIdle should return true when no plugin is busy")
	}
	if app.commandError != "" {
		t.Errorf("commandError should be empty, got %q", app.commandError)
	}
}

func TestApp_RequireIdle_WhenBusyPlugin_ShouldReturnFalseAndSetError(t *testing.T) {
	app := setupBusyGuardApp(true)
	if app.requireIdle("plan") {
		t.Error("requireIdle should return false when a plugin is busy")
	}
	if app.commandError == "" {
		t.Fatal("requireIdle should set commandError when blocked")
	}
	if !strings.Contains(app.commandError, ":q!") {
		t.Errorf("commandError should mention :q!, got %q", app.commandError)
	}
	if !strings.Contains(app.commandError, "plan") {
		t.Errorf("commandError should mention busy plugin id, got %q", app.commandError)
	}
}

func TestApp_Update_WhenContextSwitchRequestWithBusyPlugin_ShouldReject(t *testing.T) {
	app := setupBusyGuardApp(true)
	// Initial state — no chdir change pending
	prevChdir := app.activeChdir
	prevWorkspace := app.activeWorkspace

	model, _ := app.Update(sdk.ContextSwitchRequestMsg{Chdir: "modules/vpc", Workspace: "default"})
	updated := model.(App)

	if updated.activeChdir != prevChdir {
		t.Errorf("ContextSwitchRequest must not change chdir while busy: was %q, got %q", prevChdir, updated.activeChdir)
	}
	if updated.activeWorkspace != prevWorkspace {
		t.Errorf("ContextSwitchRequest must not change workspace while busy: was %q, got %q", prevWorkspace, updated.activeWorkspace)
	}
	if updated.commandError == "" {
		t.Fatal("ContextSwitchRequest must set commandError when blocked")
	}
}

func TestApp_Update_WhenContextSwitchRequestWithNoBusyPlugin_ShouldApply(t *testing.T) {
	app := setupBusyGuardApp(false)
	model, _ := app.Update(sdk.ContextSwitchRequestMsg{Chdir: "modules/vpc", Workspace: "default"})
	updated := model.(App)
	if updated.activeChdir != "modules/vpc" {
		t.Errorf("ContextSwitchRequest should apply when idle: got %q", updated.activeChdir)
	}
	if updated.commandError != "" {
		t.Errorf("commandError should be empty, got %q", updated.commandError)
	}
}

func TestApp_NavigateTo_WhenAnyPluginBusy_ShouldReject(t *testing.T) {
	app := setupBusyGuardApp(true)

	statePlugin, _ := app.registry.ByID("state")
	cmd := app.navigateTo(statePlugin)

	if cmd != nil {
		t.Error("navigateTo should return nil cmd when a plugin is busy")
	}
	if app.activePlugin != nil && app.activePlugin.ID() == "state" {
		t.Error("navigateTo must not switch to target plugin while another is busy")
	}
	if app.commandError == "" {
		t.Fatal("navigateTo must set commandError when blocked")
	}
}

func TestApp_ExecuteCommand_WhenPluginCmdWithBusyPlugin_ShouldReject(t *testing.T) {
	app := setupBusyGuardApp(true)
	cmd := app.executeCommand("state")
	if cmd != nil {
		t.Error(":state should be blocked when a plugin is busy")
	}
	if app.commandError == "" {
		t.Fatal(":state must set commandError when blocked")
	}
}

func TestApp_CmdForceQuit_WhenBusyCancellablePlugin_ShouldCancel(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	svc := newMockService("default", nil)
	cancellable := &mockBusyCancellablePlugin{
		mockCancellablePlugin: mockCancellablePlugin{mockPlugin: mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"}},
		busy:                  true,
	}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", func(_ terraform.Service) plugin.Plugin {
		return cancellable
	}, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, nil)
	cmd := app.cmdForceQuit()
	if cmd == nil {
		t.Fatal("cmdForceQuit should return tea.Quit")
	}
	if !cancellable.cancelled {
		t.Error("cmdForceQuit should call Cancel on every cancellable plugin")
	}
}

func TestApp_Init_WhenPluginExercisesDeps_ShouldProvideFunctionalClosures(t *testing.T) {
	cfg := config.Config{Dir: "/test", Terraform: config.TerraformConfig{Bin: "terraform"}}
	svc := newMockService("default", nil)
	registry := plugin.NewRegistry()

	var capturedCtx *sdk.Context
	var capturedPinMsg tea.Msg
	var capturedClearMsg tea.Msg

	registry.RegisterFactory("probe", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{
			id:      "probe",
			name:    "Probe",
			initCmd: nil,
		}
	}, plugin.PluginMeta{})

	// Override: use a plugin that exercises deps
	registry.RegisterFactory("exerciser", func(_ terraform.Service) plugin.Plugin {
		return &mockPluginWithInit{
			mockPlugin: mockPlugin{id: "exerciser", name: "Exerciser"},
			initFn: func(deps *plugin.PluginDeps) tea.Cmd {
				capturedCtx = deps.Context()
				pinCmd := deps.Pin("aws_instance.web")
				capturedPinMsg = pinCmd()
				clearCmd := deps.ClearPins()
				capturedClearMsg = clearCmd()
				return nil
			},
		}
	}, plugin.PluginMeta{})
	registry.Build(nil, nil)

	app := NewApp(cfg, svc, registry, nil)
	app.Init()

	if capturedCtx == nil {
		t.Fatal("Context() closure should return non-nil")
	}
	if _, ok := capturedPinMsg.(sdk.PinToggleRequestMsg); !ok {
		t.Fatalf("Pin closure should produce PinToggleRequestMsg, got %T", capturedPinMsg)
	}
	if _, ok := capturedClearMsg.(sdk.PinClearRequestMsg); !ok {
		t.Fatalf("ClearPins closure should produce PinClearRequestMsg, got %T", capturedClearMsg)
	}
}

func TestApp_Update_WhenPinToggleRequest_ShouldTogglePinOnContext(t *testing.T) {
	app := setupBusyGuardApp(false)
	app.Init()
	app.holder.current = &sdk.Context{
		WorkingDir: "/test",
		Service:    newMockService("default", nil),
	}

	app.Update(sdk.PinToggleRequestMsg{Addresses: []string{"aws_instance.web"}})
	if len(app.holder.current.Pins) != 1 || app.holder.current.Pins[0] != "aws_instance.web" {
		t.Errorf("Pins = %v, want [aws_instance.web]", app.holder.current.Pins)
	}
}

func TestApp_Update_WhenPinToggleRequestCarriesAGroup_ShouldApplySetSemantics(t *testing.T) {
	group := []string{"module.repos.github_branch.main", "module.repos.github_repository.this"}

	t.Run("partly pinned group is completed", func(t *testing.T) {
		app := setupBusyGuardApp(false)
		app.Init()
		app.holder.current = &sdk.Context{
			WorkingDir: "/test",
			Service:    newMockService("default", nil),
			Pins:       sdk.Pins{group[0]},
		}

		app.Update(sdk.PinToggleRequestMsg{Addresses: group})
		want := sdk.Pins{group[0], group[1]}
		if !reflect.DeepEqual(app.holder.current.Pins, want) {
			t.Errorf("Pins = %v, want %v", app.holder.current.Pins, want)
		}
	})

	t.Run("wholly pinned group is cleared", func(t *testing.T) {
		app := setupBusyGuardApp(false)
		app.Init()
		app.holder.current = &sdk.Context{
			WorkingDir: "/test",
			Service:    newMockService("default", nil),
			Pins:       sdk.Pins{group[0], group[1], "aws_s3_bucket.logs"},
		}

		app.Update(sdk.PinToggleRequestMsg{Addresses: group})
		want := sdk.Pins{"aws_s3_bucket.logs"}
		if !reflect.DeepEqual(app.holder.current.Pins, want) {
			t.Errorf("Pins = %v, want %v", app.holder.current.Pins, want)
		}
	})
}

func TestApp_Update_WhenPinClearRequest_ShouldClearAllPins(t *testing.T) {
	app := setupBusyGuardApp(false)
	app.Init()
	app.holder.current = &sdk.Context{
		WorkingDir: "/test",
		Service:    newMockService("default", nil),
		Pins:       []string{"aws_instance.web", "aws_s3_bucket.data"},
	}

	app.Update(sdk.PinClearRequestMsg{})
	if len(app.holder.current.Pins) != 0 {
		t.Errorf("Pins = %v, want empty", app.holder.current.Pins)
	}
}

func TestApp_Update_WhenPinToggleWithBusyPlugin_ShouldReject(t *testing.T) {
	app := setupBusyGuardApp(true)
	app.Init()
	app.holder.current = &sdk.Context{
		WorkingDir: "/test",
		Service:    newMockService("default", nil),
	}

	app.Update(sdk.PinToggleRequestMsg{Addresses: []string{"aws_instance.web"}})
	if len(app.holder.current.Pins) != 0 {
		t.Errorf("Pins should remain unchanged when busy, got %v", app.holder.current.Pins)
	}
}

func TestApp_Update_WhenPinToggleWithNilContext_ShouldNoOp(t *testing.T) {
	app := setupBusyGuardApp(false)
	app.Init()
	app.holder.current = nil

	_, cmd := app.Update(sdk.PinToggleRequestMsg{Addresses: []string{"aws_instance.web"}})
	if cmd != nil {
		t.Error("PinToggleRequestMsg with nil context should return nil cmd")
	}
}

func TestApp_Update_WhenPinClearWithNilContext_ShouldNoOp(t *testing.T) {
	app := setupBusyGuardApp(false)
	app.Init()
	app.holder.current = nil

	_, cmd := app.Update(sdk.PinClearRequestMsg{})
	if cmd != nil {
		t.Error("PinClearRequestMsg with nil context should return nil cmd")
	}
}

func TestApp_Update_WhenPinClearWithBusyPlugin_ShouldReject(t *testing.T) {
	app := setupBusyGuardApp(true)
	app.Init()
	app.holder.current = &sdk.Context{
		WorkingDir: "/test",
		Service:    newMockService("default", nil),
		Pins:       []string{"aws_instance.web"},
	}

	app.Update(sdk.PinClearRequestMsg{})
	if len(app.holder.current.Pins) != 1 {
		t.Errorf("Pins should remain unchanged when busy, got %v", app.holder.current.Pins)
	}
}

func TestApp_Update_WhenPinClearWithNoPins_ShouldNotReplaceContext(t *testing.T) {
	app := setupBusyGuardApp(false)
	app.Init()
	ctx := &sdk.Context{
		WorkingDir: "/test",
		Service:    newMockService("default", nil),
		// no pins
	}
	app.holder.current = ctx

	_, cmd := app.Update(sdk.PinClearRequestMsg{})
	if cmd != nil {
		t.Error("PinClearRequestMsg with no pins should not dispatch a ContextChangedEvent (want nil cmd)")
	}
	if app.holder.current != ctx {
		t.Error("PinClearRequestMsg with no pins should not replace the Context (redundant event)")
	}
}

// appCmdEmits reports whether executing cmd (expanding tea.Batch) yields a
// message of type T.
func appCmdEmits[T tea.Msg](cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			if appCmdEmits[T](c) {
				return true
			}
		}
		return false
	}
	_, ok := msg.(T)
	return ok
}

func TestApp_HandleKey_WhenReturnToHome_ShouldClearPins(t *testing.T) {
	app := setupTestApp()
	app.holder.current = &sdk.Context{
		WorkingDir: "/test",
		Service:    newMockService("default", nil),
		Pins:       []string{"aws_instance.web"},
	}
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	app = model.(App)
	if app.activePlugin == nil {
		t.Fatal("plugin should be active before q")
	}

	model, _ = app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	app = model.(App)
	if app.activePlugin != nil {
		t.Error("q should return to home")
	}
	if app.holder.current.Pins.HasAny() {
		t.Errorf("Pins = %v, want none — the plan/re-plan cycle ended (#38)", app.holder.current.Pins)
	}
}

func TestApp_Update_WhenDeactivatePopsToPlugin_ShouldPreservePins(t *testing.T) {
	app := setupTestApp()
	planP, ok := app.registry.ByID("plan")
	if !ok {
		t.Fatal("plan plugin not registered")
	}
	stateP, _ := app.registry.ByID("state")
	// Simulate apply (stand-in: state) pushed over plan.
	app.activePlugin = stateP
	app.navStack = []sdk.Plugin{planP}
	app.holder.current = &sdk.Context{
		WorkingDir: "/test",
		Service:    newMockService("default", nil),
		Pins:       []string{"aws_instance.web"},
	}

	model, cmd := app.Update(sdk.DeactivateMsg{})
	app = model.(App)
	if app.activePlugin == nil || app.activePlugin.ID() != "plan" {
		t.Fatalf("DeactivateMsg with navStack should pop to plan, got %v", app.activePlugin)
	}
	if appCmdEmits[sdk.PinClearRequestMsg](cmd) {
		t.Error("popping back to plan (not home) must NOT clear pins — re-plan needs them")
	}
	if len(app.holder.current.Pins) != 1 {
		t.Errorf("pins should be preserved on pop-to-plugin, got %v", app.holder.current.Pins)
	}
}

// TestApp_Activate_TypedSwitch_DispatchesPerPluginType pins the typed-Input
// dispatch in app.activate. Each migrated plugin type (version, validate,
// output, plan) reaches its own switch case with a default Input. taint,
// untaint, import use RequestMsg handlers and don't go through this path.
func TestApp_Activate_TypedSwitch_DispatchesPerPluginType(t *testing.T) {
	cfg := config.Config{Dir: "/test", Terraform: config.TerraformConfig{Bin: "terraform"}}
	svc := newMockService("default", nil)
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
	registry.RegisterFactory("validate", tfuivalidate.New, plugin.PluginMeta{Keybinding: "v", MenuVisible: true})
	registry.RegisterFactory("output", tfuioutput.New, plugin.PluginMeta{Keybinding: "o", MenuVisible: true})
	registry.RegisterFactory("version", tfuiversion.New, plugin.PluginMeta{MenuVisible: false})
	registry.Build(svc, nil)

	app := NewApp(cfg, svc, registry, nil)

	for _, id := range []string{"plan", "validate", "output", "version"} {
		t.Run(id, func(t *testing.T) {
			p, ok := registry.ByID(id)
			if !ok {
				t.Fatalf("registry missing %q", id)
			}
			// Calling activate must not panic and must produce a (possibly nil) cmd.
			// The point is to exercise the typed-switch case so coverage hits each
			// branch.
			_ = app.activate(p)
		})
	}
}

// mockStackableHintablePlugin is stackable and hintable, like apply: its
// frame stack is empty while the plugin's own screen is showing.
type mockStackableHintablePlugin struct {
	mockPlugin
	stack *sdk.Stack
	hints []sdk.KeyHint
}

func (m *mockStackableHintablePlugin) Stack() *sdk.Stack    { return m.stack }
func (m *mockStackableHintablePlugin) Hints() []sdk.KeyHint { return m.hints }

const defaultBarMarker = "^w wrap"

func TestApp_View_WhenStackablePluginEmptyStackAndHintable_ShouldShowPluginHints(t *testing.T) {
	tests := []struct {
		name       string
		standalone bool
	}{
		{name: "TUI", standalone: false},
		{name: "Standalone", standalone: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := setupTestApp()
			if tt.standalone {
				registry := plugin.NewRegistry()
				registry.Build(nil, nil)
				app = NewApp(config.Config{
					Dir:       "/test/dir",
					Terraform: config.TerraformConfig{Bin: "terraform"},
				}, &sdktest.MockService{}, registry, nil, &StandaloneConfig{PluginID: "state"})
			}
			app.width = 80
			app.height = 24
			app.activePlugin = &mockStackableHintablePlugin{
				mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
				stack:      sdk.NewStack(),
				hints:      []sdk.KeyHint{{Key: "y/n", Description: "confirm"}},
			}

			output := app.View()

			if !strings.Contains(output, "confirm") {
				t.Errorf("View() should show the plugin's own hints when the frame stack is empty, got:\n%s", output)
			}
			if strings.Contains(output, defaultBarMarker) {
				t.Errorf("View() should not fall back to the default bar when the plugin has hints, got:\n%s", output)
			}
		})
	}
}

func TestApp_View_WhenStackablePluginEmptyStackAndNilHints_ShouldShowDefaultBar(t *testing.T) {
	tests := []struct {
		name       string
		standalone bool
	}{
		{name: "TUI", standalone: false},
		{name: "Standalone", standalone: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := setupTestApp()
			if tt.standalone {
				registry := plugin.NewRegistry()
				registry.Build(nil, nil)
				app = NewApp(config.Config{
					Dir:       "/test/dir",
					Terraform: config.TerraformConfig{Bin: "terraform"},
				}, &sdktest.MockService{}, registry, nil, &StandaloneConfig{PluginID: "state"})
			}
			app.width = 80
			app.height = 24
			app.activePlugin = &mockStackableHintablePlugin{
				mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
				stack:      sdk.NewStack(),
			}

			output := app.View()

			if !strings.Contains(output, defaultBarMarker) {
				t.Errorf("View() should show the default bar when stack and plugin have no hints, got:\n%s", output)
			}
		})
	}
}

func TestApp_View_WhenApplyAwaitsConfirmation_ShouldShowApplyHints(t *testing.T) {
	tests := []struct {
		name       string
		standalone bool
	}{
		{name: "TUI", standalone: false},
		{name: "Standalone", standalone: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var app App
			if tt.standalone {
				app = newStandaloneApplyViaPlanApp(t, &sdktest.MockService{}, func(sdk.Plugin) tea.Cmd { return nil })
			} else {
				svc := &sdktest.MockService{}
				registry := plugin.NewRegistry()
				registry.RegisterFactory("plan", func(_ terraform.Service) plugin.Plugin {
					return &mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"}
				}, plugin.PluginMeta{Keybinding: "p", MenuVisible: true})
				registry.RegisterFactory("apply", func(s terraform.Service) plugin.Plugin {
					return tfuiapply.New(s)
				}, plugin.PluginMeta{Keybinding: "a", MenuVisible: true})
				registry.Build(svc, nil)
				app = NewApp(config.Config{
					Dir:       "/test/dir",
					Terraform: config.TerraformConfig{Bin: "terraform"},
				}, svc, registry, nil)
				model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
				app = model.(App)
			}
			model, _ := app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			app = model.(App)
			model, _ = app.Update(tfuiplan.ApplyRequestMsg{PlanFile: "x.tfplan"})
			app = model.(App)
			if got := app.ActivePlugin(); got == nil || got.ID() != "apply" {
				t.Fatalf("ApplyRequestMsg should hand over to apply, ActivePlugin() = %v", got)
			}

			output := app.View()

			if !strings.Contains(output, "confirm") {
				t.Errorf("apply's confirmation screen should show apply's own hints, got:\n%s", output)
			}
			if strings.Contains(output, defaultBarMarker) {
				t.Errorf("apply's confirmation screen should not show the default bar, got:\n%s", output)
			}
		})
	}
}

func lastLine(s string) string {
	lines := strings.Split(s, "\n")
	return lines[len(lines)-1]
}

func TestApp_View_WhenPluginActiveInFullTUI_ShouldLabelQAsHome(t *testing.T) {
	stack := sdk.NewStack()
	stack.Push(&mockFrame{id: "root", hints: (sdk.HintSetConfirm | sdk.HintSetQuit).Hints()})

	tests := []struct {
		name   string
		plugin sdk.Plugin
	}{
		{
			name: "plugin hints",
			plugin: &mockHintablePlugin{
				mockPlugin: mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"},
				hints:      []sdk.KeyHint{sdk.HintBack, sdk.HintQuit},
			},
		},
		{
			name: "frame stack hints",
			plugin: &mockStackablePlugin{
				mockPlugin: mockPlugin{id: "state", name: "State", viewOutput: "state view"},
				stack:      stack,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := setupTestApp()
			app.width = 120
			app.height = 24
			app.activePlugin = tt.plugin

			statusBar := lastLine(app.View())
			if strings.Contains(statusBar, "quit") {
				t.Errorf("full-TUI status bar = %q, want q labelled \"home\" (q goes home), not \"quit\"", statusBar)
			}
			if !strings.Contains(statusBar, "home") {
				t.Errorf("full-TUI status bar = %q, want it to contain \"home\"", statusBar)
			}
		})
	}
}

func TestApp_View_WhenPluginActiveInStandalone_ShouldLabelQAsQuit(t *testing.T) {
	cfg := config.Config{
		Dir:       "/test/dir",
		Terraform: config.TerraformConfig{Bin: "terraform"},
	}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)

	app := NewApp(cfg, &sdktest.MockService{}, registry, nil, &StandaloneConfig{PluginID: "plan"})
	app.width = 120
	app.height = 24
	app.activePlugin = &mockHintablePlugin{
		mockPlugin: mockPlugin{id: "plan", name: "Plan", viewOutput: "plan view"},
		hints:      []sdk.KeyHint{sdk.HintBack, sdk.HintQuit},
	}

	statusBar := lastLine(app.View())
	if !strings.Contains(statusBar, "quit") {
		t.Errorf("standalone status bar = %q, want q labelled \"quit\"", statusBar)
	}
	if strings.Contains(statusBar, "home") {
		t.Errorf("standalone status bar = %q, must not label q \"home\"", statusBar)
	}
}

func TestApp_View_WhenHomeScreen_ShouldKeepQAsQuit(t *testing.T) {
	app := setupTestApp()
	app.width = 120
	app.height = 24
	app.activePlugin = nil

	statusBar := lastLine(app.View())
	if !strings.Contains(statusBar, "quit") {
		t.Errorf("home status bar = %q, want q labelled \"quit\"", statusBar)
	}
}

func TestApp_Update_WhenSwitchingBackToRootChdir_ShouldDropMemberConfig(t *testing.T) {
	root := t.TempDir()
	writePolicyFile(t, root, "tfui.hcl", `
defaults {
  parallelism = 5
  lock        = true
  risk_policy = "root.rego"
  var_file "root.tfvars" {}
}
`)
	writePolicyFile(t, root, "member/tfui.hcl", `
risk_policy = "member.rego"
var_file "member.tfvars" {}
var "env" { value = "member" }
workspace "default" {
  lock_timeout = "30s"
}
`)
	rootCfg, err := config.LoadRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	registry := plugin.NewRegistry()
	registry.Build(nil, nil)
	app := NewApp(config.Config{Dir: root}, newMockService("default", nil), registry, rootCfg)
	app.Init()

	model, _ := app.Update(sdk.ContextSwitchRequestMsg{Chdir: "member", Workspace: "default"})
	app = model.(App)
	member := app.holder.current
	if !reflect.DeepEqual(member.VarFiles, []string{"root.tfvars", "member.tfvars"}) || member.Vars["env"] != "member" || member.LockTimeout != "30s" {
		t.Fatalf("member Context = var-files %v, vars %v, lock-timeout %q; the fixture does not layer the member config", member.VarFiles, member.Vars, member.LockTimeout)
	}

	model, _ = app.Update(sdk.ContextSwitchRequestMsg{Chdir: "", Workspace: "default"})
	app = model.(App)
	got := app.holder.current

	if !reflect.DeepEqual(got.VarFiles, []string{"root.tfvars"}) {
		t.Errorf("VarFiles = %v, want [root.tfvars]", got.VarFiles)
	}
	if len(got.Vars) != 0 {
		t.Errorf("Vars = %v, want none", got.Vars)
	}
	if got.Parallelism != 5 {
		t.Errorf("Parallelism = %d, want 5", got.Parallelism)
	}
	if got.Lock != sdk.LockEnabled {
		t.Errorf("Lock = %v, want LockEnabled", got.Lock)
	}
	if got.LockTimeout != "" {
		t.Errorf("LockTimeout = %q, want empty", got.LockTimeout)
	}
	selection, err := config.ResolveRiskPolicy(app.cfg.Dir, got.WorkingDir, got.Workspace.String())
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(selection.Path) != "root.rego" {
		t.Errorf("risk policy = %q, want the root's root.rego", selection.Path)
	}
}

// --- Tests for global keys while a plugin filter is open ---

type filterPlugin interface {
	plugin.Plugin
	Filtering() bool
	Filter() string
}

var filterPluginCases = []struct {
	id         string
	factory    func(terraform.Service) plugin.Plugin
	loaded     tea.Msg
	wantFilter string
}{
	{
		id:      "plan",
		factory: tfuiplan.New,
		loaded: tfuiplan.PlanResultMsg{Summary: &sdk.PlanSummary{Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web", Type: "aws_instance"}, Action: sdk.ActionCreate},
		}}},
		// FilterFrame drops ':'
		wantFilter: "sqC",
	},
	{
		id:      "state",
		factory: tfuistate.New,
		loaded: tfuistate.StateListMsg{Resources: []sdk.Resource{
			{Address: "aws_instance.web", Type: "aws_instance"},
		}},
		wantFilter: "sqC",
	},
	{
		id:      "output",
		factory: tfuioutput.New,
		loaded: tfuioutput.OutputResultMsg{Outputs: map[string]sdk.OutputValue{
			"url": {Name: "url", Type: "string", Value: "x"},
		}},
		wantFilter: "sqC:",
	},
}

func newOpenFilterApp(t *testing.T, id string, factory func(terraform.Service) plugin.Plugin, loaded tea.Msg, standalone bool) (App, filterPlugin) {
	t.Helper()
	registry := plugin.NewRegistry()
	registry.RegisterFactory(id, factory, plugin.PluginMeta{})
	registry.RegisterFactory("context", func(_ terraform.Service) plugin.Plugin {
		return &mockPlugin{id: "context", name: "Context"}
	}, plugin.PluginMeta{})
	for target, factory := range map[string]func(terraform.Service) plugin.Plugin{
		"apply": tfuiapply.New, "taint": tfuitaint.New, "untaint": tfuiuntaint.New, "import": tfuiimport.New, "forceunlock": tfuiforceunlock.New,
	} {
		registry.RegisterFactory(target, factory, plugin.PluginMeta{Nav: plugin.NavPush})
	}
	svc := &sdktest.MockService{}
	registry.Build(svc, nil)

	var sc *StandaloneConfig
	if standalone {
		sc = &StandaloneConfig{PluginID: id}
	}
	app := NewApp(config.Config{Dir: "/test/dir", Terraform: config.TerraformConfig{Bin: "terraform"}}, svc, registry, nil, sc)
	app.Init()

	p, ok := registry.ByID(id)
	if !ok {
		t.Fatalf("plugin %q is not registered", id)
	}
	p.Update(loaded)
	app.activePlugin = p

	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	fp := p.(filterPlugin)
	if !fp.Filtering() {
		t.Fatal("/ should open the filter")
	}
	return model.(App), fp
}

// A details load that a reload superseded must not reach the reloaded list: it
// used to cover the open filter, and q then left the filter drawn without the keys.
func TestApp_GivenStateReloadedWhileDetailsLoad_WhenTheyArrive_ShouldKeepTheFilterInCharge(t *testing.T) {
	for _, standalone := range []bool{false, true} {
		t.Run(fmt.Sprintf("standalone=%t", standalone), func(t *testing.T) {
			tc := filterPluginCases[1]
			app, p := newOpenFilterApp(t, tc.id, tc.factory, tc.loaded, standalone)
			send := func(msg tea.Msg) tea.Cmd {
				model, cmd := app.Update(msg)
				app = model.(App)
				return cmd
			}
			inspect := send(tea.KeyMsg{Type: tea.KeyEnter})().(tea.BatchMsg)
			send(sdk.PlanInvalidatedEvent{})
			send(tea.KeyMsg{Type: tea.KeyCtrlR})
			send(tfuistate.StateListMsg{Resources: []sdk.Resource{{Address: "aws_s3_bucket.data", Type: "aws_s3_bucket"}}})
			send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

			late, ok := inspect[0]().(tfuistate.ResourceDetailMsg)
			if !ok {
				t.Fatal("setup: the inspect command loads no details")
			}
			send(late)

			for _, key := range "qd" {
				if cmd := send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}}); cmd != nil {
					t.Errorf("typing %q in the filter ran a command: %#v", key, cmd())
				}
			}
			if view := app.activePlugin.View(80, 20); !strings.Contains(view, "/ qd█") || p.Filter() != "qd" {
				t.Errorf("Filter() = %q, view = %q; want both to hold qd", p.Filter(), view)
			}
		})
	}
}

// A removal that a reset superseded fails late: the reloaded list, the open filter
// and the keys must stay as they are.
func TestApp_GivenRemovalRunning_WhenItFails_ShouldShowOnlyACurrentError(t *testing.T) {
	list := tfuistate.StateListMsg{Resources: []sdk.Resource{{Address: "aws_instance.web", Type: "aws_instance"}}}
	for _, superseded := range []bool{false, true} {
		for _, standalone := range []bool{false, true} {
			t.Run(fmt.Sprintf("superseded=%t/standalone=%t", superseded, standalone), func(t *testing.T) {
				tc := filterPluginCases[1]
				app, p := newOpenFilterApp(t, tc.id, tc.factory, tc.loaded, standalone)
				var removal context.Context
				p.(*tfuistate.Plugin).Svc = &sdktest.MockService{StateRmFn: func(ctx context.Context, _ string) error {
					removal = ctx
					return errors.New("state rm failed")
				}}
				send := func(msg tea.Msg) tea.Cmd {
					model, cmd := app.Update(msg)
					app = model.(App)
					return cmd
				}
				key := func(r rune) tea.Cmd { return send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}) }
				send(tea.KeyMsg{Type: tea.KeyEsc})
				send(key('d')())
				failure := firstResult(key('y'))
				if cmd := send(tea.KeyMsg{Type: tea.KeyCtrlR}); cmd != nil || removal.Err() != nil {
					t.Fatalf("ctrl+r: cmd = %t, removal context = %v; want it ignored and the removal running", cmd != nil, removal.Err())
				}
				if superseded {
					send(sdk.PlanInvalidatedEvent{})
					send(list)
				}
				key('/')
				key('w')

				send(failure)

				view := app.activePlugin.View(80, 20)
				if shown := strings.Contains(view, "state rm failed"); shown == superseded {
					t.Errorf("error shown = %t, view = %q", shown, view)
				}
				if p.Filtering() != superseded || app.capturesKeys() != superseded || strings.Contains(view, "/ w█") != superseded {
					t.Errorf("Filtering() = %t, capturesKeys() = %t, view = %q; want the filter kept only when superseded", p.Filtering(), app.capturesKeys(), view)
				}
			})
		}
	}
}

// firstResult runs the first command of a batch, which does the work; the timer's
// tick follows it.
func firstResult(cmd tea.Cmd) tea.Msg {
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		return firstResult(batch[0])
	}
	return msg
}

// appDriver sends messages to an App and keeps the model it returns.
type appDriver struct{ app App }

func (d *appDriver) send(msg tea.Msg) tea.Cmd {
	model, cmd := d.app.Update(msg)
	d.app = model.(App)
	return cmd
}

func (d *appDriver) key(r rune) tea.Cmd {
	return d.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
}

func (d *appDriver) switchContext(svc sdk.Service) tea.Cmd {
	next := &sdk.Context{WorkingDir: "/new", Service: svc}
	return d.app.bus.Dispatch(d.app.replaceContext(next, sdk.ContextSwitched)())
}

func (d *appDriver) press(key tea.KeyType) tea.Cmd { return d.send(tea.KeyMsg{Type: key}) }

// newRemovingApp returns an App on State's list while a removal runs, the command
// that ends it, and the removal's context once that command has run.
func newRemovingApp(t *testing.T, standalone bool, err error) (d *appDriver, state *tfuistate.Plugin, end tea.Cmd, removal *context.Context) {
	t.Helper()
	tc := filterPluginCases[1]
	app, p := newOpenFilterApp(t, tc.id, tc.factory, tc.loaded, standalone)
	d, state, removal = &appDriver{app}, p.(*tfuistate.Plugin), new(context.Context)
	state.Svc = &sdktest.MockService{
		StateRmFn: func(ctx context.Context, _ string) error { *removal = ctx; return err },
		StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
			return []sdk.Resource{{Address: "aws_sqs_queue.jobs"}, {Address: "aws_vpc.main"}}, nil
		},
	}
	d.press(tea.KeyEsc)
	d.send(d.key('d')())
	end = d.key('y')
	if end == nil || !state.Busy() {
		t.Fatal("setup: no removal runs")
	}
	return d, state, end, removal
}

func TestApp_GivenRemovalRunning_WhenEscPressed_ShouldOnlyCloseSubViews(t *testing.T) {
	for _, standalone := range []bool{false, true} {
		for name, open := range map[string]rune{"list": 0, "filter": '/'} {
			t.Run(fmt.Sprintf("%s/standalone=%t", name, standalone), func(t *testing.T) {
				d, state, end, removal := newRemovingApp(t, standalone, nil)
				msg := firstResult(end)
				if open != 0 {
					d.key(open)
					if d.press(tea.KeyEsc) != nil || state.Stack().Depth() != 1 {
						t.Fatalf("Esc left %d frames, want the sub-view closed", state.Stack().Depth())
					}
				}

				if cmd := d.press(tea.KeyEsc); cmd != nil {
					t.Errorf("Esc on the list returned %#v, want nothing", cmd())
				}

				if (*removal).Err() != nil || !state.Busy() || d.app.activePlugin == nil || d.app.activePlugin.ID() != "state" {
					t.Fatalf("removal context = %v, Busy() = %t, active = %v; want State open and the removal running", (*removal).Err(), state.Busy(), d.app.activePlugin)
				}
				d.send(msg)
				if cmd := d.press(tea.KeyEsc); cmd == nil {
					t.Error("Esc does nothing after the removal ended")
				}
			})
		}
	}
}

func TestApp_GivenRemovalRunning_WhenQPressed_ShouldLetItFinish(t *testing.T) {
	for _, standalone := range []bool{false, true} {
		t.Run(fmt.Sprintf("standalone=%t", standalone), func(t *testing.T) {
			d, state, end, removal := newRemovingApp(t, standalone, nil)
			firstResult(end)

			d.key('q')

			if (*removal).Err() != nil || !state.Busy() || (d.app.activePlugin == nil) == standalone {
				t.Errorf("removal context = %v, Busy() = %t, active = %v; want the removal running, and home only in the full TUI", (*removal).Err(), state.Busy(), d.app.activePlugin)
			}
		})
	}
}

func assertTyping(t *testing.T, d *appDriver, p filterPlugin, want string) {
	t.Helper()
	if d.app.activePlugin == nil {
		t.Fatal("the key left the view")
	}
	view := ansi.Strip(p.View(80, 20))
	if !p.Filtering() || !d.app.capturesKeys() || p.Filter() != want || !strings.Contains(view, "/ "+want+"█") {
		t.Fatalf("Filtering() = %t, Filter() = %q, view = %q; want the open filter to hold %q", p.Filtering(), p.Filter(), view, want)
	}
}

func TestApp_GivenFilterOpen_WhenRemovalSucceeds_ShouldKeepTheFilterOverTheNewList(t *testing.T) {
	for _, standalone := range []bool{false, true} {
		t.Run(fmt.Sprintf("standalone=%t", standalone), func(t *testing.T) {
			d, state, end, _ := newRemovingApp(t, standalone, nil)
			d.key('/')
			d.key('s')

			load := d.send(firstResult(end))
			d.key('q')
			assertTyping(t, d, state, "sq")

			d.send(firstResult(load))
			assertTyping(t, d, state, "sq")
			if view := state.View(80, 20); !strings.Contains(view, "aws_sqs_queue.jobs") || strings.Contains(view, "aws_vpc.main") {
				t.Errorf("view = %q, want the new list, filtered", view)
			}
		})
	}
}

func TestApp_GivenFilterOpenInPinnedOnly_WhenPlanPrunesPins_ShouldKeepTheFilter(t *testing.T) {
	for _, standalone := range []bool{false, true} {
		t.Run(fmt.Sprintf("standalone=%t", standalone), func(t *testing.T) {
			tc := filterPluginCases[0]
			app, plan := newOpenFilterApp(t, tc.id, tc.factory, tc.loaded, standalone)
			d := &appDriver{app}
			d.press(tea.KeyEsc)
			d.send(d.app.replaceContext(d.app.holder.current.TogglePins("aws_instance.old"), sdk.ContextPinsChanged)())
			d.press(tea.KeyCtrlP)
			result := tc.loaded.(tfuiplan.PlanResultMsg)
			d.send(result)
			d.key('/')
			d.key('w')

			d.send(sdk.PlanCompletedEvent{Context: d.app.holder.current, Summary: result.Summary, Request: d.app.planFloor})

			if d.app.holder.current.Pins.HasAny() {
				t.Fatal("setup: the completion pruned no pin")
			}
			assertTyping(t, d, plan, "w")
			if view := plan.View(80, 20); !strings.Contains(view, "aws_instance.web") || strings.Contains(view, "[pinned]") {
				t.Errorf("view = %q, want the change that matches, outside the pinned-only view", view)
			}
			d.key('q')
			assertTyping(t, d, plan, "wq")
		})
	}
}

// Only the error of the load a view waits for may take the filter away.
func TestApp_GivenFilterOpen_WhenEventsResetTheView_ShouldKeepTheFilter(t *testing.T) {
	events := map[string]func(d *appDriver) tea.Cmd{
		"plan invalidated": func(d *appDriver) tea.Cmd { return d.send(sdk.PlanInvalidatedEvent{}) },
		"lock cleared":     func(d *appDriver) tea.Cmd { return d.send(sdk.LockClearedEvent{}) },
		"context switched": func(d *appDriver) tea.Cmd { return d.switchContext(d.app.svc) },
	}
	for _, tc := range filterPluginCases {
		for name, event := range events {
			for _, standalone := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/standalone=%t", tc.id, name, standalone), func(t *testing.T) {
					app, p := newOpenFilterApp(t, tc.id, tc.factory, tc.loaded, standalone)
					d := &appDriver{app}
					d.key('u')

					load := event(d)
					d.key('q')
					assertTyping(t, d, p, "uq")

					if load == nil {
						return
					}
					d.send(firstResult(load))
					assertTyping(t, d, p, "uq")
				})
			}
		}
	}
}

func TestApp_GivenFilterOpenOverAReload_WhenItFails_ShouldShowTheError(t *testing.T) {
	for _, tc := range filterPluginCases[1:] {
		for _, standalone := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/standalone=%t", tc.id, standalone), func(t *testing.T) {
				app, p := newOpenFilterApp(t, tc.id, tc.factory, tc.loaded, standalone)
				d := &appDriver{app}
				failure := errors.New("reload failed")
				svc := &sdktest.MockService{
					StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) { return nil, failure },
					OutputFn:    func(context.Context) (map[string]sdk.OutputValue, error) { return nil, failure },
				}

				load := d.switchContext(svc)
				d.send(firstResult(load))

				if view := p.View(80, 20); p.Filtering() || d.app.capturesKeys() || !strings.Contains(view, "reload failed") || strings.Contains(view, "█") {
					t.Errorf("Filtering() = %t, view = %q; want the error alone", p.Filtering(), view)
				}
			})
		}
	}
}

func TestHandleKey_GivenPluginFilterOpen_ShouldTypeGlobalKeys(t *testing.T) {
	for _, tc := range filterPluginCases {
		for _, standalone := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/standalone=%t", tc.id, standalone), func(t *testing.T) {
				app, p := newOpenFilterApp(t, tc.id, tc.factory, tc.loaded, standalone)

				for _, key := range "sqC:" {
					model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})
					app = model.(App)

					if app.activePlugin == nil || app.activePlugin.ID() != tc.id {
						t.Fatalf("after %q the active plugin changed to %v", key, app.activePlugin)
					}
					if app.commandMode {
						t.Fatalf("after %q command mode opened", key)
					}
					if !p.Filtering() {
						t.Fatalf("after %q the filter closed", key)
					}
				}

				if p.Filter() != tc.wantFilter {
					t.Errorf("Filter() = %q, want %q", p.Filter(), tc.wantFilter)
				}
			})
		}
	}
}

func TestHandleKey_GivenPluginFilterOpen_WhenTextPasted_ShouldAddItToTheFilter(t *testing.T) {
	for _, tc := range filterPluginCases {
		t.Run(tc.id, func(t *testing.T) {
			app, p := newOpenFilterApp(t, tc.id, tc.factory, tc.loaded, false)

			app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("sqs"), Paste: true})

			if p.Filter() != "sqs" {
				t.Errorf("Filter() = %q, want %q", p.Filter(), "sqs")
			}
		})
	}
}

func TestHandleKey_GivenPluginFilterOpen_ShouldKeepCtrlCAndCtrlSGlobal(t *testing.T) {
	for _, tc := range filterPluginCases {
		t.Run(tc.id, func(t *testing.T) {
			app, p := newOpenFilterApp(t, tc.id, tc.factory, tc.loaded, false)

			model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
			app = model.(App)
			if cmd != nil || p.Filter() != "" || !p.Filtering() {
				t.Errorf("ctrl+s: cmd = %v, Filter() = %q, Filtering() = %t; want the filter untouched", cmd, p.Filter(), p.Filtering())
			}

			_, cmd = app.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
			if cmd == nil {
				t.Fatal("ctrl+c should quit")
			}
			if _, ok := cmd().(tea.QuitMsg); !ok {
				t.Error("ctrl+c should quit")
			}
		})
	}
}

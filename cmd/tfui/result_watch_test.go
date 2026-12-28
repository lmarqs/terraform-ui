package main

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/macro"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/internal/ui"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
	tfuitaint "github.com/lmarqs/terraform-ui/plugins/taint"
	tfuiversion "github.com/lmarqs/terraform-ui/plugins/version"
)

// requester answers every message with one request.
type requester struct {
	sdk.Plugin
	request tea.Msg
}

func (r requester) Update(tea.Msg) (sdk.Plugin, tea.Cmd) {
	return r, func() tea.Msg { return r.request }
}

// requestThroughApp returns request as the program receives it from a plugin.
func requestThroughApp(t *testing.T, request tea.Msg) tea.Msg {
	t.Helper()
	svc := &sdktest.MockService{}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("requester", func(svc sdk.Service) sdk.Plugin {
		return requester{Plugin: tfuiversion.New(svc), request: request}
	}, plugin.PluginMeta{})
	registry.Build(svc, nil)
	app := ui.NewApp(config.Config{Dir: t.TempDir()}, svc, registry, nil)
	driver := macro.NewDriver(app, 80, 24)
	driver.Init()
	model, _ := app.Update(sdk.NavigateMsg{PluginID: "requester"})
	_, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("setup: the plugin made no request")
	}
	return cmd()
}

func TestResultWatch_WhenAMessageEndsTheWait_ShouldCountOnlyTheUsersQuitAsADrop(t *testing.T) {
	type resultMsg struct{}
	for _, tc := range []struct {
		name string
		msg  tea.Msg
		want bool
	}{
		{"a key", tea.KeyMsg{Type: tea.KeyCtrlC}, true},
		{"a request to leave", requestThroughApp(t, sdk.DeactivateMsg{}), true},
		{"a request to open a view", requestThroughApp(t, sdk.NavigateMsg{PluginID: "plan"}), false},
		{"a request for input", requestThroughApp(t, sdk.RequestInputMsg{}), false},
		{"a Context that terraform selected", requestThroughApp(t, sdk.ContextSwitchRequestMsg{Selected: true}), false},
		{"a result", resultMsg{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pending := true
			watch := &resultWatch{pending: func() bool { return pending }}

			watch.observe(nil, tc.msg)
			pending = false

			if got := watch.dropped(); got != tc.want {
				t.Errorf("dropped() = %t after %T, want %t", got, tc.msg, tc.want)
			}
		})
	}
}

func TestResultWatch_WhenTheUserQuitsBeforeAChangesInvalidation_ShouldNotCountADrop(t *testing.T) {
	const addr = "aws_instance.web"
	taint := func(p sdk.Plugin) []tea.Msg {
		run := p.(*tfuitaint.Plugin).Activate(tfuitaint.Input{Addrs: []string{addr}, AutoConfirm: true})
		return []tea.Msg{run().(tea.BatchMsg)[0]()}
	}
	stateEnds := func(result tea.Msg) func(sdk.Plugin) []tea.Msg {
		return func(sdk.Plugin) []tea.Msg { return []tea.Msg{result, tfuistate.StateListMsg{}} }
	}
	for _, tc := range []struct {
		name    string
		id      string
		factory func(sdk.Service) sdk.Plugin
		results func(sdk.Plugin) []tea.Msg
	}{
		{"taint", "taint", tfuitaint.New, taint},
		{"untaint", "untaint", tfuitaint.NewUntaint, taint},
		{"state delete", "state", tfuistate.New, stateEnds(tfuistate.StateDeletedMsg{Address: addr})},
		{"state move", "state", tfuistate.New, stateEnds(tfuistate.StateMovedMsg{Source: addr})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &sdktest.MockService{}
			registry := plugin.NewRegistry()
			registry.RegisterFactory(tc.id, tc.factory, plugin.PluginMeta{})
			registry.Build(svc, nil)
			p, _ := registry.ByID(tc.id)
			p.Init(sdktest.NewDeps(svc).Deps)
			watch := &resultWatch{pending: func() bool { return resultPending(registry, tc.id, tc.id) }}

			for _, msg := range tc.results(p) {
				watch.observe(nil, msg)
				p.Update(msg)
			}
			watch.observe(nil, tea.KeyMsg{Type: tea.KeyCtrlC})

			if watch.dropped() {
				t.Error("dropped() = true though terraform's result was taken")
			}
		})
	}
}

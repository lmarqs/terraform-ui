package ui

import (
	"context"
	"errors"
	"slices"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
	tfuitaint "github.com/lmarqs/terraform-ui/plugins/taint"
)

// stateActionsApp opens State with pins, also of rows that have gone since, and
// records every address that reaches terraform.
type stateActionsApp struct {
	app    App
	passed []string
	refuse string
}

func (s *stateActionsApp) record(_ context.Context, address string) error {
	s.passed = append(s.passed, address)
	if address == s.refuse {
		return errors.New("refused by terraform")
	}
	return nil
}

func (s *stateActionsApp) recordRemoval(_ context.Context, addresses ...string) error {
	s.passed = append(s.passed, addresses...)
	if slices.Contains(addresses, s.refuse) {
		return errors.New("refused by terraform")
	}
	return nil
}

func openStateListing(t *testing.T, size tea.WindowSizeMsg, listed []string, pins ...string) *stateActionsApp {
	t.Helper()
	s := &stateActionsApp{}
	rows := withMissing(listed, pins)
	svc := &sdktest.MockService{
		StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
			return resources(rows...), nil
		},
		StateRmFn: s.recordRemoval,
		TaintFn:   s.record,
		UntaintFn: s.record,
	}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", tfuistate.New, plugin.PluginMeta{})
	registry.RegisterFactory("taint", tfuitaint.New, plugin.PluginMeta{})
	registry.RegisterFactory("untaint", tfuitaint.NewUntaint, plugin.PluginMeta{})
	registry.Build(svc, nil)
	s.app = NewApp(config.Config{Dir: t.TempDir(), PreloadedData: true}, svc, registry, nil)
	drainPolicyAppCommand(&s.app, s.app.Init())
	s.send(size)
	s.send(sdk.NavigateMsg{PluginID: "state"})
	s.pin(pins...)
	if len(rows) > len(listed) {
		rows = listed
		s.send(tea.KeyMsg{Type: tea.KeyCtrlR})
	}
	return s
}

func (s *stateActionsApp) send(msg tea.Msg) {
	model, cmd := s.app.Update(msg)
	s.app = model.(App)
	drainPolicyAppCommand(&s.app, cmd)
}

func (s *stateActionsApp) press(keys string) {
	for _, k := range keys {
		s.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{k}})
	}
}

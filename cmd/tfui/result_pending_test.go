package main

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuioutput "github.com/lmarqs/terraform-ui/plugins/output"
	tfuitaint "github.com/lmarqs/terraform-ui/plugins/taint"
)

func TestResultPending_GivenWorkOfTheVerbOrAnotherView_ShouldReportWhatAQuitDrops(t *testing.T) {
	taint := func(p sdk.Plugin) tea.Cmd {
		return p.(*tfuitaint.Plugin).Activate(tfuitaint.Input{Addrs: []string{"aws_instance.web"}, AutoConfirm: true})
	}
	outputs := func(p sdk.Plugin) tea.Cmd { return p.(*tfuioutput.Plugin).Activate(tfuioutput.Input{}) }
	for _, tc := range []struct {
		name  string
		verb  string
		works string
		start func(sdk.Plugin) tea.Cmd
		want  bool
	}{
		{"a change of the verb", "taint", "taint", taint, true},
		{"a change of another view", "output", "taint", taint, true},
		{"a read of the verb", "output", "output", outputs, true},
		{"a read of another view", "taint", "output", outputs, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &sdktest.MockService{}
			registry := plugin.NewRegistry()
			registry.RegisterFactory("taint", tfuitaint.New, plugin.PluginMeta{})
			registry.RegisterFactory("output", tfuioutput.New, plugin.PluginMeta{})
			registry.Build(svc, nil)
			for _, p := range registry.All() {
				p.Init(sdktest.NewDeps(svc).Deps)
			}
			p, _ := registry.ByID(tc.works)

			run := tc.start(p)

			if got := resultPending(registry, tc.verb, tc.verb); got != tc.want {
				t.Errorf("resultPending() = %t while it runs, want %t", got, tc.want)
			}
			p.Update(run().(tea.BatchMsg)[0]())
			if resultPending(registry, tc.verb, tc.verb) {
				t.Error("resultPending() = true though terraform's result was taken")
			}
		})
	}
}

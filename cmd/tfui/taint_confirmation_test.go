package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/macro"
	"github.com/lmarqs/terraform-ui/internal/ui"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/plugins/taint"
	"github.com/lmarqs/terraform-ui/plugins/untaint"
)

// A standalone verb has no list that could show an address its question leaves out.
func TestStandaloneTaintAndUntaint_ShouldNameEveryAddressInFullBeforeY(t *testing.T) {
	six := make([]string, 6)
	for i := range six {
		six[i] = fmt.Sprintf("terraform_data.web[%d]", i)
	}
	pad := strings.Repeat("k", 80)
	long := fmt.Sprintf(`terraform_data.web["%sone%s"]`, pad, pad)
	longest := fmt.Sprintf(`terraform_data.web["%sone%s"]`, strings.Repeat(pad, 4), strings.Repeat(pad, 4))

	verbs := map[string]func(sdk.Plugin, []string) tea.Cmd{
		"taint": func(p sdk.Plugin, addrs []string) tea.Cmd {
			return p.(*taint.Plugin).Activate(taint.Input{Addrs: addrs})
		},
		"untaint": func(p sdk.Plugin, addrs []string) tea.Cmd {
			return p.(*untaint.Plugin).Activate(untaint.Input{Addrs: addrs})
		},
	}
	for verb, activate := range verbs {
		for name, addrs := range map[string][]string{
			"six":             six,
			"a long one of 2": {long, "terraform_data.other"},
			"a single long":   {longest},
		} {
			t.Run(verb+"/"+name, func(t *testing.T) {
				var passed []string
				record := func(_ context.Context, address string) error {
					passed = append(passed, address)
					return nil
				}
				svc := &sdktest.MockService{TaintFn: record, UntaintFn: record}
				cfg := config.Config{}
				registry := buildRegistry(svc, cfg, nil)
				d := macro.NewDriver(ui.NewApp(cfg, svc, registry, nil, &ui.StandaloneConfig{
					PluginID: verb,
					Activate: func(p sdk.Plugin) tea.Cmd { return activate(p, addrs) },
				}), 80, 24)
				d.Init()

				// bubbletea drops the lines that do not fit from the top.
				lines := strings.Split(ansi.Strip(d.View()), "\n")
				screen := strings.Join(lines[max(0, len(lines)-24):], "\n")
				shown := strings.Join(strings.Fields(screen), "")
				for _, part := range append(slices.Clone(addrs), "aint", "(y/n)") {
					if !strings.Contains(shown, part) {
						t.Errorf("screen lacks %q:\n%s", part, screen)
					}
				}
				if len(passed) != 0 {
					t.Fatalf("passed %q to terraform before any confirmation", passed)
				}
				d.SendKey("y")
				if !slices.Equal(passed, addrs) {
					t.Errorf("passed to terraform = %q, want %q", passed, addrs)
				}
			})
		}
	}
}

//go:build linux

package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/macro"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

const (
	loadedResource  = "aws_lambda_function.worker"
	loadedInState   = "aws_s3_bucket.data"
	plannedResource = "aws_lambda_function.from_terraform"
)

func newSeededMemberSession(t *testing.T) (*Session, seededApply) {
	t.Helper()
	s := newMemberProject(t, "member \"m\" {}\nmember \"n\" {}\n", map[string]string{"m": "", "n": ""})
	planned := strings.ReplaceAll(sessionPlanJSON, "worker", "from_terraform")
	if err := os.WriteFile(filepath.Join(s.dir, "shown.json"), []byte(planned), 0o600); err != nil {
		t.Fatal(err)
	}
	state, err := filepath.Abs(filepath.Join("..", "..", "tests", "fixtures", "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	settings, err := loadSettings(s.dir, s.dir)
	if err != nil {
		t.Fatal(err)
	}
	return &Session{
		rootCfg: settings.Root,
		cfg:     config.Config{Dir: s.dir, Chdir: "m", PreloadedData: true, Terraform: config.TerraformConfig{Bin: s.bin}},
		sources: PreseedSources{Plan: s.plan, State: state},
		effects: Effects{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}},
	}, s
}

func TestSessionRun_GivenLoadedPlanAndStateWithChdir_WhenTaped_ShouldShowThemUntilAMemberSwitch(t *testing.T) {
	session, s := newSeededMemberSession(t)
	switched := filepath.Join(s.dir, "switched.txt")
	tape := filepath.Join(s.dir, "session.tape")
	commands := []string{
		"key p", "wait view " + loadedResource, "key q",
		"key s", "wait view " + loadedInState, "key q",
		"key C", "key up", "key enter", "key down", "key enter", "key q",
		"key p", "screenshot " + switched,
	}
	if err := os.WriteFile(tape, []byte(strings.Join(commands, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	session.macro = MacroSpec{TapeURI: tape}

	if err := session.Run(); err != nil {
		t.Fatal(err)
	}

	view, err := os.ReadFile(switched)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(view), "Chdir: n") || strings.Contains(string(view), loadedResource) {
		t.Errorf("Plan after the switch = %s\nwant member n without the loaded plan", view)
	}
	recorded := session.effects.Stdout.(*bytes.Buffer).String()
	for _, member := range []string{"m", "n"} {
		if want := "-chdir=" + filepath.Join(s.dir, member) + " plan"; !strings.Contains(recorded, want) {
			t.Errorf("recorded commands = %q, want %q", recorded, want)
		}
	}
}

func TestApp_GivenLoadedPlanAndStateWithChdir_ShouldRunTerraformOnlyAfterAMemberSwitch(t *testing.T) {
	session, s := newSeededMemberSession(t)
	svc, _, err := session.buildService()
	if err != nil {
		t.Fatal(err)
	}
	registry := mustBuildRegistry(t, svc, session.cfg, session.rootCfg)
	defer registry.Shutdown()
	driver := macro.NewDriver(session.buildApp(svc, registry), 120, 40)
	driver.Init()
	show := func(plugin, resource string) {
		t.Helper()
		driver.SendMsg(sdk.NavigateMsg{PluginID: plugin})
		if err := driver.WaitUntil(context.Background(), func(view string) bool {
			return strings.Contains(view, resource)
		}, 5*time.Second); err != nil {
			t.Fatalf("%s does not show %s:\n%s", plugin, resource, driver.View())
		}
	}

	show("plan", loadedResource)
	show("state", loadedInState)
	assertOnlyAskedTheWorkspace(t, s)

	driver.SendMsg(sdk.ContextSwitchRequestMsg{Chdir: "n", Workspace: sdk.WorkspaceDefault})
	show("plan", plannedResource)
	if strings.Contains(driver.View(), loadedResource) {
		t.Errorf("Plan after the switch still shows the loaded plan:\n%s", driver.View())
	}
	if plans := callsOf(t, s, "plan"); len(plans) != 1 || !strings.HasPrefix(plans[0], filepath.Join(s.dir, "n")+" plan ") {
		t.Errorf("plans = %q, want one in n", plans)
	}
}

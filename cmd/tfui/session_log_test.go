package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/logging"
	"github.com/lmarqs/terraform-ui/internal/macro"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/internal/ui"
)

// pressedKeys returns the keys the debug log records, in order.
func pressedKeys(t *testing.T, log string) string {
	t.Helper()
	var keys []string
	for _, line := range strings.Split(strings.TrimSpace(log), "\n") {
		var entry struct{ Msg, Key string }
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		if entry.Msg == "key.press" {
			keys = append(keys, entry.Key)
		}
	}
	return strings.Join(keys, " ")
}

func TestDebugLog_WhenTheUserTypesInAnyTextInput_ShouldHoldOnlyTheShortcuts(t *testing.T) {
	fixtures := filepath.Join("..", "..", "tests", "fixtures")
	const typed = "9x9"
	for _, tc := range []struct {
		name string
		open []string // the shortcuts that open the input
		want string
	}{
		{"console", []string{"~"}, "~"},
		{"plan filter", []string{"p", "/"}, "p /"},
		{"state filter", []string{"s", "/"}, "s /"},
		{"output filter", []string{"o", "/"}, "o /"},
		{"init form", []string{"i", "down", "down", "down", "down", "down", "space"}, "i down down down down down  "},
		{"move prompt", []string{"s", "m"}, "s m"},
		{"command line", []string{":"}, ":"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			logging.Init(true, "test", "", "", dir)
			t.Cleanup(func() { logging.Init(false, "", "", "", "") })
			session := &Session{
				cfg:     config.Config{Dir: t.TempDir(), PreloadedData: true},
				sources: PreseedSources{Plan: filepath.Join(fixtures, "plan.json"), State: filepath.Join(fixtures, "state.json")},
				macro:   MacroSpec{TapeURI: "unused"},
			}
			svc, _, err := session.buildService()
			if err != nil {
				t.Fatal(err)
			}
			driver := macro.NewDriver(ui.NewApp(session.cfg, svc, mustBuildRegistry(t, svc, session.cfg, nil), nil), 80, 24)
			driver.Init()
			for _, key := range tc.open {
				driver.SendKey(key)
			}

			for _, key := range typed {
				driver.SendKey(string(key))
			}

			if err := driver.WaitUntil(context.Background(), func(view string) bool {
				return strings.Contains(view, typed)
			}, time.Second); err != nil {
				t.Fatalf("the input does not show %q:\n%s", typed, driver.View())
			}
			log, err := os.ReadFile(filepath.Join(dir, "session.log"))
			if err != nil {
				t.Fatal(err)
			}
			if got := pressedKeys(t, string(log)); got != tc.want {
				t.Errorf("logged keys = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDebugLog_WhenTheUserSubmitsText_ShouldNeverHoldIt(t *testing.T) {
	fixtures := filepath.Join("..", "..", "tests", "fixtures")
	const typed = "m4rk3r"
	initField := func(downs int) []string {
		return append(append([]string{"i"}, slices.Repeat([]string{"down"}, downs)...), "space")
	}
	for _, input := range []struct {
		name     string
		open     []string // the keys up to the input
		submit   []string // the keys after the text
		noAction bool     // terraform does not get the text
	}{
		{name: "console", open: []string{"~"}, submit: []string{"enter"}},
		{name: "new workspace", open: []string{"w", "n"}, submit: []string{"enter"}},
		{name: "import address", open: []string{"s", "n"}, submit: []string{"enter", "x", "enter", "y"}},
		{name: "import ID", open: []string{"s", "n", "enter"}, submit: []string{"enter", "y"}},
		{name: "lock ID", open: append(strings.Split(":forceunlock", ""), "enter", "y"), submit: []string{"enter", "y"}},
		{name: "init from-module", open: initField(5), submit: []string{"enter", "enter"}},
		{name: "init plugin-dir", open: initField(6), submit: []string{"enter", "enter"}},
		{name: "init backend-config", open: initField(7), submit: []string{"enter", "enter"}},
		{name: "move destination", open: []string{"s", "m"}, submit: []string{"enter", "y"}},
		{name: "plan filter", open: []string{"p", "/"}, submit: []string{"enter"}, noAction: true},
		{name: "state filter", open: []string{"s", "/"}, submit: []string{"enter"}, noAction: true},
		{name: "output filter", open: []string{"o", "/"}, submit: []string{"enter"}, noAction: true},
		{name: "command line", open: []string{":"}, submit: []string{"enter"}, noAction: true},
	} {
		for _, backend := range []struct {
			name   string
			dryRun bool
			script string
		}{
			{"recording", true, ""},
			{"terraform succeeds", false, `echo "$text"`},
			{"terraform fails", false, `echo "Error: cannot use $text" >&2; exit 1`},
		} {
			t.Run(input.name+", "+backend.name, func(t *testing.T) {
				dir, logDir := t.TempDir(), t.TempDir()
				received := filepath.Join(dir, "received")
				binary := filepath.Join(dir, "terraform")
				script := `#!/bin/sh
case "$*" in
version*) echo '{"terraform_version":"1.14.0"}'; exit 0;;
"workspace show"*) echo default; exit 0;;
"workspace list"*) echo '* default'; exit 0;;
output*) echo '{"a":{"sensitive":false,"type":"string","value":"b"}}'; exit 0;;
esac
text="$* $(cat)"
echo "$text" >> '` + received + `'
` + backend.script + "\n"
				if err := os.WriteFile(binary, []byte(script), 0o755); err != nil {
					t.Fatal(err)
				}
				logging.Init(true, "test", "", "", logDir)
				t.Cleanup(func() { logging.Init(false, "", "", "", "") })
				session := &Session{
					cfg: config.Config{
						Dir: dir, PreloadedData: true, Terraform: config.TerraformConfig{Bin: binary},
					},
					sources: PreseedSources{Plan: filepath.Join(fixtures, "plan.json"), State: filepath.Join(fixtures, "state.json")},
					dryRun:  backend.dryRun,
				}
				svc, recorder, err := session.buildService()
				if err != nil {
					t.Fatal(err)
				}
				driver := macro.NewDriver(ui.NewApp(session.cfg, svc, mustBuildRegistry(t, svc, session.cfg, nil), nil), 80, 24)
				driver.Init()

				for _, key := range slices.Concat(input.open, strings.Split(typed, "")) {
					driver.SendKey(key)
				}
				if !driver.ViewContains(typed) {
					t.Fatalf("setup: the input does not show %q:\n%s", typed, driver.View())
				}
				for _, key := range input.submit {
					driver.SendKey(key)
				}

				if !input.noAction {
					requireSubmitted(t, typed, received, recorder)
				}
				log, err := os.ReadFile(filepath.Join(logDir, "session.log"))
				if err != nil {
					t.Fatal(err)
				}
				for _, line := range strings.Split(string(log), "\n") {
					if strings.Contains(line, typed) {
						t.Errorf("the log holds what the user typed: %s", line)
					}
				}
			})
		}
	}
}

// requireSubmitted checks that the text got as far as terraform, or as its recorded
// command. A recorded console command leaves the expression out.
func requireSubmitted(t *testing.T, typed, received string, recorder *terraform.MacroService) {
	t.Helper()
	if recorder == nil {
		got, err := os.ReadFile(received)
		if err != nil || !strings.Contains(string(got), typed) {
			t.Fatalf("setup: terraform received %q (%v), want %q", got, err, typed)
		}
		return
	}
	for _, command := range recorder.Commands() {
		if command.Verb == "console" || strings.Contains(fmt.Sprintf("%+v", command), typed) {
			return
		}
	}
	t.Fatalf("setup: recorded %+v, want a command with %q", recorder.Commands(), typed)
}

// The Plan plugin logs the error of a failed plan too, and terraform's output follows
// its first line.
func TestDebugLog_WhenPlanFails_ShouldNeverHoldWhatTerraformPrints(t *testing.T) {
	const value = "s3cr3t"
	dir, logDir := t.TempDir(), t.TempDir()
	binary := filepath.Join(dir, "terraform")
	for path, body := range map[string]string{
		filepath.Join(dir, "main.tf"):  `variable "password" {}`,
		filepath.Join(dir, "tfui.hcl"): `var "password" { value = "` + value + `" }`,
		binary: `#!/bin/sh
case "$1" in
  version) echo '{"terraform_version":"1.14.0"}' ;;
  workspace) echo default ;;
  *) printf 'Error: cannot plan\n\n%s\n' "$*" >&2; exit 1 ;;
esac
`,
	} {
		if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { logging.Init(false, "", "", "", "") })
	root, session, _ := buildRoot()
	addCommands(root, session)
	var stdout, stderr bytes.Buffer
	session.effects = Effects{Stdout: &stdout, Stderr: &stderr}
	root.SetArgs([]string{"plan", "--ci", "--project", dir, "--terraform-bin", binary, "--record", logDir})

	code, _ := exitStatus(root.Execute())

	if code != 1 || !strings.Contains(stderr.String(), value) {
		t.Fatalf("exit %d stderr %q, want exit 1 and terraform's error for the user", code, stderr.String())
	}
	log, err := os.ReadFile(filepath.Join(logDir, "session.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), `"msg":"plan.error"`) {
		t.Errorf("log misses the plugin's failure: %s", log)
	}
	if strings.Contains(string(log), value) {
		t.Errorf("the log holds what terraform printed: %s", log)
	}
}

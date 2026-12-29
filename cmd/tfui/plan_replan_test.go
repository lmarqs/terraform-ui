package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/spf13/cobra"
)

var (
	recordedPrefix   = regexp.MustCompile(`^\S+ -chdir=\S+ `)
	recordedPlanFile = regexp.MustCompile(`[^\s=]+\.tfplan`)
)

// recordedRun runs a verb on the fixtures with its command-line flags and a tape, in a
// project whose tfui.hcl has other lock settings. It returns every terraform call it
// recorded, without the binary, -chdir and the plan file's name.
func recordedRun(t *testing.T, build func(*Session) *cobra.Command, tape string) []string {
	t.Helper()
	dir := t.TempDir()
	settings := "defaults {\n  parallelism = 3\n  lock = true\n  lock_timeout = \"1s\"\n}\n"
	if err := os.WriteFile(filepath.Join(dir, config.HCLConfigFileName), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout := &bytes.Buffer{}
	session := &Session{
		cfg:     config.Config{Dir: dir},
		sources: PreseedSources{Plan: "../../tests/fixtures/plan.json", State: "../../tests/fixtures/state.json"},
		macro:   MacroSpec{TapeURI: writeTempTape(t, tape)},
		effects: Effects{Stdout: stdout, Stderr: io.Discard},
		// Headless: go test has no terminal for the TUI.
		silentStderr: true,
	}
	c := build(session)
	c.SetArgs([]string{"--target", "aws_instance.web", "--lock=false", "--lock-timeout=9s"})
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	if err := c.Execute(); err != nil {
		t.Fatalf("run: %v", err)
	}
	var calls []string
	for _, line := range strings.Split(strings.TrimSpace(stdout.String()), "\n") {
		line = recordedPrefix.ReplaceAllString(line, "")
		calls = append(calls, recordedPlanFile.ReplaceAllString(line, "X.tfplan"))
	}
	return calls
}

func TestSessionReplan_GivenCommandLineFlags_ShouldRunEveryTerraformCallWithThem(t *testing.T) {
	const (
		plan  = "plan -parallelism=3 -lock=true -lock-timeout=1s -out=X.tfplan -target=aws_instance.web -lock=false -lock-timeout=9s"
		apply = "apply -parallelism=3 -lock=true -lock-timeout=1s -lock=false -lock-timeout=9s X.tfplan"
		// The tree starts on the module rows, so the first resource is three down.
		onResource = "wait view aws_instance.web\nkey down\nkey down\nkey down\n"
		replanned  = "wait ready\nkey esc\nwait ready\nsleep 200ms\n"
		applied    = "key a\nwait view sure\nkey y\nwait view Apply complete\n"
		declined   = "key a\nwait view sure\nkey n\nsleep 100ms\n"
	)
	untaint := "key T\nwait view Untaint\nkey y\n" + replanned
	taint := onResource + "key t\nwait view Taint\nkey y\n" + replanned
	const address = "aws_s3_bucket.data" // the resource three rows down

	tests := []struct {
		name  string
		build func(*Session) *cobra.Command
		tape  string
		want  []string
	}{
		{"plan, taint", buildPlanCommand, taint, []string{plan, "taint -lock=true -lock-timeout=1s -lock=false -lock-timeout=9s " + address, plan}},
		{"plan, untaint", buildPlanCommand,
			onResource + untaint,
			[]string{plan, "untaint -lock=true -lock-timeout=1s -lock=false -lock-timeout=9s " + address, plan}},
		// The replan puts the cursor on the first resource.
		{"plan, taint, untaint", buildPlanCommand, taint + untaint,
			[]string{plan, "taint -lock=true -lock-timeout=1s -lock=false -lock-timeout=9s " + address, plan, "untaint -lock=true -lock-timeout=1s -lock=false -lock-timeout=9s aws_instance.web", plan}},
		{"plan, taint declined then refresh", buildPlanCommand,
			onResource + "key t\nwait view Taint\nkey n\nsleep 100ms\nkey esc\nsleep 100ms\nkey ctrl+r\nwait ready\nsleep 100ms\n",
			[]string{plan, plan}},
		{"plan, apply declined then accepted", buildPlanCommand,
			"wait view aws_instance.web\n" + declined + applied,
			[]string{plan, apply}},
		{"plan, apply then back", buildPlanCommand,
			"wait view aws_instance.web\n" + applied + "key esc\nwait ready\nsleep 200ms\n",
			[]string{plan, apply, plan}},
		{"apply, taint then apply", buildApplyCommand,
			taint + applied,
			[]string{plan, "taint -lock=true -lock-timeout=1s -lock=false -lock-timeout=9s " + address, plan, apply}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := recordedRun(t, tt.build, tt.tape); !slices.Equal(got, tt.want) {
				t.Errorf("terraform calls =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

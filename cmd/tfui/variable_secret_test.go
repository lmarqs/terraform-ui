//go:build linux

package main

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/logging"
	"github.com/spf13/cobra"
)

// A macro prints the value in its commands on stdout, for a shell to run. Nothing else
// that tfui itself writes in these headless runs may hold it. The frames of a live session
// can: they show terraform's plan, which has the value unless the variable is sensitive.
func TestVarFlag_ShouldKeepItsValueOutOfErrorsHeadlessFramesAndTheSessionLog(t *testing.T) {
	const (
		canary  = "hunter2-canary"
		failing = "#!/bin/sh\necho \"$*\" >> \"$0.calls\"\ncase $1 in plan|apply) echo 'Error: no credentials' >&2; exit 1;; workspace) echo default;; version) echo '{\"terraform_version\":\"1.14.0\",\"platform\":\"linux_amd64\",\"provider_selections\":{}}';; esac\n"
	)
	for _, tc := range []struct {
		name  string
		build func(*Session) *cobra.Command
		args  []string
		tape  string // empty for a live run
		bin   string
	}{
		{"plan, recorded", buildPlanCommand, nil, "wait ready\nkey ctrl+r\nwait ready\nkey A\nwait ready\n", ""},
		{"apply, recorded", buildApplyCommand, []string{"--auto-approve"}, "wait ready\n", ""},
		{"plan, terraform fails", buildPlanCommand, nil, "", failing},
		{"apply, terraform fails", buildApplyCommand, []string{"--auto-approve"}, "", failing},
		{"plan, terraform cannot start", buildPlanCommand, nil, "", "not a program"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, records := t.TempDir(), t.TempDir()
			bin, tape := filepath.Join(dir, "terraform"), ""
			if err := os.WriteFile(bin, []byte(tc.bin), 0o755); err != nil {
				t.Fatal(err)
			}
			if tc.tape != "" {
				tape = filepath.Join(dir, "keys.tape")
				if err := os.WriteFile(tape, []byte(tc.tape), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			logging.Init(true, "test", "", "", records)
			t.Cleanup(func() { logging.Init(false, "", "", "", "") })
			var stdout, stderr bytes.Buffer
			session := &Session{
				cfg:          config.Config{Dir: dir, Terraform: config.TerraformConfig{Bin: bin}},
				macro:        MacroSpec{TapeURI: tape, RecordDir: records},
				effects:      Effects{Stdout: &stdout, Stderr: &stderr},
				silentStderr: true,
			}
			c := tc.build(session)
			c.SetArgs(append([]string{"--var", "token=" + canary}, tc.args...))
			c.SetOut(io.Discard)
			c.SetErr(io.Discard)

			err := c.Execute()

			written := map[string]string{"stderr": stderr.String()}
			if err != nil {
				written["error"] = err.Error()
			}
			if tape != "" {
				if err != nil || !strings.Contains(stdout.String(), canary) {
					t.Fatalf("setup: error %v, commands without the variable:\n%s", err, stdout.String())
				}
			} else {
				if err == nil {
					t.Fatal("setup: the run did not fail")
				}
				if calls, _ := os.ReadFile(bin + ".calls"); tc.bin == failing && !strings.Contains(string(calls), canary) {
					t.Fatalf("setup: terraform did not get the variable:\n%s", calls)
				}
				written["stdout"] = stdout.String()
			}
			if walkErr := filepath.WalkDir(records, func(path string, entry fs.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return err
				}
				data, err := os.ReadFile(path)
				written[entry.Name()] = string(data)
				return err
			}); walkErr != nil {
				t.Fatal(walkErr)
			}
			if written["session.log"] == "" || tape != "" && len(written) < 4 {
				t.Fatalf("setup: no log or frames among %d files", len(written))
			}
			for name, text := range written {
				if strings.Contains(text, canary) {
					t.Errorf("%s holds the value:\n%s", name, text)
				}
			}
		})
	}
}

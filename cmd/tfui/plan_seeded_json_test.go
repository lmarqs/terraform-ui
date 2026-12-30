//go:build linux

package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/config"
)

func TestPlanCommand_GivenJSONAndSeededPlan_ShouldPrintTheGivenBytesAndRunNoTerraform(t *testing.T) {
	for _, tc := range []struct {
		name  string
		plan  string
		stdin bool
		code  int
	}{
		{name: "file with changes", plan: " \n" + sessionPlanJSON + "\t\n", code: 2},
		{name: "file without changes", plan: `{"format_version":"1.2","resource_changes":[]}`},
		{name: "stdin with changes", plan: " \n" + sessionPlanJSON + "\t\n", stdin: true, code: 2},
		{name: "stdin without changes", plan: `{"format_version":"1.2","resource_changes":[]}`, stdin: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSeededApply(t, tc.plan)
			source := s.plan
			if tc.stdin {
				source = "-"
				stdin, err := os.Open(s.plan)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = stdin.Close() })
				replaceStdin(t, stdin)
			}
			var stdout, stderr bytes.Buffer
			session := &Session{
				cfg:          config.Config{Dir: s.dir, PreloadedData: true, Terraform: config.TerraformConfig{Bin: s.bin}},
				sources:      PreseedSources{Plan: source},
				effects:      Effects{Stdout: &stdout, Stderr: &stderr},
				jsonStdout:   true,
				silentStderr: true,
			}
			c := buildPlanCommand(session)
			c.SetArgs([]string{})

			code, message := exitStatus(c.Execute())

			if code != tc.code || message != "" {
				t.Errorf("exit %d message %q stderr %q, want exit %d", code, message, stderr.String(), tc.code)
			}
			if stdout.String() != tc.plan {
				t.Errorf("stdout = %q, want the given bytes %q", stdout.String(), tc.plan)
			}
			for _, call := range strings.Split(s.calls(t), "\n") {
				verb, _, _ := strings.Cut(call, " ")
				if verb == "init" || verb == "plan" || verb == "show" {
					t.Errorf("terraform ran: %q", call)
				}
			}
		})
	}
}

func TestPlanCommand_GivenASeededPlanThatFailed_ShouldExitOneAndSaySoOnStderr(t *testing.T) {
	const plan = `{"format_version":"1.2","errored":true,"complete":false,"applyable":false,"resource_changes":[{"address":"terraform_data.first","mode":"managed","type":"terraform_data","name":"first","provider_name":"terraform.io/builtin/terraform","change":{"actions":["create"],"before":null,"after":{"input":"a"},"after_unknown":{}}}]}` + "\n"
	for _, tc := range []struct {
		name   string
		json   bool
		stdout string
	}{
		{name: "tree", stdout: "+ terraform_data.first\n\nPlan: 1 to add, 0 to change, 0 to destroy.\nRisk: low\n"},
		{name: "-json", json: true, stdout: plan},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSeededApply(t, plan)
			var stdout, stderr bytes.Buffer
			session := &Session{
				cfg:          config.Config{Dir: s.dir, PreloadedData: true, Terraform: config.TerraformConfig{Bin: s.bin}},
				sources:      PreseedSources{Plan: s.plan},
				effects:      Effects{Stdout: &stdout, Stderr: &stderr},
				jsonStdout:   tc.json,
				silentStderr: true,
			}
			c := buildPlanCommand(session)
			c.SetArgs([]string{})

			code, _ := exitStatus(c.Execute())

			if code != 1 {
				t.Errorf("exit %d, want 1", code)
			}
			if want := "Plan failed: terraform hit an error, so changes may be missing.\n"; !strings.HasPrefix(stderr.String(), want) {
				t.Errorf("stderr = %q, want it to start with %q", stderr.String(), want)
			}
			if stdout.String() != tc.stdout {
				t.Errorf("stdout = %q, want %q", stdout.String(), tc.stdout)
			}
		})
	}
}

package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/config"
)

const secretPlan = `{"format_version":"1.2","terraform_version":"1.14.0","resource_changes":[{
	"address":"terraform_data.a","mode":"managed","type":"terraform_data","name":"a","provider_name":"terraform.io/builtin/terraform",
	"change":{"actions":["update"],"before":{"input":"hunter2","":"hunter4"},"after":{"input":"hunter3","":"hunter5"},"after_unknown":{},
		"before_sensitive":{"input":true,"":true},"after_sensitive":{"input":true,"":true}}}]}`

const secretState = `{"format_version":"1.0","terraform_version":"1.14.0","values":{"root_module":{"resources":[{
	"address":"terraform_data.a","mode":"managed","type":"terraform_data","name":"a","provider_name":"terraform.io/builtin/terraform",
	"values":{"input":"hunter2","":"hunter4"},"sensitive_values":{"input":true,"":true}}]}}}`

func TestRecording_ShouldHoldASensitiveValueOnlyAfterX(t *testing.T) {
	const open = "wait view terraform_data.a\nkey enter\n"
	const planHidden = open + "wait view input: (sensitive)\n"
	const stateHidden = open + "wait view \"input\": \"(sensitive)\"\n"
	const reveal = "key x\nwait view hunter2\n"
	runVerb := func(s *Session) error {
		c := buildPlanCommand(s)
		c.SetArgs(nil)
		c.SetOut(io.Discard)
		c.SetErr(io.Discard)
		return c.Execute()
	}
	for name, tc := range map[string]struct {
		tape  string
		run   func(s *Session) error
		shown bool
	}{
		"plan":         {"key p\n" + planHidden, (*Session).runApp, false},
		"plan, x":      {"key p\n" + planHidden + reveal, (*Session).runApp, true},
		"risk":         {"key R\n" + planHidden, (*Session).runApp, false},
		"state":        {"key s\n" + stateHidden, (*Session).runApp, false},
		"state, x":     {"key s\n" + stateHidden + reveal, (*Session).runApp, true},
		"plan verb":    {planHidden, runVerb, false},
		"plan verb, x": {planHidden + reveal, runVerb, true},
	} {
		t.Run(name, func(t *testing.T) {
			dir, frames := t.TempDir(), t.TempDir()
			plan, state := filepath.Join(dir, "plan.json"), filepath.Join(dir, "state.json")
			for path, document := range map[string]string{plan: secretPlan, state: secretState} {
				if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			session := &Session{
				cfg:          config.Config{Dir: dir, PreloadedData: true},
				sources:      PreseedSources{Plan: plan, State: state},
				macro:        MacroSpec{TapeURI: writeTempTape(t, tc.tape), RecordDir: frames},
				effects:      Effects{Stdout: io.Discard, Stderr: io.Discard},
				silentStderr: true,
			}

			if err := tc.run(session); err != nil && !isPlanWithChanges(err) {
				t.Fatalf("run: %v", err)
			}

			files, err := filepath.Glob(filepath.Join(frames, "frame_*.txt"))
			if err != nil || len(files) == 0 {
				t.Fatalf("frames = %v, error %v", files, err)
			}
			var recorded strings.Builder
			for _, file := range files {
				frame, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				recorded.Write(frame)
			}
			if got := strings.Contains(recorded.String(), "hunter"); got != tc.shown {
				t.Errorf("the frames hold the value = %t, want %t:\n%s", got, tc.shown, recorded.String())
			}
		})
	}
}

// isPlanWithChanges reports whether err is only Plan's exit code for a plan with changes.
func isPlanWithChanges(err error) bool {
	code, ok := err.(*exitError)
	return ok && code.code == 2
}

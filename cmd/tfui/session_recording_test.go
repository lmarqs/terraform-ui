package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/config"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
)

func TestBuildApp_GivenAMacroOrARecordDirectory_ShouldTellThePluginsThatTfuiRecords(t *testing.T) {
	for _, tt := range []struct {
		name    string
		session Session
		want    bool
	}{
		{name: "live run"},
		{name: "dry run", session: Session{dryRun: true}},
		{name: "macro", session: Session{macro: MacroSpec{TapeURI: "tape.txt"}}, want: true},
		{name: "record", session: Session{macro: MacroSpec{RecordDir: "frames"}}, want: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := tt.session
			s.cfg = config.Config{Dir: t.TempDir()}
			svc, _, err := s.buildService()
			if err != nil {
				t.Fatal(err)
			}
			registry := mustBuildRegistry(t, svc, s.cfg, nil)

			s.buildApp(svc, registry).Init()

			p, _ := registry.ByID("plan")
			if got := p.(*tfuiplan.Plugin).Recording; got != tt.want {
				t.Errorf("Recording = %t, want %t", got, tt.want)
			}
		})
	}
}

const secretPlan = `{"format_version":"1.2","terraform_version":"1.14.0","resource_changes":[{
	"address":"terraform_data.a","mode":"managed","type":"terraform_data","name":"a","provider_name":"terraform.io/builtin/terraform",
	"change":{"actions":["update"],"before":{"input":"hunter2","":"hunter4"},"after":{"input":"hunter3","":"hunter5"},"after_unknown":{},
		"before_sensitive":{"input":true,"":true},"after_sensitive":{"input":true,"":true}}}]}`

const secretState = `{"format_version":"1.0","terraform_version":"1.14.0","values":{"root_module":{"resources":[{
	"address":"terraform_data.a","mode":"managed","type":"terraform_data","name":"a","provider_name":"terraform.io/builtin/terraform",
	"values":{"input":"hunter2","":"hunter4"},"sensitive_values":{"input":true,"":true}}]}}}`

func TestRecording_GivenARevealInATape_ShouldWriteNoValueToTheFrames(t *testing.T) {
	const open = "wait view terraform_data.a\nkey enter\n"
	const refused = "key x\nwait view Values stay hidden while tfui records\n"
	for name, tc := range map[string]struct {
		tape string
		run  func(s *Session) error
	}{
		"plan":  {"key p\n" + open + "wait view input: (sensitive)\n" + refused, (*Session).runApp},
		"risk":  {"key R\n" + open + "wait view input: (sensitive)\n", (*Session).runApp},
		"state": {"key s\n" + open + "wait view \"input\": \"(sensitive)\"\n" + refused, (*Session).runApp},
		"verb": {open + "wait view input: (sensitive)\n" + refused, func(s *Session) error {
			c := buildPlanCommand(s)
			c.SetArgs(nil)
			c.SetOut(io.Discard)
			c.SetErr(io.Discard)
			return c.Execute()
		}},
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
			for _, file := range files {
				frame, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(string(frame), "hunter") {
					t.Errorf("%s holds the value:\n%s", filepath.Base(file), frame)
				}
			}
		})
	}
}

// isPlanWithChanges reports whether err is only Plan's exit code for a plan with changes.
func isPlanWithChanges(err error) bool {
	code, ok := err.(*exitError)
	return ok && code.code == 2
}

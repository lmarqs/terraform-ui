package ui

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/macro"
)

func TestRecord_GivenKeysThatTheAppDrops_ShouldReplayWhatHappened(t *testing.T) {
	early := []string{"p", "s", "enter"}
	for name, tc := range map[string]struct {
		run     memberRun
		waits   int // the workspace lookup during which the early keys come
		session []string
		tape    string
		plans   int
	}{
		"while startup reads the workspace": {
			run:   memberRun{cfg: config.Config{Chdir: "good"}, files: threeMembersGood, loads: true},
			waits: 1, session: []string{"s", "ctrl+c"}, tape: "resize 80 24\nkey s\nkey ctrl+c\n",
		},
		"while a pick reads the workspace": {
			run:   memberRun{files: threeMembersGood, loads: true},
			waits: 2, session: []string{"enter", "p", "ctrl+c"}, tape: "resize 80 24\nkey enter\nkey p\nkey ctrl+c\n", plans: 1,
		},
		"after the quit": {
			run:     memberRun{cfg: config.Config{Chdir: "good"}, files: threeMembersGood, loads: true},
			session: []string{"ctrl+c", "p"}, tape: "resize 80 24\nkey ctrl+c\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			live := newMemberApp(t, tc.run)
			recorder := macro.NewRecorder(live.app, dir, 80, 24)
			driver := macro.NewDriver(recorder, 80, 24)
			lookups := 0
			live.svc.WorkspaceFn = func(context.Context) (string, error) {
				if lookups++; lookups == tc.waits {
					for _, key := range early {
						driver.SendKey(key)
					}
				}
				return "staging", nil
			}
			driver.Init()
			for _, key := range tc.session {
				driver.SendKey(key)
			}
			if err := recorder.Finalize(); err != nil {
				t.Fatal(err)
			}

			tape, err := os.ReadFile(filepath.Join(dir, "recording.tape"))
			if err != nil {
				t.Fatal(err)
			}
			if string(tape) != tc.tape {
				t.Errorf("tape = %q, want %q", tape, tc.tape)
			}
			commands, err := macro.ParseTape(tape)
			if err != nil {
				t.Fatal(err)
			}
			replayed := newMemberApp(t, tc.run)
			if err := macro.NewRunner(macro.NewDriver(replayed.app, 80, 24)).Execute(t.Context(), commands); err != nil {
				t.Fatal(err)
			}
			if len(live.svc.PlanCalls) != tc.plans || len(replayed.svc.PlanCalls) != tc.plans {
				t.Errorf("%d plans live and %d in the replay, want %d", len(live.svc.PlanCalls), len(replayed.svc.PlanCalls), tc.plans)
			}
			if live.svc.StateListCalls != replayed.svc.StateListCalls {
				t.Errorf("%d state reads live, %d in the replay", live.svc.StateListCalls, replayed.svc.StateListCalls)
			}
		})
	}
}

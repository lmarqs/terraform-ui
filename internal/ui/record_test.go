package ui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/macro"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// finishTape ends the recording in dir and returns its tape.
func finishTape(t *testing.T, recorder *macro.Recorder, dir string) string {
	t.Helper()
	if err := recorder.Finalize(); err != nil {
		t.Fatal(err)
	}
	tape, err := os.ReadFile(filepath.Join(dir, "recording.tape"))
	if err != nil {
		t.Fatal(err)
	}
	return string(tape)
}

// replay runs tape on app and returns the App it ends with.
func replay(t *testing.T, app App, tape string) App {
	t.Helper()
	commands, err := macro.ParseTape([]byte(tape))
	if err != nil {
		t.Fatal(err)
	}
	model := macro.NewRecorder(app, t.TempDir(), 80, 24) // the driver does not give back its model
	if err := macro.NewRunner(macro.NewDriver(model, 80, 24)).Execute(t.Context(), commands); err != nil {
		t.Fatal(err)
	}
	return model.Inner().(App)
}

func TestRecord_GivenASession_ShouldHoldEveryKeyAndReplayToTheSameView(t *testing.T) {
	for name, tc := range map[string]struct {
		keys, view string
		applies    int
	}{
		"a filter":                   {keys: "s / w e b", view: "/ web█"},
		"a key that does nothing":    {keys: "z p z", view: "aws_instance.web"},
		"an apply that is confirmed": {keys: "p a y", view: "Apply complete", applies: 1},
		"an apply that is declined":  {keys: "p a n", view: "aws_instance.web"},
		"a command":                  {keys: ": s t a t e enter", view: "aws_instance.web"},
	} {
		t.Run(name, func(t *testing.T) {
			run := memberRun{cfg: config.Config{Chdir: "good"}, files: threeMembersGood, loads: true}
			live, dir := newMemberApp(t, run), t.TempDir()
			recorder := macro.NewRecorder(live.app, dir, 80, 24)
			driver := macro.NewDriver(recorder, 80, 24)
			driver.Init()
			for _, key := range strings.Fields(tc.keys) {
				driver.SendKey(key)
			}

			tape := finishTape(t, recorder, dir)
			if want := "resize 80 24\nkey " + strings.ReplaceAll(tc.keys, " ", "\nkey ") + "\n"; tape != want {
				t.Errorf("tape = %q, want %q", tape, want)
			}
			replayed := newMemberApp(t, run)
			for session, view := range map[string]string{"live": recorder.View(), "replayed": replay(t, replayed.app, tape).View()} {
				if !strings.Contains(view, tc.view) {
					t.Errorf("%s: view = %s\nwant %q", session, view, tc.view)
				}
			}
			if len(live.svc.ApplyCalls) != tc.applies || len(replayed.svc.ApplyCalls) != tc.applies {
				t.Errorf("%d applies live and %d in the replay, want %d", len(live.svc.ApplyCalls), len(replayed.svc.ApplyCalls), tc.applies)
			}
		})
	}
}

func TestRecord_GivenKeysWhileTerraformRuns_ShouldHoldThemAll(t *testing.T) {
	live, dir := newMemberApp(t, memberRun{cfg: config.Config{Chdir: "good"}, files: threeMembersGood, loads: true}), t.TempDir()
	recorder := macro.NewRecorder(live.app, dir, 80, 24)
	driver := macro.NewDriver(recorder, 80, 24)
	plan := live.svc.PlanFn
	live.svc.PlanFn = func(ctx context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
		for _, key := range strings.Fields("up q l q : q enter") {
			recorder.Update(keyPress(key)) // the clock that a key starts would hold the driver
		}
		return plan(ctx, opts)
	}
	driver.Init()
	driver.SendKey("p")

	want := "resize 80 24\nkey p\nkey up\nkey q\nkey l\nkey q\nkey :\nkey q\nkey enter\n"
	if tape := finishTape(t, recorder, dir); tape != want {
		t.Errorf("tape = %q, want %q", tape, want)
	}
}

func TestRecord_GivenAPaste_ShouldReplayTheTextThatWasTaken(t *testing.T) {
	for name, tc := range map[string]struct {
		before, paste, after string
		tape                 string
		created              []string
		view                 string
	}{
		"a workspace named like a key": {
			before: "w n", paste: "esc", after: "enter",
			tape: "w n e s c enter", created: []string{"esc"},
		},
		"a workspace name with spaces": {
			before: "w n", paste: "my\u00a0new ws\r\n", after: "enter",
			tape: "w n m y \u00a0 n e w space w s enter", created: []string{"my\u00a0new ws"},
		},
		"a filter, where a typed space pins":    {before: "s /", paste: "w [b\n", tape: "s / w b", view: "/ wb█"},
		"Home, where each letter would act":     {paste: "pay", after: "s", tape: "s", view: "aws_instance.web"},
		"a question, where a typed y says yes":  {before: "p a", paste: "y", tape: "p a", view: "Are you sure"},
		"a prompt for yes or no":                {before: "s d", paste: "y", tape: "s d", view: "(y/n)"},
		"the command line, which takes no text": {before: ":", paste: "q!", tape: ":"},
	} {
		t.Run(name, func(t *testing.T) {
			run := memberRun{cfg: config.Config{Chdir: "good"}, files: threeMembersGood, loads: true}
			live, dir := newMemberApp(t, run), t.TempDir()
			recorder := macro.NewRecorder(live.app, dir, 80, 24)
			driver := macro.NewDriver(recorder, 80, 24)
			driver.Init()
			for _, key := range strings.Fields(tc.before) {
				driver.SendKey(key)
			}
			driver.SendMsg(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(tc.paste), Paste: true})
			for _, key := range strings.Fields(tc.after) {
				driver.SendKey(key)
			}

			tape := finishTape(t, recorder, dir)
			if want := "resize 80 24\nkey " + strings.ReplaceAll(tc.tape, " ", "\nkey ") + "\n"; tape != want {
				t.Errorf("tape = %q, want %q", tape, want)
			}
			replayed := newMemberApp(t, run)
			for session, view := range map[string]string{"live": recorder.View(), "replayed": replay(t, replayed.app, tape).View()} {
				if !strings.Contains(view, tc.view) {
					t.Errorf("%s: view = %s\nwant %q", session, view, tc.view)
				}
			}
			if live, replayed := live.svc.WorkspaceNewCalls, replayed.svc.WorkspaceNewCalls; !slices.Equal(live, tc.created) || !slices.Equal(replayed, live) {
				t.Errorf("created %q live and %q in the replay, want %q", live, replayed, tc.created)
			}
			if len(live.svc.ApplyCalls)+len(replayed.svc.ApplyCalls)+len(live.svc.StateRmCalls)+len(replayed.svc.StateRmCalls) != 0 {
				t.Error("the paste answered a question")
			}
		})
	}
}

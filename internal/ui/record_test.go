package ui

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/macro"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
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
			tape := finishTape(t, recorder, dir)
			if tape != tc.tape {
				t.Errorf("tape = %q, want %q", tape, tc.tape)
			}
			replayed := newMemberApp(t, tc.run)
			replay(t, replayed.app, tape)
			if len(live.svc.PlanCalls) != tc.plans || len(replayed.svc.PlanCalls) != tc.plans {
				t.Errorf("%d plans live and %d in the replay, want %d", len(live.svc.PlanCalls), len(replayed.svc.PlanCalls), tc.plans)
			}
			if live.svc.StateListCalls != replayed.svc.StateListCalls {
				t.Errorf("%d state reads live, %d in the replay", live.svc.StateListCalls, replayed.svc.StateListCalls)
			}
		})
	}
}

func TestRecord_GivenKeysWhileTerraformRuns_ShouldReplayToTheSameView(t *testing.T) {
	for name, tc := range map[string]struct {
		start  string // its last key runs terraform
		during string
		after  string
		tape   string
		view   string
		quits  bool
	}{
		"a view key refused on Home":      {start: "p", during: "q q s", after: "s", tape: "p q s", view: "state"},
		"a view key refused in the log":   {start: "p", during: "C", tape: "p", view: "plan"},
		"a view key refused in the view":  {start: "p", during: "q C", tape: "p", view: "plan"},
		"the menu's enter refused":        {start: "p", during: "q q enter", tape: "p q"},
		"a command refused":               {start: "p", during: "q q : s t a t e enter", tape: "p q : s t a t e esc"},
		"a command refused, then a key":   {start: "p", during: "q q : s t a t e enter", after: "s", tape: "p q : s t a t e esc s", view: "state"},
		"a command refused over the log":  {start: "p", during: ": s t a t e enter", tape: "p : s t a t e esc", view: "plan"},
		"a command left over the log":     {start: "p", during: ": s esc", tape: "p : s esc", view: "plan"},
		"a quit refused":                  {start: "p", during: "q q q", tape: "p q"},
		"a quit command refused":          {start: "p", during: "q q : q enter", tape: "p q : q esc"},
		"a forced quit":                   {start: "p", during: "q q : q ! enter", tape: "p q : q ! enter", quits: true},
		"scrolls and one Ctrl+C":          {start: "p", during: "up k j ctrl+c", tape: "p", view: "plan"},
		"Ctrl+C until tfui quits":         {start: "p", during: "ctrl+c ctrl+c ctrl+c", tape: "p ctrl+c", view: "plan", quits: true},
		"the log closed and put back":     {start: "p", during: "q l q q", tape: "p q"},
		"the view opened again":           {start: "p", during: "q q p", tape: "p", view: "plan"},
		"the view opened again, then q q": {start: "p", during: "q q p q q", tape: "p q"},
		"the view asked for over the log": {start: "p", during: ": p l a n enter", tape: "p : p l a n esc", view: "plan"},
		"a log that q leaves for Home":    {start: "p a y", during: "q", tape: "p a y q"},
	} {
		t.Run(name, func(t *testing.T) {
			run := memberRun{cfg: config.Config{Chdir: "good"}, files: threeMembersGood, loads: true}
			live, dir := newMemberApp(t, run), t.TempDir()
			recorder := macro.NewRecorder(live.app, dir, 80, 24)
			driver := macro.NewDriver(recorder, 80, 24)
			press := func() {
				for _, key := range strings.Fields(tc.during) {
					recorder.Update(keyPress(key)) // the clock that a key starts would hold the driver
				}
			}
			plan := live.svc.PlanFn
			if tc.start == "p" {
				live.svc.PlanFn = func(ctx context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
					press()
					return plan(ctx, opts)
				}
			} else {
				live.svc.ApplyFn = func(context.Context, sdk.ApplyOptions) error { press(); return nil }
			}
			driver.Init()
			for _, key := range strings.Fields(tc.start + " " + tc.after) {
				driver.SendKey(key)
			}

			tape := finishTape(t, recorder, dir)
			want := "resize 80 24\nkey " + strings.ReplaceAll(tc.tape, " ", "\nkey ") + "\n"
			if tape != want {
				t.Errorf("tape = %q, want %q", tape, want)
			}
			replayed := newMemberApp(t, run)
			for session, app := range map[string]App{"live": recorder.Inner().(App), "replayed": replay(t, replayed.app, tape)} {
				(&appDriver{app}).expect(t, tc.view)
				if app.quitting != tc.quits || app.commandMode {
					t.Errorf("%s: quitting = %t, want %t; command line open = %t", session, app.quitting, tc.quits, app.commandMode)
				}
			}
			if len(live.svc.PlanCalls) != 1 || len(replayed.svc.PlanCalls) != 1 {
				t.Errorf("%d plans live and %d in the replay, want 1", len(live.svc.PlanCalls), len(replayed.svc.PlanCalls))
			}
		})
	}
}

// ownText is what differs between two Apps in the same state: durations and directories.
var ownText = regexp.MustCompile(`\d+(\.\d+)?(µs|ms|s)|Project: \d+`)

// runs counts the terraform commands that change something or make a plan.
func runs(svc *sdktest.MockService) map[string]int {
	return map[string]int{
		"plan": len(svc.PlanCalls), "init": len(svc.InitCalls), "apply": len(svc.ApplyCalls),
		"state rm": len(svc.StateRmCalls), "workspace new": len(svc.WorkspaceNewCalls),
		"taint": len(svc.TaintCalls), "untaint": len(svc.UntaintCalls),
		"import": len(svc.ImportCalls), "force-unlock": len(svc.ForceUnlockCalls),
	}
}

func TestRecord_GivenARunningViewOpenedAgain_ShouldReplayTheSameScreenAndRuns(t *testing.T) {
	for name, tc := range map[string]struct {
		start  string // its last key runs terraform
		during string
		after  string
		tape   string
		locked bool
	}{
		"init":                                             {start: "i enter", during: "q q i", tape: "i enter"},
		"init, then enter on its result":                   {start: "i enter", during: "q q i", after: "enter", tape: "i enter enter"},
		"init, then left":                                  {start: "i enter", during: "q q i q q", tape: "i enter q"},
		"init, twice":                                      {start: "i enter", during: "q q i q q i", after: "enter", tape: "i enter enter"},
		"init, with refused keys":                          {start: "i enter", during: "q q s p i", after: "enter", tape: "i enter enter"},
		"init, by command":                                 {start: "i enter", during: "q q : i n i t enter", after: "enter", tape: "i enter enter"},
		"init, by command over its log":                    {start: "i enter", during: ": i n i t enter", after: "enter", tape: "i enter : i n i t esc enter"},
		"init, by command over its form":                   {start: "i enter", during: "q : i n i t enter", after: "enter", tape: "i enter : i n i t esc enter"},
		"init, a resize while on Home":                     {start: "i enter", during: "q q resize i", tape: "i enter resize"},
		"init, by the menu, then Home":                     {start: "i enter", during: "q q j j j j j j enter q q", after: "k", tape: "i enter q down down down down down down k"},
		"init, the menu moved, then a view":                {start: "i enter", during: "q q j k j i", after: "q j enter", tape: "i enter q down j enter"},
		"init, the menu moved up":                          {start: "j i enter", during: "q q k i", after: "q s", tape: "j i enter q up s"},
		"init, the menu moved, then a key refused on Home": {start: "i enter", during: "q q j i q q s", after: "s", tape: "i enter q down s"},
		"plan":            {start: "p", during: "q q p", tape: "p"},
		"plan, then left": {start: "p", during: "q q p", after: "q", tape: "p q"},
		"apply":           {start: "p a y", during: "q a", after: "enter", tape: "p a y enter"},
		"removal":         {start: "s d y", during: "q s", tape: "s d y"},
		"new workspace":   {start: "w n f enter", during: "q w", tape: "w n f enter"},
		"taint":           {start: "s t y", during: "q : t a i n t enter", tape: "s t y"},
		"untaint":         {start: "s T y", during: "q : u n t a i n t enter", tape: "s T y"},
		"import":          {start: "s n enter x enter y", during: "q : i m p o r t enter", tape: "s n enter x enter y"},
		"force-unlock":    {start: "s : f o r c e u n l o c k enter y", during: "q : f o r c e u n l o c k enter", tape: "s : f o r c e u n l o c k enter y", locked: true},
		"risk":            {start: "R", during: "q R", tape: "R"},
		"phantom":         {start: "P", during: "q P", tape: "P"},
		"blast radius":    {start: "B", during: "q B", tape: "B"},
	} {
		t.Run(name, func(t *testing.T) {
			start := append([]string{"enter"}, strings.Fields(tc.start)...) // picks the member
			armed := false
			var press func()
			run := func() {
				if armed {
					armed = false
					press()
				}
			}
			newApp := func() (*appDriver, *sdktest.MockService) {
				svc := listService()
				svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
					run()
					return changes(web, "aws_s3_bucket.data"), nil
				}
				svc.InitFn = func(context.Context, sdk.InitOptions) error { run(); return nil }
				svc.ApplyFn = func(context.Context, sdk.ApplyOptions) error { run(); return nil }
				svc.StateRmFn = func(context.Context, string) error { run(); return nil }
				svc.WorkspaceNewFn = func(context.Context, string) error { run(); return nil }
				svc.TaintFn = func(context.Context, string) error { run(); return nil }
				svc.UntaintFn = func(context.Context, string) error { run(); return nil }
				svc.ImportFn = func(context.Context, string, string) error { run(); return nil }
				svc.ForceUnlockFn = func(context.Context, string) error { run(); return nil }
				if tc.locked {
					svc.StateListFn = func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
						return nil, errors.New("Error acquiring the state lock\n  ID: 1a2b")
					}
				}
				return newRoutedApp(t, svc, ""), svc
			}
			live, svc := newApp()
			dir := t.TempDir()
			recorder := macro.NewRecorder(live.app, dir, 80, 24)
			driver := macro.NewDriver(recorder, 80, 24)
			press = func() {
				for _, key := range strings.Fields(tc.during) {
					if key == "resize" {
						recorder.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
						continue
					}
					recorder.Update(keyPress(key)) // the clock that a key starts would hold the driver
				}
			}
			driver.Init()
			for i, key := range start {
				armed = i == len(start)-1
				driver.SendKey(key)
			}
			if armed {
				t.Fatalf("%q ran no terraform", tc.start)
			}
			for _, key := range strings.Fields(tc.after) {
				driver.SendKey(key)
			}

			tape := finishTape(t, recorder, dir)
			want := "resize 80 24\nkey enter\nkey " + strings.ReplaceAll(tc.tape, " ", "\nkey ") + "\n"
			want = strings.ReplaceAll(want, "key resize", "resize 100 30")
			if tape != want {
				t.Errorf("tape = %q, want %q", tape, want)
			}
			fresh, replaySvc := newApp()
			replayed := replay(t, fresh.app, tape)
			screen := func(app App) string { return ownText.ReplaceAllString((&appDriver{app}).screen(), "") }
			if got, want := screen(replayed), screen(recorder.Inner().(App)); got != want {
				t.Errorf("replayed screen =\n%s\nlive screen =\n%s", got, want)
			}
			if got, want := runs(replaySvc), runs(svc); !maps.Equal(got, want) {
				t.Errorf("replayed runs = %v, live runs = %v", got, want)
			}
		})
	}
}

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
	"github.com/lmarqs/terraform-ui/internal/plugin"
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
		"the view opened again":           {start: "p", during: "q q p", tape: "p q p", view: "plan"},
		"the view opened again, then q q": {start: "p", during: "q q p q q", tape: "p q p q"},
		"the view asked for over the log": {start: "p", during: ": p l a n enter", tape: "p : p l a n enter", view: "plan"},
		"Esc on the view that runs":       {start: "p", during: "q esc", tape: "p", view: "plan"},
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

// loggedPlugin keeps its log on screen. Esc asks to leave it once terraform has ended.
type loggedPlugin struct {
	mockPlugin
	stack              sdk.Stack
	busy, invalidating bool
}

func (p *loggedPlugin) Stack() *sdk.Stack  { return &p.stack }
func (p *loggedPlugin) Busy() bool         { return p.busy }
func (p *loggedPlugin) Invalidating() bool { return p.invalidating }

type loggedFrame struct{ plugin *loggedPlugin }

func (f loggedFrame) ID() string                { return "log" }
func (f loggedFrame) View(int, int) string      { return "log" }
func (f loggedFrame) Hints() []sdk.KeyHint      { return nil }
func (f loggedFrame) Quits(key tea.KeyMsg) bool { return false }
func (f loggedFrame) Update(msg tea.Msg) (sdk.Frame, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok && key.Type == tea.KeyEsc && !f.plugin.busy {
		return f, func() tea.Msg { return sdk.DeactivateMsg{} }
	}
	return f, nil
}

func TestRecord_GivenALogOnScreen_ShouldLeaveOutItsKeysOnlyWhileTerraformRuns(t *testing.T) {
	for name, tc := range map[string]struct {
		busy, invalidating bool
		keys, tape, view   string
	}{
		"terraform runs":                         {busy: true, keys: "esc", view: "init"},
		"terraform ended, events queued":         {invalidating: true, keys: "esc", tape: "key esc\n"},
		"events queued, another view is refused": {invalidating: true, keys: ": s t a t e enter", tape: "key :\nkey s\nkey t\nkey a\nkey t\nkey e\nkey esc\n", view: "init"},
	} {
		t.Run(name, func(t *testing.T) {
			p := &loggedPlugin{mockPlugin: mockPlugin{id: "init", name: "Init"}, busy: tc.busy, invalidating: tc.invalidating}
			p.stack.Push(loggedFrame{p})
			registry := plugin.NewRegistry()
			registry.RegisterFactory("init", func(sdk.Service) sdk.Plugin { return p }, plugin.PluginMeta{Keybinding: "i", MenuVisible: true})
			registry.RegisterFactory("state", func(sdk.Service) sdk.Plugin { return &mockPlugin{id: "state", name: "State"} }, plugin.PluginMeta{Keybinding: "s", MenuVisible: true})
			if err := registry.Build(nil, nil); err != nil {
				t.Fatal(err)
			}
			app := NewApp(config.Config{Dir: t.TempDir()}, newMockService("default", nil), registry, nil)
			begin(app)
			app.nav.Start(p)
			dir := t.TempDir()
			recorder := macro.NewRecorder(app, dir, 80, 24)
			driver := macro.NewDriver(recorder, 80, 24)

			for _, key := range strings.Fields(tc.keys) {
				driver.SendKey(key)
			}

			recorder.Update(tea.WindowSizeMsg{Width: 80, Height: 24}) // an empty recording has no tape
			if tape, want := finishTape(t, recorder, dir), tc.tape+"resize 80 24\n"; tape != want {
				t.Errorf("tape = %q, want %q", tape, want)
			}
			(&appDriver{recorder.Inner().(App)}).expect(t, tc.view)
		})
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
			tape: "w n m y space n e w space w s enter", created: []string{"my\u00a0new ws"},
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
			if live, replayed := live.svc.WorkspaceNewCalls, replayed.svc.WorkspaceNewCalls; !slices.Equal(live, tc.created) || len(replayed) != len(live) {
				t.Errorf("created %q live and %q in the replay, want %q", live, replayed, tc.created)
			}
			if len(live.svc.ApplyCalls)+len(replayed.svc.ApplyCalls)+len(live.svc.StateRmCalls)+len(replayed.svc.StateRmCalls) != 0 {
				t.Error("the paste answered a question")
			}
		})
	}
}

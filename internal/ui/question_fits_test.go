package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiforceunlock "github.com/lmarqs/terraform-ui/plugins/forceunlock"
	tfuiimport "github.com/lmarqs/terraform-ui/plugins/import"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
	tfuitaint "github.com/lmarqs/terraform-ui/plugins/taint"
)

const tooSmallLine = "Question closed, nothing changed: the terminal is too small for it"

var wideAddress = "terraform_data." + strings.Repeat("w", 300)

// newAskingApp returns an App without a size, over a state and a plan that hold
// wideAddress. It records the address or lock of every change.
func newAskingApp(t *testing.T, standalone *StandaloneConfig) *stateActionsApp {
	t.Helper()
	s := &stateActionsApp{}
	resource := sdk.Resource{Address: wideAddress}
	recordFirst := func(ctx context.Context, address, _ string) error { return s.record(ctx, address) }
	svc := &sdktest.MockService{
		StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
			return []sdk.Resource{resource}, nil
		},
		PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return &sdk.PlanSummary{ToUpdate: 1, Changes: []sdk.PlanChange{{Resource: resource, Action: sdk.ActionUpdate}}}, nil
		},
		StateRmFn: s.record, TaintFn: s.record, UntaintFn: s.record,
		ForceUnlockFn: func(ctx context.Context, lockID string, _ sdk.ForceUnlockOptions) error { return s.record(ctx, lockID) },
		StateMoveFn:   recordFirst, ImportFn: recordFirst,
	}
	s.app = newAskingAppOver(t, standalone, svc).app
	return s
}

func newAskingAppOver(t *testing.T, standalone *StandaloneConfig, svc sdk.Service) *stateActionsApp {
	t.Helper()
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", tfuistate.New, plugin.PluginMeta{})
	registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{})
	registry.RegisterFactory("taint", tfuitaint.New, plugin.PluginMeta{Nav: plugin.NavPush})
	registry.RegisterFactory("untaint", tfuitaint.NewUntaint, plugin.PluginMeta{Nav: plugin.NavPush})
	registry.RegisterFactory("import", tfuiimport.New, plugin.PluginMeta{Nav: plugin.NavPush})
	registry.RegisterFactory("forceunlock", tfuiforceunlock.New, plugin.PluginMeta{Nav: plugin.NavPush})
	registry.Build(svc, nil)
	return &stateActionsApp{app: NewApp(config.Config{Dir: t.TempDir(), PreloadedData: true}, svc, registry, nil, standalone)}
}

func askInView(view string, ask func(s *stateActionsApp)) func(*testing.T, tea.WindowSizeMsg) *stateActionsApp {
	return func(t *testing.T, size tea.WindowSizeMsg) *stateActionsApp {
		s := newAskingApp(t, nil)
		drainPolicyAppCommand(&s.app, s.app.Init())
		s.send(smallScreen)
		s.send(sdk.NavigateMsg{PluginID: view})
		s.send(size)
		ask(s)
		return s
	}
}

func askStandalone(id string, activate func(p sdk.Plugin) tea.Cmd) func(*testing.T, tea.WindowSizeMsg) *stateActionsApp {
	return func(t *testing.T, size tea.WindowSizeMsg) *stateActionsApp {
		s := newAskingApp(t, &StandaloneConfig{PluginID: id, Activate: activate})
		s.send(size)
		drainPolicyAppCommand(&s.app, s.app.Init())
		return s
	}
}

func pressing(keys string) func(s *stateActionsApp) {
	return func(s *stateActionsApp) { s.press(keys) }
}

func activateTaint(p sdk.Plugin) tea.Cmd {
	return p.(*tfuitaint.Plugin).Activate(tfuitaint.Input{Addrs: []string{wideAddress}})
}

func activateImport(p sdk.Plugin) tea.Cmd {
	return p.(*tfuiimport.Plugin).Activate(tfuiimport.Input{Addr: wideAddress, ID: "i-1"})
}

type singleQuestion struct {
	name     string
	ask      func(t *testing.T, size tea.WindowSizeMsg) *stateActionsApp
	question string
	passed   string
}

var standaloneQuestions = []singleQuestion{
	{"standalone taint", askStandalone("taint", activateTaint), "Taint " + wideAddress + "? (will recreate on next apply)", wideAddress},
	{"standalone untaint", askStandalone("untaint", activateTaint), "Untaint " + wideAddress + "?", wideAddress},
	{"standalone import", askStandalone("import", activateImport), "Import i-1 as " + wideAddress + "?", wideAddress},
}

var singleQuestions = append([]singleQuestion{
	{"state d", askInView("state", pressing("d")), "Remove " + wideAddress + " from state?", wideAddress},
	{"state t", askInView("state", pressing("t")), "Taint " + wideAddress + "? (will recreate on next apply)", wideAddress},
	{"state T", askInView("state", pressing("T")), "Untaint " + wideAddress + "?", wideAddress},
	{"state m", askInView("state", func(s *stateActionsApp) {
		s.press("m2")
		s.send(keyPress("enter"))
	}), "Move " + wideAddress + " → " + wideAddress + "2?", wideAddress},
	{"plan t", askInView("plan", pressing("t")), "Taint " + wideAddress + "? (will recreate on next apply)", wideAddress},
	{"force-unlock", askInView("state", func(s *stateActionsApp) {
		s.send(sdk.LockDetectedEvent{Lock: &sdk.StateLock{ID: wideAddress}})
		s.send(sdk.NavigateMsg{PluginID: "forceunlock"})
	}), "Force-unlock " + wideAddress + "? This is dangerous if another operation is running.", wideAddress},
}, standaloneQuestions...)

func assertRefusedAsTooSmall(t *testing.T, s *stateActionsApp) {
	t.Helper()
	if view := squash(s.app.View()); s.app.input.isOpen() || strings.Contains(view, "(y/n)") || !strings.Contains(view, squash(tooSmallLine)) {
		t.Errorf("want no question and %q:\n%s", tooSmallLine, s.app.View())
	}
	assertPasses(t, s, nil)
}

func TestSingleQuestion_ShouldBeAskedOnlyWhereItShowsWhole(t *testing.T) {
	for _, q := range singleQuestions {
		rows := len(q.ask(t, smallScreen).app.input.rows(smallScreen.Width - 2))
		if rows < 4 {
			t.Fatalf("%s: setup: the question takes %d rows", q.name, rows)
		}
		for name, tc := range map[string]struct {
			size tea.WindowSizeMsg
			fits bool
		}{
			"as many rows as it takes":    {tea.WindowSizeMsg{Width: 80, Height: rows}, true},
			"a row less":                  {tea.WindowSizeMsg{Width: 80, Height: rows - 1}, false},
			"as wide as the answer keys":  {tea.WindowSizeMsg{Width: 9, Height: 200}, true},
			"narrower than the keys":      {tea.WindowSizeMsg{Width: 8, Height: 200}, false},
			"no room beside the margins":  {tea.WindowSizeMsg{Width: 2, Height: 200}, false},
			"a terminal of a single cell": {tea.WindowSizeMsg{Width: 1, Height: 1}, false},
		} {
			for how, s := range map[string]*stateActionsApp{
				"opened":  q.ask(t, tc.size),
				"resized": q.ask(t, smallScreen),
			} {
				t.Run(q.name+"/"+name+"/"+how, func(t *testing.T) {
					if how == "resized" {
						s.send(tc.size)
					}
					if !tc.fits {
						assertRefusedAsTooSmall(t, s)
						return
					}
					if screen := squash(s.screen()); !strings.Contains(screen, squash(q.question+" (y/n)")) {
						t.Errorf("want the whole question:\n%s", s.screen())
					}
					assertPasses(t, s, []string{q.passed})
				})
			}
		}
	}
}

func TestQuestionLines_GivenSkippedPinsAboveTheQuestion_ShouldStillLeaveARowForTheLines(t *testing.T) {
	listed := instances("terraform_data.web", 5)
	for height, fits := range map[int]bool{8: true, 7: false} {
		t.Run(fmt.Sprint(height), func(t *testing.T) {
			s := openStateListing(t, smallScreen, listed, append(slices.Clone(listed), "terraform_data.gone")...)
			s.resize(80, height)
			s.press("!d")
			if !fits {
				assertRefusedAsTooSmall(t, s)
				return
			}
			assertAsks(t, s, "d", listed)
			assertPasses(t, s, listed)
		})
	}
}

func TestTextPrompt_GivenATinyTerminal_ShouldStayOpenAndTakeTheTyping(t *testing.T) {
	s := askInView("state", pressing("m"))(t, tea.WindowSizeMsg{Width: 5, Height: 1})
	s.press("y")
	s.resize(4, 1)
	s.press("d")
	if s.app.input.answer != wideAddress+"yd" {
		t.Fatalf("prompt open = %t with the answer %q, want the typing in it", s.app.input.isOpen(), s.app.input.answer)
	}
	s.send(keyPress("enter"))
	assertRefusedAsTooSmall(t, s)
}

func TestQuestion_GivenNoTerminalSizeYet_ShouldWaitForItToDecide(t *testing.T) {
	for height, fits := range map[int]bool{5: true, 4: false} {
		t.Run(fmt.Sprint(height), func(t *testing.T) {
			addresses := instances("terraform_data.web", 11)
			s := startStandaloneTaint(t, addresses)
			if !s.app.input.isOpen() {
				t.Fatalf("closed before the size is known: %q", s.app.commandError)
			}
			s.resize(80, height)
			if !fits {
				assertRefusedAsTooSmall(t, s)
				return
			}
			assertAsks(t, s, "t", addresses)
			assertPasses(t, s, addresses)
		})
	}
}

func TestQuestion_GivenItsOwnReasonToClose_ShouldGiveThatOneFirst(t *testing.T) {
	s := askInView("state", pressing(""))(t, tea.WindowSizeMsg{Width: 5, Height: 1})
	request := sdk.InputConfirm("Remove it?", func() tea.Cmd { return nil })
	request.Closed = func() string { return "it is gone" }

	s.send(sdk.RequestInputMsg{Request: request})

	if want := "Question closed, nothing changed: it is gone"; s.app.commandError != want {
		t.Errorf("message = %q, want %q", s.app.commandError, want)
	}
}

func TestStandaloneQuestion_WhenRefused_ShouldLeaveAsAfterN(t *testing.T) {
	for _, q := range standaloneQuestions {
		for _, key := range []string{"q", "esc"} {
			t.Run(q.name+"/"+key, func(t *testing.T) {
				declined, refused := q.ask(t, smallScreen), q.ask(t, tea.WindowSizeMsg{Width: 80, Height: 2})
				declined.press("n")
				if declined.app.quitting || refused.app.quitting {
					t.Fatal("setup: the session ended before the key")
				}

				declined.send(keyPress(key))
				refused.send(keyPress(key))

				if !declined.app.quitting || !refused.app.quitting {
					t.Errorf("ends after n = %t, after a refusal = %t, want both", declined.app.quitting, refused.app.quitting)
				}
			})
		}
	}
}

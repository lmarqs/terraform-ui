package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
)

const sdiWeb = "terraform_data.web"

// sdiListed has a resource with two instances among neighbors that a state rm of
// it leaves alone.
var sdiListed = []string{
	sdiWeb,
	sdiWeb + "[0]",
	sdiWeb + "[1]",
	"terraform_data.web2[0]",
	"module.a.terraform_data.web[0]",
}

// sdiOpen opens State over a state that removes as terraform does: an address
// takes its instances with it, and one that matches nothing is an error.
func sdiOpen(t *testing.T, size tea.WindowSizeMsg, listed []string, pins ...string) *stateActionsApp {
	t.Helper()
	s := &stateActionsApp{}
	state := slices.Clone(listed)
	svc := &sdktest.MockService{
		StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
			resources := make([]sdk.Resource, len(state))
			for i, address := range state {
				resources[i].Address = address
			}
			return resources, nil
		},
		StateRmFn: func(_ context.Context, address string) error {
			s.passed = append(s.passed, address)
			if address == s.refuse {
				return errors.New("refused by terraform")
			}
			removed, _ := sdk.Pins{address}.Resolve(state)
			if len(removed) == 0 {
				return errors.New("no matching objects found: " + address)
			}
			state = slices.DeleteFunc(state, func(a string) bool { return slices.Contains(removed, a) })
			return nil
		},
	}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("state", tfuistate.New, plugin.PluginMeta{})
	registry.Build(svc, nil)
	s.app = NewApp(config.Config{Dir: t.TempDir(), PreloadedData: true, Pins: pins}, svc, registry, nil)
	drainPolicyAppCommand(&s.app, s.app.Init())
	s.send(size)
	s.send(sdk.NavigateMsg{PluginID: "state"})
	return s
}

func sdiSquash(text string) string { return strings.Join(strings.Fields(text), "") }

// sdiAssertAsks checks the whole question, so no other name can be in it.
func sdiAssertAsks(t *testing.T, s *stateActionsApp, lines ...string) {
	t.Helper()
	want := strings.Join(lines, "\n") + " (y/n)"
	if !strings.Contains(sdiSquash(s.screen()), sdiSquash(want)) {
		t.Errorf("want the question:\n%s\nscreen:\n%s", want, s.screen())
	}
}

// sdiTruncated words the question that names the first resources of total and
// counts the rest.
func sdiTruncated(listed []string, named int) []string {
	lines := []string{fmt.Sprintf("Remove %d resources from state?", len(listed))}
	lines = append(lines, listed[:named]...)
	return append(lines, fmt.Sprintf("and %d more, instances of the same resource", len(listed)-named))
}

func sdiAssertPasses(t *testing.T, s *stateActionsApp, want ...string) {
	t.Helper()
	s.press("y")
	if !slices.Equal(s.passed, want) {
		t.Errorf("passed to terraform = %q, want %q", s.passed, want)
	}
}

// sdiAssertLists checks the rows of the reloaded list.
func sdiAssertLists(t *testing.T, s *stateActionsApp, want ...string) {
	t.Helper()
	view := ansi.Strip(s.app.ActivePlugin().View(78, 18))
	var rows []string
	for _, field := range strings.Fields(view) {
		if strings.Contains(field, "terraform_data.") {
			rows = append(rows, field)
		}
	}
	if !slices.Equal(rows, want) {
		t.Errorf("list = %q, want %q:\n%s", rows, want, view)
	}
}

func TestStateDelete_GivenAnAddressWithInstances_ShouldNameEveryResourceItRemoves(t *testing.T) {
	for _, tc := range []struct{ name, keys string }{
		{"d in the list", "d"},
		{"d in the detail view", "id"},
		{"d in the palette", "!d"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := sdiOpen(t, smallScreen, sdiListed)

			s.press(tc.keys)

			sdiAssertAsks(t, s, "Remove 3 resources from state?", sdiWeb, sdiWeb+"[0]", sdiWeb+"[1]")
			sdiAssertPasses(t, s, sdiWeb)
			sdiAssertLists(t, s, "terraform_data.web2[0]", "module.a.terraform_data.web[0]")
		})
	}
}

func TestStateDelete_GivenAnAddressThatCoversNothingElse_ShouldAskAboutItAlone(t *testing.T) {
	for _, tc := range []struct {
		name, keys, address string
		listed, left        []string
	}{
		{"no instances", "d", sdiWeb, []string{sdiWeb, "terraform_data.web2[0]"}, []string{"terraform_data.web2[0]"}},
		{"one instance beside the address", "jd", sdiWeb + "[0]", []string{sdiWeb, sdiWeb + "[0]"}, []string{sdiWeb}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := sdiOpen(t, smallScreen, tc.listed)

			s.press(tc.keys)

			sdiAssertAsks(t, s, "Remove "+tc.address+" from state?")
			sdiAssertPasses(t, s, tc.address)
			sdiAssertLists(t, s, tc.left...)
		})
	}
}

// 80x16 leaves 12 rows: the question, ten names and the count of the other 11.
func TestStateDelete_GivenMoreInstancesThanFit_ShouldCountTheRest(t *testing.T) {
	listed := append([]string{sdiWeb}, instances(sdiWeb, 20)...)
	s := sdiOpen(t, tea.WindowSizeMsg{Width: 80, Height: 16}, listed)

	s.press("d")

	sdiAssertAsks(t, s, sdiTruncated(listed, 10)...)
	if view := s.screen(); strings.Contains(view, "pinned") {
		t.Errorf("speaks of pins without one:\n%s", view)
	}
	sdiAssertPasses(t, s, sdiWeb)
}

func TestStateDelete_GivenAScreenTooSmallToNameTheInstances_ShouldRefuse(t *testing.T) {
	s := sdiOpen(t, tea.WindowSizeMsg{Width: 80, Height: 5}, sdiListed)

	s.press("d")

	view := s.screen()
	if strings.Contains(view, "(y/n)") || !strings.Contains(view, "Nothing removed: the terminal is too small for the confirmation") {
		t.Errorf("want a refusal:\n%s", view)
	}
	sdiAssertPasses(t, s)
}

func TestStateDelete_WhenTheScreenIsResized_ShouldRewordTheQuestionOrCloseIt(t *testing.T) {
	listed := append([]string{sdiWeb}, instances(sdiWeb, 20)...)
	s := sdiOpen(t, smallScreen, listed)
	s.press("d")
	sdiAssertAsks(t, s, sdiTruncated(listed, 18)...)

	s.resize(80, 16)
	sdiAssertAsks(t, s, sdiTruncated(listed, 10)...)
	s.resize(80, 50)
	sdiAssertAsks(t, s, append([]string{"Remove 21 resources from state?"}, listed...)...)

	s.resize(80, 5)
	if view := s.screen(); strings.Contains(view, "(y/n)") || !strings.Contains(view, "nothing changed") {
		t.Errorf("want the question closed:\n%s", view)
	}
	sdiAssertPasses(t, s)
}

// A count points to the list, which Inspect covers, so there every name must fit.
func TestStateDelete_GivenInspectCoversTheList_ShouldAskOnlyWhenItNamesEveryInstance(t *testing.T) {
	listed := append([]string{sdiWeb}, instances(sdiWeb, 20)...)
	every := append([]string{"Remove 21 resources from state?"}, listed...)
	const refusal = "Nothing removed: the confirmation cannot name every instance here. Press Esc and delete from the list"

	t.Run("too short", func(t *testing.T) {
		s := sdiOpen(t, tea.WindowSizeMsg{Width: 80, Height: 16}, listed)
		s.press("id")
		if view := s.screen(); strings.Contains(view, "(y/n)") || !strings.Contains(sdiSquash(view), sdiSquash(refusal)) {
			t.Errorf("want a refusal that names the list:\n%s", view)
		}
		sdiAssertPasses(t, s)

		s.send(tea.KeyMsg{Type: tea.KeyEsc})
		s.press("d")
		sdiAssertAsks(t, s, sdiTruncated(listed, 10)...)
	})
	t.Run("tall enough, then resized", func(t *testing.T) {
		s := sdiOpen(t, tea.WindowSizeMsg{Width: 80, Height: 50}, listed)
		s.press("id")
		sdiAssertAsks(t, s, every...)

		s.resize(80, 40)
		sdiAssertAsks(t, s, every...)
		s.resize(80, 16)
		if view := s.screen(); strings.Contains(view, "(y/n)") || !strings.Contains(view, "nothing changed") {
			t.Errorf("want the question closed:\n%s", view)
		}
		sdiAssertPasses(t, s)
	})
}

// terraform fails a state rm of an instance that an earlier one already removed.
func TestStatePaletteDelete_GivenAnInstanceAnEarlierAddressRemoves_ShouldNotPassIt(t *testing.T) {
	const db, other = "terraform_data.db", "terraform_data.other"
	listed := []string{sdiWeb, sdiWeb + "[0]", db, other}
	for _, tc := range []struct {
		name     string
		pins     []string
		refuse   string
		question []string
		passed   []string
		left     []string
		result   string
	}{
		{
			name:     "listed instance",
			pins:     []string{sdiWeb, db},
			question: []string{"Remove 3 resources from state?", sdiWeb, sdiWeb + "[0]", db},
			passed:   []string{sdiWeb, db},
			left:     []string{other},
		},
		{
			name:     "unlisted instance",
			pins:     []string{sdiWeb, sdiWeb + "[7]"},
			question: []string{"Remove 2 resources from state?", sdiWeb, sdiWeb + "[0]"},
			passed:   []string{sdiWeb},
			left:     []string{db, other},
		},
		{
			name:     "failure beside an unlisted instance",
			pins:     []string{sdiWeb, sdiWeb + "[7]", db},
			refuse:   db,
			question: []string{"Remove 3 resources from state?", sdiWeb, sdiWeb + "[0]", db},
			passed:   []string{sdiWeb, db},
			result:   "2 of 3 removed",
		},
		{
			name:     "failure after a covered instance",
			pins:     []string{sdiWeb, db, other},
			refuse:   other,
			question: []string{"Remove 4 resources from state?", sdiWeb, sdiWeb + "[0]", db, other},
			passed:   []string{sdiWeb, db, other},
			result:   "3 of 4 removed",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := sdiOpen(t, smallScreen, listed, tc.pins...)
			s.refuse = tc.refuse

			s.press("!d")

			sdiAssertAsks(t, s, tc.question...)
			sdiAssertPasses(t, s, tc.passed...)
			if tc.result == "" {
				sdiAssertLists(t, s, tc.left...)
				return
			}
			if view := ansi.Strip(s.app.ActivePlugin().View(78, 18)); !strings.Contains(view, tc.result) {
				t.Errorf("result does not say %q:\n%s", tc.result, view)
			}
		})
	}
}

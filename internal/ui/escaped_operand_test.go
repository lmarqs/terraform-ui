package ui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiimport "github.com/lmarqs/terraform-ui/plugins/import"
)

func TestQuestion_GivenPinsThatDrawAlike_ShouldTellThemApartAndPassThemUnchanged(t *testing.T) {
	const tab, bell, zeroWidth = "terraform_data.gone[\"a\tb\"]", "terraform_data.gone[\"a\ab\"]", "terraform_data.gone[\"a\u200bb\"]"
	pins := []string{tab, `terraform_data.gone["a    b"]`, `terraform_data.gone["a\tb"]`, bell, zeroWidth, `terraform_data.gone["ab"]`}
	want := []string{
		`  terraform_data.gone["a\x{9}b"]`, `  terraform_data.gone["a    b"]`, `  terraform_data.gone["a\tb"]`,
		`  terraform_data.gone["a\x{7}b"]`, `  terraform_data.gone["a\x{200b}b"]`, `  terraform_data.gone["ab"]`,
	}
	for _, tc := range batchCases()[:3] {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.open(t, []string{"terraform_data.web"}, pins...)
			s.press("!" + tc.key)
			assertLineRows(t, s, want)
			assertPasses(t, s, pins)
		})
	}
}

func TestSingleQuestion_GivenATab_ShouldShowItEscapedAndPassItUnchanged(t *testing.T) {
	const address, shown = "terraform_data.web[\"a\tb\"]", `terraform_data.web["a\x{9}b"]`
	var passed []string
	record := func(_ context.Context, operand string) error { passed = append(passed, operand); return nil }
	recordBoth := func(_ context.Context, first, second string) error {
		passed = append(passed, first, second)
		return nil
	}
	svc := &sdktest.MockService{
		StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
			return []sdk.Resource{{Address: address}}, nil
		},
		StateRmFn: func(ctx context.Context, addresses ...string) error { return record(ctx, addresses[0]) },
		TaintFn:   record, UntaintFn: record, StateMoveFn: recordBoth, ImportFn: recordBoth,
		ForceUnlockFn: func(ctx context.Context, lockID string, _ sdk.ForceUnlockOptions) error { return record(ctx, lockID) },
	}
	for _, tc := range []struct {
		name, question string
		ask            func(s *stateActionsApp)
		want           []string
	}{
		{"d", "Remove " + shown + " from state?", pressing("d"), []string{address}},
		{"t", "Taint " + shown + "?", pressing("t"), []string{address}},
		{"T", "Untaint " + shown + "?", pressing("T"), []string{address}},
		{"m", "Move " + shown + " → " + shown + "2?", func(s *stateActionsApp) { s.press("m2"); s.send(keyPress("enter")) }, []string{address, address + "2"}},
		{"force-unlock", `Force-unlock a\x{9}b?`, func(s *stateActionsApp) {
			s.send(sdk.LockDetectedEvent{Lock: &sdk.StateLock{ID: "a\tb"}})
			s.send(sdk.NavigateMsg{PluginID: "forceunlock"})
		}, []string{"a\tb"}},
		{"import", "Import i\\x{9}1 as " + shown + "?", func(s *stateActionsApp) {
			p, _ := s.app.registry.ByID("import")
			drainPolicyAppCommand(&s.app, p.(*tfuiimport.Plugin).Activate(tfuiimport.Input{Addr: address, ID: "i\t1"}))
		}, []string{address, "i\t1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			passed = nil
			s := newAskingAppOver(t, nil, svc)
			drainPolicyAppCommand(&s.app, s.app.Init())
			s.send(tea.WindowSizeMsg{Width: 200, Height: 24})
			s.send(sdk.NavigateMsg{PluginID: "state"})
			tc.ask(s)
			if screen := s.screen(); !strings.Contains(screen, tc.question) {
				t.Fatalf("want %q:\n%s", tc.question, screen)
			}
			s.press("y")
			if fmt.Sprintf("%q", passed) != fmt.Sprintf("%q", tc.want) {
				t.Errorf("passed to terraform = %q, want %q", passed, tc.want)
			}
		})
	}
}

func TestStateDelete_GivenKeysThatDifferInAnInvisibleCharacter_ShouldAskDifferentQuestions(t *testing.T) {
	asked := map[string]string{}
	for address, shown := range map[string]string{
		`terraform_data.web["ab"]`:             `terraform_data.web["ab"]`,
		"terraform_data.web[\"a\u034fb\"]":     `terraform_data.web["a\x{34f}b"]`,
		"terraform_data.web[\"cafe\u0301 1\"]": "terraform_data.web[\"cafe\u0301 1\"]",
	} {
		s := openStateListing(t, smallScreen, []string{address})
		s.press("d")
		screen := s.screen()
		if !strings.Contains(screen, "Remove "+shown+" from state? (y/n)") {
			t.Errorf("%q: want it shown as %s:\n%s", address, shown, screen)
		}
		_, question, _ := strings.Cut(screen, "Remove ")
		if other, taken := asked[question]; taken {
			t.Errorf("%q and %q ask the same question", address, other)
		}
		asked[question] = address
		assertPasses(t, s, []string{address})
	}
}

package plan

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func keyNamed(name string) tea.KeyMsg {
	switch name {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "ctrl+r":
		return tea.KeyMsg{Type: tea.KeyCtrlR}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(name)}
}

func TestKeys_GivenNothingToActOn_ShouldDoNothing(t *testing.T) {
	const row, apply = "enter i space t T e / !", " a A"
	locked := errors.New("Error acquiring the state lock\n  ID:        abc-123\n")
	for _, tc := range []struct {
		name    string
		arrange func(p *Plugin)
		keys    string
	}{
		{"no plan yet", func(*Plugin) {}, "i space t T e / ! u ctrl+r" + apply},
		{"plan running", func(p *Plugin) { p.status = sdk.StatusLoading }, row + " u ctrl+r" + apply},
		{"failed without a lock", func(p *Plugin) { p.Update(PlanResultMsg{Err: errors.New("boom")}) }, row + " u" + apply},
		{"no changes", func(p *Plugin) { p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{}}) }, row + " u" + apply},
		{"no summary", func(p *Plugin) { p.Update(PlanResultMsg{}) }, row + " u" + apply},
		{"rows hidden by a cancelled replan", func(p *Plugin) {
			p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: twoChanges()}})
			p.Refresh()
			p.Cancel()
		}, row + " u" + apply},
		{"rows hidden by an error", func(p *Plugin) {
			p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: twoChanges()}})
			p.Update(PlanResultMsg{Err: errors.New("boom")})
		}, row + " u" + apply},
		{"planned after a lock", func(p *Plugin) {
			p.Update(PlanResultMsg{Err: locked})
			p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: twoChanges()}})
		}, "u !"},
		{"module row", func(p *Plugin) {
			p.Update(PlanResultMsg{Summary: &sdk.PlanSummary{Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "module.a.aws_instance.one"}}}}})
			pressList(p, tea.KeyCtrlT)
		}, "t T e"},
	} {
		for _, key := range strings.Fields(tc.keys) {
			t.Run(tc.name+"/"+key, func(t *testing.T) {
				p := newTestPlugin(&sdktest.MockService{})
				tc.arrange(p)
				before := p.Status()

				cmd := p.stack.Update(keyNamed(strings.Replace(key, "space", " ", 1)))

				if cmd != nil || p.stack.Depth() != 1 || p.Status() != before || p.CapturesKeys() {
					t.Errorf("command = %t, stack depth = %d, status = %v, filter open = %t; want nothing to happen", cmd != nil, p.stack.Depth(), p.Status(), p.CapturesKeys())
				}
			})
		}
	}
}

func TestKeys_ShouldRequestWhatTheyAreFor(t *testing.T) {
	const address = "aws_instance.a"
	locked := func(p *Plugin) { p.lockInfo, p.status = &sdk.StateLock{ID: "abc-123"}, sdk.StatusError }
	list := func(*Plugin) {}
	details := func(p *Plugin) { p.inspectSelected() }
	for _, tc := range []struct {
		name string
		open func(p *Plugin)
		key  string
		want tea.Msg
	}{
		{"list", list, "t", sdk.TaintRequestMsg{Addresses: []string{address}}},
		{"list", list, "T", sdk.UntaintRequestMsg{Addresses: []string{address}}},
		{"list", list, "e", sdk.EditRequestMsg{Addresses: []string{address}}},
		{"list", list, "esc", sdk.DeactivateMsg{}},
		{"details", details, "e", sdk.EditRequestMsg{Addresses: []string{address}}},
		{"lock", locked, "u", sdk.NavigateMsg{PluginID: "forceunlock"}},
	} {
		t.Run(tc.name+"/"+tc.key, func(t *testing.T) {
			p, _ := newPlanPluginWithChanges(twoChanges())
			tc.open(p)

			cmd := p.stack.Update(keyNamed(tc.key))

			if cmd == nil {
				t.Fatal("no command")
			}
			if got := cmd(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("message = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestFrames_WhenTheMessageIsNoKey_ShouldIgnoreIt(t *testing.T) {
	p, _ := newPlanPluginWithChanges(twoChanges())
	for _, id := range []string{"list", "inspect"} {
		if cmd := p.stack.Update(struct{}{}); cmd != nil || p.stack.Peek().ID() != id {
			t.Errorf("command = %t, top frame = %q; want none on %s", cmd != nil, p.stack.Peek().ID(), id)
		}
		p.inspectSelected()
	}
}

func TestListFrame_Hints_ShouldNameTheKeysThatAct(t *testing.T) {
	log := sdk.KeyHint{Key: "l", Description: "log"}
	quit := sdk.HintSetQuit.Hints()
	refresh := (sdk.HintSetRefresh | sdk.HintSetQuit).Hints()
	withChanges, _ := newPlanPluginWithChanges(twoChanges())
	for _, tc := range []struct {
		name    string
		status  sdk.Status
		summary *sdk.PlanSummary
		log     bool
		want    []sdk.KeyHint
	}{
		{"no plan yet", sdk.StatusIdle, nil, false, append([]sdk.KeyHint{{Key: "Enter", Description: "plan"}}, quit...)},
		{"plan running", sdk.StatusLoading, nil, false, quit},
		{"failed", sdk.StatusError, nil, false, (sdk.HintSetRetry | sdk.HintSetQuit).Hints()},
		{"no summary", sdk.StatusDone, nil, false, refresh},
		{"no changes", sdk.StatusDone, &sdk.PlanSummary{}, false, refresh},
		{"no changes, with a log", sdk.StatusDone, &sdk.PlanSummary{}, true, append(refresh[:len(refresh):len(refresh)], log)},
		{"changes, with a log", sdk.StatusDone, &sdk.PlanSummary{Changes: twoChanges()}, true, append(withChanges.list.Hints(), log)},
		{"unknown status", sdk.Status(99), nil, false, quit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newTestPlugin(&sdktest.MockService{})
			p.status, p.summary = tc.status, tc.summary
			if tc.summary != nil {
				p.list.SetItems(tc.summary.Changes, 0)
			}
			if tc.log {
				p.lastStream = frames.NewStreamFrame("terraform plan", nil, nil)
			}

			if got := p.stack.Hints(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("hints = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDetailFrame_WhenSpacePressed_ShouldTogglePin(t *testing.T) {
	p, h := newTestPluginWithHarness(&sdktest.MockService{})
	p.status = sdk.StatusDone
	p.summary = &sdk.PlanSummary{
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "a"}, AttributeDiffs: []sdk.AttributeDiff{{Key: "name"}}},
		},
	}
	p.list.SetItems(p.summary.Changes, 0)

	p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})
	cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd != nil {
		cmd()
	}
	if len(h.PinRequests) == 0 || h.PinRequests[0] != "a" {
		t.Error("space in detail should request pin for address 'a'")
	}
}

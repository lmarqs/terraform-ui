package plan

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

var namedKeys = map[string]tea.KeyType{
	"enter": tea.KeyEnter, "esc": tea.KeyEsc, "ctrl+r": tea.KeyCtrlR, "ctrl+t": tea.KeyCtrlT,
	"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
	"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "home": tea.KeyHome, "end": tea.KeyEnd,
}

func keyNamed(name string) tea.KeyMsg {
	if keyType, ok := namedKeys[name]; ok {
		return tea.KeyMsg{Type: keyType}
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

func TestKeys_GivenAKeyOfTheListOrTheDetails_ShouldLeaveItToThem(t *testing.T) {
	const wide = "with_a_name_that_is_a_good_deal_wider_than_the_view"
	var changes []sdk.PlanChange
	for i := range 20 {
		change := sdk.PlanChange{Resource: sdk.Resource{Address: fmt.Sprintf("module.a.aws_instance.%s_%02d", wide, i)}, Action: sdk.ActionUpdate}
		for j := range 40 {
			change.AttributeDiffs = append(change.AttributeDiffs, sdk.AttributeDiff{Key: fmt.Sprintf("%s_%02d", wide, j), OldValue: "a", NewValue: "b"})
		}
		changes = append(changes, change)
	}
	moves := map[string]string{
		"down": "", "j": "", "pgdown": "", "end": "", "G": "", "right": "",
		"up": "G", "k": "G", "pgup": "G", "home": "G", "g": "G", "left": "right",
	}
	list := maps.Clone(moves)
	maps.Copy(list, map[string]string{"i": "", "enter": "", "]": "ctrl+t", "[": "ctrl+t ]"})
	toList := func(p *Plugin, key tea.KeyMsg) { p.list.HandleKey(key) }
	toDetails := func(p *Plugin, key tea.KeyMsg) { p.detail.HandleKey(key) }
	for view, tc := range map[string]struct {
		open string
		keys map[string]string
		pass func(*Plugin, tea.KeyMsg)
	}{"list": {"", list, toList}, "details": {"enter ", moves, toDetails}} {
		for key, before := range tc.keys {
			t.Run(view+"/"+key, func(t *testing.T) {
				drawn := func(p *Plugin) string { return fmt.Sprintln(p.CursorPosition()) + p.View(40, 12) }
				ready := func() *Plugin {
					p, _ := newPlanPluginWithChanges(changes)
					drawn(p)
					for _, key := range strings.Fields(tc.open + before) {
						p.stack.Update(keyNamed(key))
						drawn(p)
					}
					return p
				}
				p, direct := ready(), ready()
				was := drawn(p)

				cmd := p.stack.Update(keyNamed(key))
				tc.pass(direct, keyNamed(key))

				if now, want := drawn(p), drawn(direct); now != want || now == was || cmd != nil {
					t.Errorf("command = %t, view =\n%s\nwant the key to give\n%s", cmd != nil, now, want)
				}
			})
		}
	}
}

// An apply request opens the hidden rows first, as ] does, so only an open tree tells them apart.
func TestExpandKey_GivenAnOpenTree_ShouldNotAskToApply(t *testing.T) {
	p, _ := newPlanPluginWithChanges([]sdk.PlanChange{{Resource: sdk.Resource{Address: "module.a.aws_instance.one"}, Action: sdk.ActionCreate}})
	pressList(p, tea.KeyCtrlT)
	pressKeys(p, "]")

	if cmd := pressKeys(p, "]"); cmd != nil || p.Busy() {
		t.Errorf("command = %t, Busy() = %t; want nothing", cmd != nil, p.Busy())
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

			for _, lock := range []*sdk.StateLock{nil, {ID: "abc-123"}} {
				p.lockInfo = lock
				if got := p.stack.Hints(); !reflect.DeepEqual(got, tc.want) {
					t.Errorf("hints with lock %v = %v, want %v", lock, got, tc.want)
				}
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

package state

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func newTrackingPlugin(svc *sdktest.MockService, resources []sdk.Resource) (*Plugin, *sdktest.PluginDepsHarness) {
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	p.status = sdk.StatusDone
	p.resources = resources
	p.list.SetItems(p.resources, 0)
	return p, h
}

func assertQuestion(t *testing.T, req sdk.InputRequest, question string, listed ...string) {
	t.Helper()
	var lines []string
	for _, address := range listed {
		lines = append(lines, "  "+address)
	}
	if req.Prompt != question+" (y/n)" || !slices.Equal(req.Lines, lines) {
		t.Errorf("question = %q with the lines %q, want %q with %q", req.Prompt, req.Lines, question, lines)
	}
}

func TestStatePalette_GivenPins_ShouldRemoveInOneCommandWhatItConfirms(t *testing.T) {
	resources := []sdk.Resource{{Address: "aws_instance.web[0]"}, {Address: "aws_instance.web[1]"}, {Address: "aws_instance.db"}}
	for _, tc := range []struct {
		name   string
		pins   sdk.Pins
		prompt string
		passed []string
	}{
		{
			"two instances", sdk.Pins{"aws_instance.web[1]", "aws_instance.web[0]"},
			"Remove 2 resources from state?",
			[]string{"aws_instance.web[1]", "aws_instance.web[0]"},
		},
		{"one resource", sdk.Pins{"aws_instance.db"}, "Remove aws_instance.db from state?", []string{"aws_instance.db"}},
		{
			"pin whose row is gone", sdk.Pins{"aws_instance.gone[0]", "aws_instance.db"},
			"Remove 2 resources from state?",
			[]string{"aws_instance.gone[0]", "aws_instance.db"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &sdktest.MockService{}
			p, _ := newTrackingPlugin(svc, resources)
			p.pins.Toggle(tc.pins...)
			p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})

			req := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})().(sdk.RequestInputMsg)
			lines := tc.passed
			if len(lines) == 1 {
				lines = nil
			}
			assertQuestion(t, req.Request, tc.prompt, lines...)
			firstResult(req.Request.Callback("y"))

			if want := [][]string{tc.passed}; !reflect.DeepEqual(svc.StateRmCalls, want) {
				t.Errorf("state rm calls = %q, want %q", svc.StateRmCalls, want)
			}
		})
	}
}

func TestDetailFrame_GivenManyInstances_ShouldListEveryOne(t *testing.T) {
	addresses := []string{"aws_x.web"}
	resources := []sdk.Resource{{Address: "aws_x.web"}}
	for i := range 30 {
		addresses = append(addresses, fmt.Sprintf("aws_x.web[%d]", i))
		resources = append(resources, sdk.Resource{Address: addresses[i+1]})
	}
	p, _ := newTrackingPlugin(&sdktest.MockService{}, resources)
	showDetail(p)
	p.detail.Open("aws_x.web", "")

	req := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})().(sdk.RequestInputMsg)

	assertQuestion(t, req.Request, "Remove 31 resources from state?", addresses...)
}

func TestRequestDelete_GivenAnAddressWithInstances_ShouldListItAheadOfEach(t *testing.T) {
	const web = "aws_x.web"
	p, _ := newTrackingPlugin(&sdktest.MockService{}, []sdk.Resource{{Address: web + "[0]"}, {Address: web}, {Address: web + "2[0]"}})

	req := p.requestDelete(false, web)().(sdk.RequestInputMsg).Request

	assertQuestion(t, req, "Remove 2 resources from state?", web, web+"[0]")
}

func newTestPlugin(resources []sdk.Resource) *Plugin {
	p, _ := newTrackingPlugin(&sdktest.MockService{}, resources)
	return p
}

func TestRequestMove_ShouldAskForTheDestinationAndMoveOnlyAfterAYes(t *testing.T) {
	svc := &sdktest.MockService{}
	p, _ := newTrackingPlugin(svc, nil)
	request := p.requestMove(false, "aws_instance.web")

	if input := request().(sdk.RequestInputMsg).Request; input.Mode != sdk.InputRequestText || input.Prompt != "Move to:" || input.Default != "aws_instance.web" {
		t.Errorf("request = %+v, want the destination asked with the address as its default", input)
	}
	for _, dest := range []string{"", "aws_instance.web"} {
		if answer(request, dest) != nil {
			t.Errorf("destination %q moves the resource", dest)
		}
	}
	confirm := answer(request, "aws_instance.new")
	if question := confirm().(sdk.RequestInputMsg).Request; question.Mode != sdk.InputRequestBool || answer(confirm, "n") != nil {
		t.Errorf("request = %+v, want a yes or no question, and no move on n", question)
	}

	if done, ok := firstResult(answer(confirm, "y")).(stateChangedMsg); !ok || done.err != nil || done.change != "Moving aws_instance.web → aws_instance.new" {
		t.Errorf("result = %+v, want aws_instance.web moved", done)
	}
	if want := [][2]string{{"aws_instance.web", "aws_instance.new"}}; !slices.Equal(svc.StateMoveCalls, want) {
		t.Errorf("StateMoveCalls = %q, want %q", svc.StateMoveCalls, want)
	}
}

// asked is the question msg puts to the user, or msg itself.
func asked(msg tea.Msg) any {
	if input, ok := msg.(sdk.RequestInputMsg); ok {
		return input.Request.Prompt
	}
	return msg
}

// withoutOnSuccess checks that a request of the palette has a function to run on success,
// and returns the request without it, because functions do not compare.
func withoutOnSuccess(t *testing.T, msg any) any {
	t.Helper()
	missing := false
	switch request := msg.(type) {
	case sdk.TaintRequestMsg:
		missing, msg = request.OnSuccess == nil, sdk.TaintRequestMsg{Addresses: request.Addresses}
	case sdk.UntaintRequestMsg:
		missing, msg = request.OnSuccess == nil, sdk.UntaintRequestMsg{Addresses: request.Addresses}
	case sdk.ImportRequestMsg:
		missing, msg = request.OnSuccess == nil, sdk.ImportRequestMsg{Address: request.Address}
	}
	if missing {
		t.Errorf("%T leaves the pins after a success", msg)
	}
	return msg
}

func TestActionKeys_ShouldActOnTheRowOrTheOpenDetails(t *testing.T) {
	const web = "aws_instance.web"
	views := map[string]func(p *Plugin){
		"list":    func(*Plugin) {},
		"details": func(p *Plugin) { showDetail(p); p.detail.Open(web, "") },
	}
	for key, want := range map[string]any{
		"d": "Remove " + web + " from state? (y/n)",
		"e": sdk.EditRequestMsg{Addresses: []string{web}},
		"m": "Move to:",
		"t": sdk.TaintRequestMsg{Addresses: []string{web}},
		"T": sdk.UntaintRequestMsg{Addresses: []string{web}},
		"n": sdk.ImportRequestMsg{Address: web},
	} {
		for view, open := range views {
			t.Run(view+"/"+key, func(t *testing.T) {
				p := newTestPlugin([]sdk.Resource{{Address: web}})
				open(p)

				_, cmd := p.Update(keyMsg(key))

				if cmd == nil {
					t.Fatal("the key does nothing")
				}
				if got := asked(cmd()); !reflect.DeepEqual(got, want) {
					t.Errorf("got %+v, want %+v", got, want)
				}
			})
		}
	}
}

func TestRowKeys_GivenNoRow_ShouldDoNothing(t *testing.T) {
	for _, tree := range []bool{false, true} {
		for _, key := range []string{"enter", "i", " ", "d", "e", "m", "t", "T", "n", "u", "!"} {
			p := newTestPlugin(nil)
			if tree {
				p.Update(keyMsg("ctrl+t"))
			}

			if _, cmd := p.Update(keyMsg(key)); cmd != nil || p.stack.Depth() != 1 {
				t.Errorf("tree = %t, %q: command = %t, %d frames; want nothing", tree, key, cmd != nil, p.stack.Depth())
			}
		}
	}
}

func TestListKeys_GivenRowsWithoutPinsOrLock_ShouldDoNothing(t *testing.T) {
	for _, key := range []string{"!", "u", "x", "z"} {
		p := newTestPlugin([]sdk.Resource{{Address: "aws_instance.web"}})

		if _, cmd := p.Update(keyMsg(key)); cmd != nil || p.stack.Depth() != 1 {
			t.Errorf("%q: command = %t, %d frames; want nothing", key, cmd != nil, p.stack.Depth())
		}
	}
}

func TestPalette_ShouldActOnItsTargets(t *testing.T) {
	one, two := []string{"a.one"}, []string{"a.one", "a.two"}
	for _, tc := range []struct {
		name string
		pins sdk.Pins
		want map[string]any
	}{
		{"one pin", one, map[string]any{
			"d": "Remove a.one from state? (y/n)",
			"m": "Move to:",
			"t": sdk.TaintRequestMsg{Addresses: one},
			"T": sdk.UntaintRequestMsg{Addresses: one},
			"n": sdk.ImportRequestMsg{Address: "a.one"},
			"e": sdk.EditRequestMsg{Addresses: one},
		}},
		{"two pins", two, map[string]any{
			"d": "Remove 2 resources from state? (y/n)",
			"m": nil,
			"t": sdk.TaintRequestMsg{Addresses: two},
			"T": sdk.UntaintRequestMsg{Addresses: two},
			"n": nil,
			"e": sdk.EditRequestMsg{Addresses: two},
		}},
	} {
		for key, want := range tc.want {
			t.Run(tc.name+"/"+key, func(t *testing.T) {
				p := newTestPlugin([]sdk.Resource{{Address: "a.one"}, {Address: "a.two"}})
				frame := p.buildActionFrame(tc.pins)

				var got any
				if _, cmd := frame.Update(keyMsg(key)); cmd != nil {
					got = withoutOnSuccess(t, asked(cmd()))
				}

				if !reflect.DeepEqual(got, want) {
					t.Errorf("got %+v, want %+v", got, want)
				}
				offered := slices.ContainsFunc(frame.Hints(), func(h sdk.KeyHint) bool { return h.Key == key })
				if offered != (want != nil) {
					t.Errorf("hint offered = %t, want %t", offered, want != nil)
				}
			})
		}
	}
}

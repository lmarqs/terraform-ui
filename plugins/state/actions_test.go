package state

import (
	"context"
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

func TestStatePalette_GivenPins_ShouldConfirmExactlyWhatDeletePasses(t *testing.T) {
	resources := []sdk.Resource{{Address: "aws_instance.web[0]"}, {Address: "aws_instance.web[1]"}, {Address: "aws_instance.db"}}
	for _, tc := range []struct {
		name   string
		pins   sdk.Pins
		prompt string
		passed []string
	}{
		{
			"pin without its instance key", sdk.Pins{"aws_instance.web"},
			"Remove 2 resources from state?",
			[]string{"aws_instance.web[0]", "aws_instance.web[1]"},
		},
		{"one resource", sdk.Pins{"aws_instance.db"}, "Remove aws_instance.db from state?", []string{"aws_instance.db"}},
		{
			"unlisted instance", sdk.Pins{"aws_instance.gone[0]", "aws_instance.db"},
			"Remove 2 resources from state?",
			[]string{"aws_instance.db", "aws_instance.gone[0]"},
		},
		{
			"unlisted whole resource", sdk.Pins{"aws_instance.gone", "aws_instance.db"},
			"Not removed, matches no listed resource: aws_instance.gone\nRemove aws_instance.db from state?",
			[]string{"aws_instance.db"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var passed []string
			svc := &sdktest.MockService{StateRmFn: func(_ context.Context, address string) error {
				passed = append(passed, address)
				return nil
			}}
			p, h := newTrackingPlugin(svc, resources)
			h.Ctx.Pins = tc.pins
			p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})

			req := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})().(sdk.RequestInputMsg)
			lines := tc.passed
			if len(lines) == 1 {
				lines = nil
			}
			assertQuestion(t, req.Request, tc.prompt, lines...)
			firstResult(req.Request.Callback("y"))

			if !slices.Equal(passed, tc.passed) {
				t.Errorf("passed to state rm = %q, want %q", passed, tc.passed)
			}
		})
	}
}

func TestStatePalette_GivenAnUnlistedInstanceOfAPinnedResource_ShouldLeaveItOut(t *testing.T) {
	p, h := newTrackingPlugin(&sdktest.MockService{}, []sdk.Resource{{Address: "aws_x.web"}, {Address: "aws_x.web[0]"}})
	h.Ctx.Pins = sdk.Pins{"aws_x.web", "aws_x.web[7]"}

	req := pressBatch(p, 'd').(sdk.RequestInputMsg)

	assertQuestion(t, req.Request, "Remove 2 resources from state?", "aws_x.web", "aws_x.web[0]")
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

func TestStatePalette_GivenOnlyAnUnlistedWholeResource_ShouldRemoveNothingAndSaySo(t *testing.T) {
	p, h := newTrackingPlugin(&sdktest.MockService{}, []sdk.Resource{{Address: "aws_instance.db"}})
	h.Ctx.Pins = sdk.Pins{"aws_instance.gone"}
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})

	msg := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})()

	want := sdk.ActionRefusedMsg{Reason: "Nothing removed: aws_instance.gone matches no listed resource"}
	if msg != want {
		t.Errorf("delete answered %#v, want %#v", msg, want)
	}
}

func TestRemovesOneAtMost(t *testing.T) {
	for address, want := range map[string]bool{
		"aws_instance.web[0]":                 true,
		`aws_instance.web["a b#/]"]`:          true,
		`aws_instance.web["say \"hi\""]`:      true,
		"data.aws_ami.x[1]":                   true,
		`module.a["k"].module.b.aws_x.web[2]`: true,
		"aws_instance.web":                    false,
		"aws_instance . web[0]":               false,
		"aws_instance.web #[0]":               false,
		"aws_instance.web//[0]":               false,
		"aws_instance.web/**/[0]":             false,
		"module.app[0]":                       false,
		"module.a.module.b[0]":                false,
		`module.app["k"].aws_instance.web`:    false,
	} {
		if got := removesOneAtMost(address); got != want {
			t.Errorf("removesOneAtMost(%q) = %v, want %v", address, got, want)
		}
	}
}

func TestRequestMove_GivenPinnedTargets_WhenThePinsChange_ShouldCloseTheConfirmation(t *testing.T) {
	p, h := newTrackingPlugin(&sdktest.MockService{}, nil)
	h.Ctx.Pins = sdk.Pins{"aws_instance.web"}
	prompt := p.requestMove("aws_instance.web", true)().(sdk.RequestInputMsg)
	confirm := prompt.Request.Callback("aws_instance.new")().(sdk.RequestInputMsg).Request

	h.Ctx = h.Ctx.WithPins(nil)

	if closed := confirm.Closed(); closed != "the pinned resources are different now" {
		t.Errorf("closed = %q, want the changed pins", closed)
	}
}

func TestRequestDelete_GivenAnAddressWithInstances_ShouldListItAheadOfEach(t *testing.T) {
	const web = "aws_x.web"
	p, _ := newTrackingPlugin(&sdktest.MockService{}, []sdk.Resource{{Address: web + "[0]"}, {Address: web}, {Address: web + "2[0]"}})

	req := p.requestDelete(web)().(sdk.RequestInputMsg).Request

	assertQuestion(t, req, "Remove 2 resources from state?", web, web+"[0]")
}

func TestStatePaletteDelete_GivenAnInstanceAnEarlierAddressRemoves_ShouldPassTheAddressOnly(t *testing.T) {
	svc := &sdktest.MockService{}
	p, h := newTrackingPlugin(svc, []sdk.Resource{{Address: "aws_x.web"}, {Address: "aws_x.web[0]"}, {Address: "aws_x.db"}})
	h.Ctx.Pins = sdk.Pins{"aws_x.web", "aws_x.db"}

	result := firstResult(pressBatch(p, 'd').(sdk.RequestInputMsg).Request.Callback("y"))

	if done, ok := result.(stateChangedMsg); !ok || done.err != nil || done.change != "Removing 3 resources from state" {
		t.Errorf("result = %+v, want 3 resources deleted", result)
	}
	if want := []string{"aws_x.web", "aws_x.db"}; !slices.Equal(svc.StateRmCalls, want) {
		t.Errorf("passed to terraform = %q, want %q", svc.StateRmCalls, want)
	}
}

func TestStatePaletteMove_GivenASinglePin_ShouldAskOnlyWhenItSelectsAListedResource(t *testing.T) {
	for _, tc := range []struct {
		name    string
		listed  string
		pin     string
		refusal string
		source  string
	}{
		{
			"unlisted resource", "aws_instance.db", "aws_instance.gone",
			"Nothing moved: aws_instance.gone matches no listed resource", "",
		},
		{
			"unlisted instance", "aws_instance.db", "aws_instance.gone[0]",
			"Nothing moved: aws_instance.gone[0] matches no listed resource", "",
		},
		{"pin without its instance key", "aws_instance.web[0]", "aws_instance.web", "", "aws_instance.web[0]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, h := newTrackingPlugin(&sdktest.MockService{}, []sdk.Resource{{Address: tc.listed}})
			h.Ctx.Pins = sdk.Pins{tc.pin}

			var refusal, source string
			switch msg := pressBatch(p, 'm').(type) {
			case sdk.ActionRefusedMsg:
				refusal = msg.Reason
			case sdk.RequestInputMsg:
				if msg.Request.Prompt == "Move to:" {
					source = msg.Request.Default
				}
			}

			if refusal != tc.refusal || source != tc.source {
				t.Errorf("refusal = %q, source = %q; want %q and %q", refusal, source, tc.refusal, tc.source)
			}
		})
	}
}

func newTestPlugin(resources []sdk.Resource) *Plugin {
	p, _ := newTrackingPlugin(&sdktest.MockService{}, resources)
	return p
}

func TestRequestMove_ShouldAskForTheDestinationAndMoveOnlyAfterAYes(t *testing.T) {
	svc := &sdktest.MockService{}
	p, _ := newTrackingPlugin(svc, nil)
	request := p.requestMove("aws_instance.web", false)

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

func TestActionTargets_GivenNoPins_ShouldBeTheCursorsResource(t *testing.T) {
	if targets, _ := newTestPlugin([]sdk.Resource{{Address: "a"}, {Address: "b"}}).actionTargets(); !slices.Equal(targets, []string{"a"}) {
		t.Errorf("targets = %q, want the first row", targets)
	}
	if targets, _ := newTestPlugin(nil).actionTargets(); targets != nil {
		t.Errorf("targets of an empty list = %q, want none", targets)
	}
}

// asked is the question msg puts to the user, or msg itself.
func asked(msg tea.Msg) any {
	if input, ok := msg.(sdk.RequestInputMsg); ok {
		return input.Request.Prompt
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

func TestImport_GivenAPinnedRow_ShouldSayWhetherTheAddressCameFromThePins(t *testing.T) {
	for keys, fromPins := range map[string]bool{"n": false, "!n": true} {
		p, h := newTrackingPlugin(&sdktest.MockService{}, []sdk.Resource{{Address: "aws_instance.web"}})
		h.Ctx.Pins = sdk.Pins{"aws_instance.web"}

		var cmd tea.Cmd
		for _, key := range keys {
			_, cmd = p.Update(keyMsg(string(key)))
		}

		if want := (sdk.ImportRequestMsg{Address: "aws_instance.web", FromPins: fromPins}); firstResult(cmd) != tea.Msg(want) {
			t.Errorf("%s sends %+v, want %+v", keys, firstResult(cmd), want)
		}
	}
}

func TestPalette_ShouldActOnItsTargets(t *testing.T) {
	one, two := []string{"a.one"}, []string{"a.one", "a.two"}
	for _, tc := range []struct {
		name  string
		pins  sdk.Pins
		batch bool
		want  map[string]any
	}{
		{"cursor", nil, false, map[string]any{"d": "Remove a.one from state? (y/n)"}},
		{"one pin", one, true, map[string]any{
			"d": "Remove a.one from state? (y/n)",
			"m": "Move to:",
			"t": sdk.TaintRequestMsg{Addresses: one, Batch: true},
			"T": sdk.UntaintRequestMsg{Addresses: one, Batch: true},
			"n": sdk.ImportRequestMsg{Address: "a.one", FromPins: true},
			"e": sdk.EditRequestMsg{Addresses: one},
		}},
		{"two pins", two, true, map[string]any{
			"d": "Remove 2 resources from state? (y/n)",
			"m": nil,
			"t": sdk.TaintRequestMsg{Addresses: two, Batch: true},
			"T": sdk.UntaintRequestMsg{Addresses: two, Batch: true},
			"n": nil,
			"e": sdk.EditRequestMsg{Addresses: two},
		}},
	} {
		for key, want := range tc.want {
			t.Run(tc.name+"/"+key, func(t *testing.T) {
				p, h := newTrackingPlugin(&sdktest.MockService{}, []sdk.Resource{{Address: "a.one"}, {Address: "a.two"}})
				h.Ctx.Pins = tc.pins
				frame := p.buildActionFrame("a.one", tc.batch)

				var got any
				if _, cmd := frame.Update(keyMsg(key)); cmd != nil {
					got = asked(cmd())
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

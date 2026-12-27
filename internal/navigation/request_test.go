package navigation_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/logging"
	"github.com/lmarqs/terraform-ui/internal/navigation"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func debugLog(t *testing.T) func() string {
	t.Helper()
	dir := t.TempDir()
	logging.Init(true, "test", "", "", dir)
	t.Cleanup(func() { logging.Init(false, "", "", "", "") })
	return func() string {
		content, err := os.ReadFile(filepath.Join(dir, "session.log"))
		if err != nil {
			t.Fatal(err)
		}
		return string(content)
	}
}

func returns(msg tea.Msg) tea.Cmd { return func() tea.Msg { return msg } }

var (
	leave  = sdk.DeactivateMsg{}
	pin    = sdk.PinToggleRequestMsg{}
	pick   = sdk.ContextSwitchRequestMsg{Chdir: "next"}
	follow = sdk.ContextSwitchRequestMsg{Chdir: "next", Selected: true}
)

// isLate reports whether a request made on the screen comes too late after what happens.
func isLate(t *testing.T, f *fixture, request tea.Msg, happens func()) bool {
	t.Helper()
	msg := f.Tie(returns(request))()
	happens()
	got, inTime := f.Accept(msg)
	if inTime && got != request {
		t.Errorf("Accept = %v, want %v", got, request)
	}
	return !inTime
}

func TestAccept_GivenARequest_WhenSomethingHappensBeforeItArrives_ShouldDropWhatNoLongerApplies(t *testing.T) {
	for _, tc := range []struct {
		name                         string
		happens                      func(*fixture)
		leaveLate, pinLate, pickLate bool
	}{
		{"nothing", func(*fixture) {}, false, false, false},
		{"the user types elsewhere", func(f *fixture) { f.Supersede() }, true, false, false},
		{"another frame opens", func(f *fixture) { f.picker.stack.Push(&frame{"more"}) }, true, false, true},
		{"another view opens", func(f *fixture) { f.Open(f.picker2) }, true, false, true},
		{"the same view opens again", func(f *fixture) { f.Open(f.picker) }, true, false, false},
		{"a step covers it", func(f *fixture) { f.Step(f.result) }, true, false, true},
		{"a step covers it and ends", func(f *fixture) { f.Step(f.result); f.Deactivate() }, true, false, false},
		{"the view ends", func(f *fixture) { f.Deactivate() }, true, false, true},
		{"its last frame closes", func(f *fixture) { f.LastFrameClosed() }, true, false, true},
		{"another view starts", func(f *fixture) { f.Start(f.menu) }, true, false, true},
		{"the user goes home", func(f *fixture) { f.GoHome() }, true, true, true},
		{"the user goes home and comes back", func(f *fixture) { f.GoHome(); f.Open(f.picker) }, true, true, false},
		{"the Context switches", func(f *fixture) { f.ContextSwitched() }, true, true, false},
	} {
		for request, want := range map[string]struct {
			msg  tea.Msg
			late bool
		}{
			"leave":                 {leave, tc.leaveLate},
			"pick":                  {pick, tc.pickLate},
			"follow the workspace":  {follow, false},
			"the App's own request": {pinned{}, tc.leaveLate},
		} {
			t.Run(tc.name+"/"+request, func(t *testing.T) {
				f := newFixture("")
				f.path(f.menu, f.picker)

				if late := isLate(t, f, want.msg, func() { tc.happens(f) }); late != want.late {
					t.Errorf("late = %t, want %t", late, want.late)
				}
			})
		}
		t.Run(tc.name+"/pin", func(t *testing.T) {
			f := newFixture("")
			f.path(f.menu, f.picker)
			msg := f.Tie(returns(pin))()
			tc.happens(f)

			got, inTime := f.Accept(msg)

			if _, ok := got.(sdk.PinToggleRequestMsg); inTime == tc.pinLate || inTime && !ok {
				t.Errorf("Accept = %T, %t, want in time = %t", got, inTime, !tc.pinLate)
			}
		})
	}
}

func TestAccept_GivenAPin_WhenTheReturnPathEndsAtHome_ShouldDropIt(t *testing.T) {
	for name, tc := range map[string]struct {
		below []sdk.Plugin
		exit  func(*fixture)
		late  bool
	}{
		"deactivate at the bottom":       {nil, func(f *fixture) { f.Deactivate() }, true},
		"last frame at the bottom":       {nil, func(f *fixture) { f.LastFrameClosed() }, true},
		"back to the home it began on":   {[]sdk.Plugin{nil}, func(f *fixture) { f.Deactivate() }, false},
		"picker done with nothing below": {nil, func(f *fixture) { f.PickerDone("picker") }, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture("")
			f.path(append(tc.below, f.picker)...)
			msg := f.Tie(returns(pin))()

			tc.exit(f)

			if _, inTime := f.Accept(msg); inTime == tc.late {
				t.Errorf("in time = %t, want %t", inTime, !tc.late)
			}
		})
	}
}

func TestAccept_GivenAPickWithoutAPicker_WhenTheUserMovesOn_ShouldStillSwitch(t *testing.T) {
	for name, view := range map[string]func(*fixture) sdk.Plugin{
		"home":             func(*fixture) sdk.Plugin { return nil },
		"view without one": func(f *fixture) sdk.Plugin { return f.silent },
		"no frame open":    func(f *fixture) sdk.Plugin { f.picker.stack.Reset(); return f.picker },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture("")
			f.path(view(f))

			if isLate(t, f, pick, func() { f.Open(f.menu) }) {
				t.Error("the lone member's switch was dropped")
			}
		})
	}
}

func TestTie_GivenEachRequest_ShouldTieItAndLeaveResultsAlone(t *testing.T) {
	for _, tc := range []struct {
		msg  tea.Msg
		tied bool
	}{
		{pick, true},
		{sdk.DeactivateMsg{}, true},
		{sdk.NavigateMsg{PluginID: "menu"}, true},
		{sdk.UntaintRequestMsg{}, true},
		{sdk.TaintRequestMsg{}, true},
		{sdk.ImportRequestMsg{}, true},
		{sdk.EditRequestMsg{}, true},
		{sdk.RequestInputMsg{}, true},
		{sdk.ActionRefusedMsg{}, true},
		{pin, true},
		{pinned{}, true},
		{follow, false},
		{sdk.PlanInvalidatedEvent{}, false},
		{tea.WindowSizeMsg{Width: 80}, false},
	} {
		f := newFixture("")
		f.path(f.menu)
		msg := f.Tie(returns(tc.msg))()
		f.GoHome()

		if _, inTime := f.Accept(msg); inTime == tc.tied {
			t.Errorf("%T: in time after the user left = %t, want %t", tc.msg, inTime, !tc.tied)
		}
	}
}

func TestTie_GivenABatch_ShouldTieEachRequestToTheScreenOfTheKey(t *testing.T) {
	f := newFixture("")
	f.path(f.menu)
	cmd := f.Tie(tea.Batch(returns(leave), tea.Batch(returns(leave), returns(tea.WindowSizeMsg{Width: 80}))))
	f.Open(f.picker)

	batch := cmd().(tea.BatchMsg)
	inner := batch[1]().(tea.BatchMsg)

	for name, msg := range map[string]tea.Msg{"first": batch[0](), "nested": inner[0]()} {
		if _, inTime := f.Accept(msg); inTime {
			t.Errorf("the %s request acts on another view", name)
		}
	}
	if got, inTime := f.Accept(inner[1]()); !inTime || got != (tea.WindowSizeMsg{Width: 80}) {
		t.Errorf("Accept = %v, %t, want the size unchanged", got, inTime)
	}
}

func TestTie_GivenNoCommand_ShouldReturnNone(t *testing.T) {
	if newFixture("").Tie(nil) != nil {
		t.Error("Tie(nil) returned a command")
	}
}

func TestUserRequest_GivenATiedOrBareMessage_ShouldReturnWhatItCarries(t *testing.T) {
	f := newFixture("")
	carrier := f.Tie(returns(leave))()
	if _, bare := carrier.(sdk.DeactivateMsg); bare {
		t.Fatal("setup: the request is not tied")
	}
	if got := navigation.UserRequest(carrier); got != leave {
		t.Errorf("UserRequest = %T, want sdk.DeactivateMsg", got)
	}
	size := tea.WindowSizeMsg{Width: 80}
	if got := navigation.UserRequest(size); got != size {
		t.Errorf("UserRequest = %T, want it unchanged", got)
	}
}

func TestLog_GivenEachChangeOfView_ShouldNameTheViews(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*fixture)
		want   []string
	}{
		"open":              {func(f *fixture) { f.Open(f.menu) }, []string{`"plugin.activate","id":"menu"`, `"from":"picker","to":"menu"`}},
		"start":             {func(f *fixture) { f.Start(f.menu) }, []string{`"from":"picker","to":"menu"`}},
		"step":              {func(f *fixture) { f.Step(f.result) }, []string{`"from":"picker","to":"result"`}},
		"deactivate":        {func(f *fixture) { f.Deactivate() }, []string{`"from":"picker","to":"home"`}},
		"last frame closed": {func(f *fixture) { f.LastFrameClosed() }, []string{`"from":"picker","to":"home"`}},
		"picker done":       {func(f *fixture) { f.PickerDone("picker") }, []string{`"from":"picker","to":"home"`}},
		"go home":           {func(f *fixture) { f.GoHome() }, []string{`"from":"picker","to":"home"`}},
		"from home":         {func(f *fixture) { f.GoHome(); f.Open(f.menu) }, []string{`"from":"home","to":"menu"`}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture("")
			f.path(f.picker)
			log := debugLog(t)

			tc.change(f)

			for _, want := range append(tc.want, `"view.transition"`) {
				if !strings.Contains(log(), want) {
					t.Errorf("want %s in:\n%s", want, log())
				}
			}
		})
	}
}

func TestLog_GivenALateRequest_ShouldNameItsViewAndType(t *testing.T) {
	f := newFixture("")
	f.path(f.picker)
	log := debugLog(t)

	if !isLate(t, f, leave, f.Supersede) {
		t.Fatal("setup: the request is in time")
	}

	if want := `"view.request.late","from":"picker","type":"sdk.DeactivateMsg"`; !strings.Contains(log(), want) {
		t.Errorf("want %s in:\n%s", want, log())
	}
}

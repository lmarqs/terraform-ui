package navigation_test

import (
	"slices"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/navigation"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

type frame struct{ name string }

func (f *frame) ID() string                          { return f.name }
func (f *frame) Update(tea.Msg) (sdk.Frame, tea.Cmd) { return f, nil }
func (f *frame) View(int, int) string                { return "" }
func (f *frame) Hints() []sdk.KeyHint                { return nil }

// plain is a view that reports nothing about itself.
type plain struct{ id string }

func (p *plain) ID() string                             { return p.id }
func (p *plain) Name() string                           { return p.id }
func (p *plain) Description() string                    { return "" }
func (p *plain) Init(*sdk.PluginDeps) tea.Cmd           { return nil }
func (p *plain) View(int, int) string                   { return "" }
func (p *plain) Configure(map[string]interface{}) error { return nil }
func (p *plain) Ready() bool                            { return true }
func (p *plain) Update(tea.Msg) (sdk.Plugin, tea.Cmd)   { return p, nil }

// view has a status and frames, details open above its root frame.
type view struct {
	plain
	status sdk.Status
	busy   bool
	stack  *sdk.Stack
}

func (v *view) Status() sdk.Status { return v.status }
func (v *view) Busy() bool         { return v.busy }
func (v *view) Stack() *sdk.Stack  { return v.stack }

type resultView struct {
	view
	failed bool
}

func (v *resultView) ResultFailed() bool { return v.failed }

type reopenView struct{ view }

func (v *reopenView) Reopen() tea.Cmd { return nil }

func newView(id string) view {
	stack := sdk.NewStack()
	stack.Push(&frame{"root"})
	stack.Push(&frame{"details"})
	return view{plain: plain{id}, status: sdk.StatusDone, stack: stack}
}

// fixture has two menu views that replace, one of which reopens itself, two that switch,
// two that push, a hidden one with a result screen and one that reports nothing.
type fixture struct {
	*navigation.Navigation
	menu, analysis, analysis2, picker, picker2 *view
	reopener                                   *reopenView
	result                                     *resultView
	silent                                     *plain
	cancelled                                  []string
}

type pinned struct{}

func newFixture(verb string) *fixture {
	v := func(id string) *view { p := newView(id); return &p }
	f := &fixture{
		menu: v("menu"), analysis: v("analysis"), analysis2: v("analysis2"), picker: v("picker"), picker2: v("picker2"),
		reopener: &reopenView{newView("reopener")}, result: &resultView{view: newView("result")}, silent: &plain{"silent"},
	}
	registry := plugin.NewRegistry()
	for _, r := range []struct {
		view sdk.Plugin
		meta plugin.PluginMeta
	}{
		{f.menu, plugin.PluginMeta{MenuVisible: true}},
		{f.reopener, plugin.PluginMeta{MenuVisible: true}},
		{f.silent, plugin.PluginMeta{MenuVisible: true}},
		{f.analysis, plugin.PluginMeta{MenuVisible: true, Nav: plugin.NavSwitch}},
		{f.analysis2, plugin.PluginMeta{MenuVisible: true, Nav: plugin.NavSwitch}},
		{f.picker, plugin.PluginMeta{MenuVisible: true, Nav: plugin.NavPush}},
		{f.picker2, plugin.PluginMeta{Nav: plugin.NavPush}},
		{f.result, plugin.PluginMeta{}},
	} {
		registry.RegisterFactory(r.view.ID(), func(sdk.Service) sdk.Plugin { return r.view }, r.meta)
	}
	registry.Build(nil, nil)
	f.Navigation = navigation.New(navigation.Config{
		Registry:  registry,
		Cancel:    func(p sdk.Plugin) { f.cancelled = append(f.cancelled, p.ID()) },
		Verb:      verb,
		IsRequest: func(msg tea.Msg) bool { _, ok := msg.(pinned); return ok },
	})
	return f
}

// path puts views on the screen, the last one active and the others underneath. A nil
// view is Home.
func (f *fixture) path(views ...sdk.Plugin) {
	f.Start(views[0])
	for _, v := range views[1:] {
		f.Step(v)
	}
}

func id(p sdk.Plugin) string {
	if p == nil {
		return "home"
	}
	return p.ID()
}

func (f *fixture) below() []string {
	ids := []string{}
	for _, p := range f.Below() {
		ids = append(ids, id(p))
	}
	return ids
}

func (f *fixture) expect(t *testing.T, active sdk.Plugin, below ...string) {
	t.Helper()
	if f.Active() != active || !slices.Equal(f.below(), below) {
		t.Errorf("active = %s over %v, want %s over %v", id(f.Active()), f.below(), id(active), below)
	}
}

func (f *fixture) expectCancelled(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(f.cancelled, want) {
		t.Errorf("cancelled = %v, want %v", f.cancelled, want)
	}
}

func expectChange(t *testing.T, got, want navigation.Change) {
	t.Helper()
	if got != want {
		t.Errorf("change = %+v, want %+v", got, want)
	}
}

// resumed are the states of a view and how it continues when it stayed as it was.
var resumed = []struct {
	name  string
	set   func(*view)
	entry navigation.Entry
}{
	{"idle", func(v *view) { v.status = sdk.StatusIdle }, navigation.Activate},
	{"loading", func(v *view) { v.status = sdk.StatusLoading }, navigation.Tick},
	{"done", func(*view) {}, navigation.Stay},
	{"failed", func(v *view) { v.status = sdk.StatusError }, navigation.Stay},
	{"no frame left", func(v *view) { v.stack.Reset() }, navigation.Activate},
}

func TestWayBack_GivenEachLeftView_WhenItEnds_ShouldResumeOnlyWhatStayedAsItWas(t *testing.T) {
	left := map[string]struct {
		view     func(*fixture) sdk.Plugin
		asItWas  bool
		noFrames bool // its last frame uncovers a result
	}{
		"switched":         {view: func(f *fixture) sdk.Plugin { return f.analysis }, asItWas: true},
		"pushed":           {view: func(f *fixture) sdk.Plugin { return f.picker }},
		"step":             {view: func(f *fixture) sdk.Plugin { return f.picker2 }},
		"failed result":    {view: func(f *fixture) sdk.Plugin { f.result.failed = true; return f.result }, asItWas: true, noFrames: true},
		"succeeded result": {view: func(f *fixture) sdk.Plugin { return f.result }, noFrames: true},
	}
	exits := map[string]func(*fixture) navigation.Change{
		"deactivate":        func(f *fixture) navigation.Change { return f.Deactivate() },
		"last frame closed": func(f *fixture) navigation.Change { return f.LastFrameClosed() },
		"picker done":       func(f *fixture) navigation.Change { return f.PickerDone(f.Active().ID()) },
	}
	for exitName, exit := range exits {
		for leftName, l := range left {
			if exitName == "last frame closed" && l.noFrames {
				continue
			}
			for _, state := range resumed {
				t.Run(exitName+"/"+leftName+"/"+state.name, func(t *testing.T) {
					f := newFixture("")
					state.set(f.menu)
					f.path(f.menu, l.view(f))

					want := navigation.Change{View: f.menu, Entry: navigation.Activate}
					if l.asItWas {
						want.Entry = state.entry
					}
					expectChange(t, exit(f), want)
					f.expect(t, f.menu)
				})
			}
			t.Run(exitName+"/"+leftName+"/view without a status", func(t *testing.T) {
				f := newFixture("")
				f.path(f.silent, l.view(f))

				want := navigation.Change{View: f.silent, Entry: navigation.Activate}
				if l.asItWas {
					want.Entry = navigation.Stay
				}
				expectChange(t, exit(f), want)
			})
			t.Run(exitName+"/"+leftName+"/home", func(t *testing.T) {
				f := newFixture("")
				f.path(nil, l.view(f))

				expectChange(t, exit(f), navigation.Change{})
				f.expect(t, nil)
			})
		}
	}
}

func TestExit_GivenViewsBelow_WhenTheActiveOneEnds_ShouldLeaveOnlyThatOne(t *testing.T) {
	f := newFixture("")
	f.path(nil, f.menu, f.picker)

	f.Deactivate()

	f.expect(t, f.menu, "home")
}

func TestExit_GivenNothingBelow_WhenTheViewEnds_ShouldEndTheReturnPathAtHome(t *testing.T) {
	for name, exit := range map[string]func(*fixture) navigation.Change{
		"deactivate":        func(f *fixture) navigation.Change { return f.Deactivate() },
		"last frame closed": func(f *fixture) navigation.Change { return f.LastFrameClosed() },
		"go home":           func(f *fixture) navigation.Change { return f.GoHome() },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture("")
			f.path(f.menu)

			expectChange(t, exit(f), navigation.Change{})
			f.expect(t, nil)
		})
	}
}

func TestExit_GivenABusyOrIdleView_WhenItIsLeft_ShouldCancelABusyOneOnlyIfItAskedToEnd(t *testing.T) {
	for name, tc := range map[string]struct {
		exit     func(*fixture)
		whenIdle []string
		whenBusy []string
	}{
		"deactivate":        {func(f *fixture) { f.Deactivate() }, []string{"picker"}, []string{"picker"}},
		"last frame closed": {func(f *fixture) { f.LastFrameClosed() }, []string{"picker"}, nil},
		"go home":           {func(f *fixture) { f.GoHome() }, []string{"picker", "menu"}, []string{"menu"}},
		"picker done":       {func(f *fixture) { f.PickerDone("picker") }, nil, nil},
	} {
		for _, busy := range []bool{false, true} {
			t.Run(name, func(t *testing.T) {
				f := newFixture("")
				f.path(f.menu, f.picker)
				f.picker.busy = busy

				tc.exit(f)

				want := tc.whenIdle
				if busy {
					want = tc.whenBusy
				}
				f.expectCancelled(t, want...)
			})
		}
	}
}

func TestGoHome_GivenCoveredViews_ShouldCloseEachToItsRootFrame(t *testing.T) {
	f := newFixture("")
	f.path(nil, f.silent, f.menu, f.analysis)

	f.GoHome()

	f.expectCancelled(t, "analysis", "silent", "menu")
	if f.menu.stack.Depth() != 1 || f.analysis.stack.Depth() != 2 {
		t.Errorf("frames of the covered and the left view = %d, %d, want 1, 2", f.menu.stack.Depth(), f.analysis.stack.Depth())
	}
}

func TestGoHome_GivenTheActiveViewInItsOwnPath_ShouldNotCloseIt(t *testing.T) {
	f := newFixture("")
	f.path(f.menu, f.menu)
	f.menu.busy = true

	f.GoHome()

	f.expectCancelled(t)
	if f.menu.stack.Depth() != 2 {
		t.Errorf("frames = %d, want 2", f.menu.stack.Depth())
	}
}

func TestStandalone_GivenAnExit_ShouldQuitWhenTheVerbEndsOrNothingIsLeft(t *testing.T) {
	deactivate := func(f *fixture) navigation.Change { return f.Deactivate() }
	lastFrame := func(f *fixture) navigation.Change { return f.LastFrameClosed() }
	for name, tc := range map[string]struct {
		verb  string
		path  func(*fixture) []sdk.Plugin
		exit  func(*fixture) navigation.Change
		quits bool
	}{
		"the verb over its entry ends":         {"result", func(f *fixture) []sdk.Plugin { return []sdk.Plugin{f.menu, f.result} }, deactivate, true},
		"the entry ends":                       {"result", func(f *fixture) []sdk.Plugin { return []sdk.Plugin{f.menu} }, deactivate, true},
		"a step over the verb ends":            {"menu", func(f *fixture) []sdk.Plugin { return []sdk.Plugin{f.menu, f.picker} }, deactivate, false},
		"the verb's last frame closes":         {"menu", func(f *fixture) []sdk.Plugin { return []sdk.Plugin{f.menu} }, lastFrame, true},
		"the last frame of a step closes":      {"menu", func(f *fixture) []sdk.Plugin { return []sdk.Plugin{f.menu, f.picker} }, lastFrame, false},
		"the verb's last frame over its entry": {"picker", func(f *fixture) []sdk.Plugin { return []sdk.Plugin{f.menu, f.picker} }, lastFrame, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(tc.verb)
			f.path(tc.path(f)...)
			active, below := f.Active(), f.below()

			change := tc.exit(f)

			if change.Quits != tc.quits {
				t.Fatalf("change = %+v, want Quits = %t", change, tc.quits)
			}
			if tc.quits {
				expectChange(t, change, navigation.Change{View: active, Quits: true})
				f.expect(t, active, below...)
			} else {
				f.expect(t, f.menu)
			}
		})
	}
}

func TestStandalone_GivenTheVerbEnds_ShouldCancelIt(t *testing.T) {
	f := newFixture("result")
	f.path(f.menu, f.result)
	f.result.busy = true

	f.Deactivate()

	f.expectCancelled(t, "result")
}

func TestLastFrameClosed_GivenAResultScreen_ShouldStayOnIt(t *testing.T) {
	for _, verb := range []string{"", "result"} {
		for _, failed := range []bool{false, true} {
			f := newFixture(verb)
			f.path(f.menu, f.result)
			f.result.failed = failed

			expectChange(t, f.LastFrameClosed(), navigation.Change{View: f.result})
			f.expect(t, f.result, "menu")
			f.expectCancelled(t)
		}
	}
}

func TestDeactivate_GivenHome_ShouldChangeNothing(t *testing.T) {
	f := newFixture("")

	expectChange(t, f.Deactivate(), navigation.Change{})
	f.expectCancelled(t)
}

func TestPickerDone_GivenThePickerIsNotActive_ShouldLoadOnlyAPushedViewThatWasReset(t *testing.T) {
	for _, state := range resumed {
		t.Run("another pushed view/"+state.name, func(t *testing.T) {
			f := newFixture("")
			state.set(f.picker2)
			f.path(f.menu, f.picker2)

			expectChange(t, f.PickerDone("picker"), navigation.Change{View: f.picker2, Entry: state.entry})
			f.expect(t, f.picker2, "menu")
		})
	}
	for name, active := range map[string]func(*fixture) sdk.Plugin{
		"home":          func(*fixture) sdk.Plugin { return nil },
		"replaced view": func(f *fixture) sdk.Plugin { return f.menu },
		"analysis view": func(f *fixture) sdk.Plugin { return f.analysis },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture("")
			f.menu.status, f.analysis.status = sdk.StatusIdle, sdk.StatusIdle
			view := active(f)
			f.path(view)

			expectChange(t, f.PickerDone("picker"), navigation.Change{})
			f.expect(t, view)
		})
	}
}

func TestPickerDone_GivenThePickerIsBelowAPushedView_ShouldDropItFromTheReturnPath(t *testing.T) {
	f := newFixture("")
	f.path(f.menu, f.picker, f.picker2)

	f.PickerDone("picker")

	f.expect(t, f.picker2, "menu")

	t.Run("analysis view over the pushed view", func(t *testing.T) {
		f := newFixture("")
		f.path(f.menu, f.picker, f.picker2, f.analysis)

		expectChange(t, f.PickerDone("picker"), navigation.Change{})

		f.expect(t, f.analysis, "menu", "picker2")
	})
}

func TestPickerDone_GivenNothingBelowThePicker_ShouldShowHome(t *testing.T) {
	f := newFixture("")
	f.path(f.picker)

	expectChange(t, f.PickerDone("picker"), navigation.Change{})
	f.expect(t, nil)
}

func TestPickerRefused_GivenAPickerWithoutAList_ShouldShowTheViewBelowWithoutActivatingIt(t *testing.T) {
	for _, state := range resumed {
		t.Run(state.name, func(t *testing.T) {
			f := newFixture("")
			f.picker.stack.Reset()
			state.set(f.menu)
			f.path(nil, f.menu, f.picker)

			got := f.PickerRefused("picker")

			if state.entry == navigation.Activate {
				expectChange(t, got, navigation.Change{})
				f.expect(t, nil)
				return
			}
			expectChange(t, got, navigation.Change{View: f.menu, Entry: state.entry})
			f.expect(t, f.menu, "home")
			f.expectCancelled(t)
		})
	}
	t.Run("view without a status", func(t *testing.T) {
		f := newFixture("")
		f.picker.stack.Reset()
		f.path(f.silent, f.picker)

		expectChange(t, f.PickerRefused("picker"), navigation.Change{View: f.silent})
		f.expect(t, f.silent)
	})
	t.Run("home", func(t *testing.T) {
		f := newFixture("")
		f.picker.stack.Reset()
		f.path(nil, f.picker)

		expectChange(t, f.PickerRefused("picker"), navigation.Change{})
		f.expect(t, nil)
	})
	t.Run("nothing below", func(t *testing.T) {
		f := newFixture("")
		f.picker.stack.Reset()
		f.path(f.picker)

		expectChange(t, f.PickerRefused("picker"), navigation.Change{})
		f.expect(t, nil)
	})
}

func TestPickerRefused_GivenAListOrAnotherView_ShouldStay(t *testing.T) {
	for name, active := range map[string]func(*fixture) sdk.Plugin{
		"picker with its list": func(f *fixture) sdk.Plugin { return f.picker },
		"another picker":       func(f *fixture) sdk.Plugin { f.picker2.stack.Reset(); return f.picker2 },
		"view without frames":  func(f *fixture) sdk.Plugin { return f.silent },
		"home":                 func(*fixture) sdk.Plugin { return nil },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture("")
			view := active(f)
			f.path(f.menu, view)

			expectChange(t, f.PickerRefused("picker"), navigation.Change{})
			f.expect(t, view, "menu")
			f.expectCancelled(t)
		})
	}
}

func TestOpen_GivenEachViewAndBehavior_ShouldLeaveWhatItReplacesAndKeepWhatItCovers(t *testing.T) {
	for name, tc := range map[string]struct {
		path      func(*fixture) []sdk.Plugin
		open      func(*fixture) sdk.Plugin
		below     []string
		cancelled []string
	}{
		"replace from home":                 {func(*fixture) []sdk.Plugin { return []sdk.Plugin{nil} }, func(f *fixture) sdk.Plugin { return f.menu }, nil, nil},
		"push from home":                    {func(*fixture) []sdk.Plugin { return []sdk.Plugin{nil} }, func(f *fixture) sdk.Plugin { return f.picker }, []string{"home"}, nil},
		"switch from home":                  {func(*fixture) []sdk.Plugin { return []sdk.Plugin{nil} }, func(f *fixture) sdk.Plugin { return f.analysis }, nil, nil},
		"replace drops the path":            {func(f *fixture) []sdk.Plugin { return []sdk.Plugin{f.silent, f.picker} }, func(f *fixture) sdk.Plugin { return f.menu }, nil, []string{"picker", "silent"}},
		"replace by itself":                 {func(f *fixture) []sdk.Plugin { return []sdk.Plugin{f.menu} }, func(f *fixture) sdk.Plugin { return f.menu }, nil, []string{"menu"}},
		"push keeps the path":               {func(f *fixture) []sdk.Plugin { return []sdk.Plugin{f.menu, f.picker} }, func(f *fixture) sdk.Plugin { return f.picker2 }, []string{"menu", "picker"}, []string{"picker"}},
		"push by itself leaves nothing":     {func(f *fixture) []sdk.Plugin { return []sdk.Plugin{f.menu, f.picker} }, func(f *fixture) sdk.Plugin { return f.picker }, []string{"menu"}, nil},
		"switch covers a menu view":         {func(f *fixture) []sdk.Plugin { return []sdk.Plugin{f.menu} }, func(f *fixture) sdk.Plugin { return f.analysis }, []string{"menu"}, nil},
		"switch covers a pushed menu view":  {func(f *fixture) []sdk.Plugin { return []sdk.Plugin{f.menu, f.picker} }, func(f *fixture) sdk.Plugin { return f.analysis }, []string{"menu", "picker"}, nil},
		"switch replaces a switched view":   {func(f *fixture) []sdk.Plugin { return []sdk.Plugin{f.menu, f.analysis} }, func(f *fixture) sdk.Plugin { return f.analysis2 }, []string{"menu"}, []string{"analysis"}},
		"switch by itself":                  {func(f *fixture) []sdk.Plugin { return []sdk.Plugin{f.menu, f.analysis} }, func(f *fixture) sdk.Plugin { return f.analysis }, []string{"menu"}, []string{"analysis"}},
		"switch from a step drops the path": {func(f *fixture) []sdk.Plugin { return []sdk.Plugin{f.menu, f.result} }, func(f *fixture) sdk.Plugin { return f.analysis }, nil, []string{"result", "menu"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture("")
			f.path(tc.path(f)...)
			target := tc.open(f)

			expectChange(t, f.Open(target), navigation.Change{View: target, Entry: navigation.Activate})

			f.expect(t, target, tc.below...)
			f.expectCancelled(t, tc.cancelled...)
		})
	}
}

func TestOpen_GivenAViewThatIsReplacedOrOnlyLeft_ShouldCloseOnlyTheReplacedOne(t *testing.T) {
	f := newFixture("")
	f.path(f.menu, f.picker)
	f.Open(f.picker2)
	if f.picker.stack.Depth() != 2 {
		t.Errorf("frames under a pushed view = %d, want 2", f.picker.stack.Depth())
	}

	f.Open(f.reopener)

	if f.menu.stack.Depth() != 1 || f.picker.stack.Depth() != 1 || f.picker2.stack.Depth() != 1 {
		t.Errorf("frames after a replacement = %d, %d, %d, want only the root ones",
			f.menu.stack.Depth(), f.picker.stack.Depth(), f.picker2.stack.Depth())
	}
}

func TestOpen_GivenAViewInTheReturnPath_ShouldReturnToItAndCloseTheOnesAbove(t *testing.T) {
	f := newFixture("")
	f.path(nil, f.menu, f.analysis, f.picker)

	f.Open(f.menu)

	f.expect(t, f.menu, "home")
	f.expectCancelled(t, "analysis", "picker")
	if f.analysis.stack.Depth() != 1 || f.picker.stack.Depth() != 1 || f.menu.stack.Depth() != 2 {
		t.Errorf("frames = %d, %d, %d, want the views above closed and the one returned to as it was",
			f.analysis.stack.Depth(), f.picker.stack.Depth(), f.menu.stack.Depth())
	}
}

func TestOpen_GivenAViewInTheReturnPath_ShouldRunAgainWhatTheUserAskedFor(t *testing.T) {
	for _, state := range resumed {
		want := state.entry
		if state.name == "failed" {
			want = navigation.Activate
		}
		for name, tc := range map[string]struct {
			above func(*fixture) sdk.Plugin
			want  navigation.Entry
		}{
			"analysis view":    {func(f *fixture) sdk.Plugin { return f.analysis }, want},
			"failed result":    {func(f *fixture) sdk.Plugin { f.result.failed = true; return f.result }, want},
			"succeeded result": {func(f *fixture) sdk.Plugin { return f.result }, navigation.Activate},
			"picker":           {func(f *fixture) sdk.Plugin { return f.picker }, navigation.Activate},
		} {
			t.Run(state.name+" under "+name, func(t *testing.T) {
				f := newFixture("")
				state.set(f.menu)
				f.path(f.menu, tc.above(f), f.picker2)

				expectChange(t, f.Open(f.menu), navigation.Change{View: f.menu, Entry: tc.want})
			})
		}
	}
}

func TestOpen_GivenAReopenerInTheReturnPath_ShouldLetItDecideOnlyIfItStayedAsItWas(t *testing.T) {
	for _, status := range []sdk.Status{sdk.StatusIdle, sdk.StatusLoading, sdk.StatusDone, sdk.StatusError} {
		f := newFixture("")
		f.reopener.status = status
		f.path(f.reopener, f.analysis)
		expectChange(t, f.Open(f.reopener), navigation.Change{View: f.reopener, Entry: navigation.Reopen})

		f.path(f.reopener, f.picker)
		expectChange(t, f.Open(f.reopener), navigation.Change{View: f.reopener, Entry: navigation.Activate})
	}
}

// cancelling can turn a failure into something else, as a cancelled load does.
func TestOpen_GivenCancellingChangesAResult_ShouldDecideOnWhatWasOnTheScreen(t *testing.T) {
	f := newFixture("")
	f.result.failed = true
	registry := plugin.NewRegistry()
	n := navigation.New(navigation.Config{Registry: registry, Cancel: func(sdk.Plugin) { f.result.failed = false }})
	n.Start(f.menu)
	n.Step(f.result)

	expectChange(t, n.Open(f.menu), navigation.Change{View: f.menu, Entry: navigation.Stay})
}

func TestStep_GivenAView_ShouldCoverItWithoutCancellingIt(t *testing.T) {
	f := newFixture("")
	f.path(f.menu)

	f.Step(f.picker)

	f.expect(t, f.picker, "menu")
	f.expectCancelled(t)
	if f.menu.stack.Depth() != 2 {
		t.Errorf("frames = %d, want 2", f.menu.stack.Depth())
	}
}

func TestStart_GivenViewsOpenedBefore_ShouldLeaveNothingUnderneath(t *testing.T) {
	f := newFixture("menu")
	f.path(nil, f.menu, f.silent, f.picker)

	f.Start(f.menu)

	f.expect(t, f.menu)
	f.expectCancelled(t, "silent")
	if f.menu.stack.Depth() != 2 {
		t.Errorf("frames of the started view = %d, want 2", f.menu.stack.Depth())
	}
}

func TestBelow_GivenACallerThatChangesIt_ShouldKeepTheReturnPath(t *testing.T) {
	f := newFixture("")
	f.path(f.menu, f.picker)

	f.Below()[0] = f.silent

	f.expect(t, f.picker, "menu")
}

func TestLastFrameClosed_GivenAResultScreenThatStillWorks_ShouldLeaveIt(t *testing.T) {
	f := newFixture("")
	f.path(f.menu, f.result)
	f.result.busy = true

	f.LastFrameClosed()

	f.expect(t, f.menu)
}

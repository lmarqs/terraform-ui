package ui

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuioutput "github.com/lmarqs/terraform-ui/plugins/output"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
)

const lockError = `Error: Error acquiring the state lock

Lock Info:
  ID:        3f1c
  Path:      terraform.tfstate
  Operation: OperationTypePlan
  Who:       dev@host
`

func changes(addresses ...string) *sdk.PlanSummary {
	summary := &sdk.PlanSummary{ToCreate: len(addresses)}
	for _, a := range addresses {
		summary.Changes = append(summary.Changes, sdk.PlanChange{Resource: sdk.Resource{Address: a}, Action: sdk.ActionCreate})
	}
	return summary
}

func resources(addresses ...string) []sdk.Resource {
	list := []sdk.Resource{}
	for _, a := range addresses {
		list = append(list, sdk.Resource{Address: a})
	}
	return list
}

// viewCase is one of the views whose keys a filter can take, with a result that
// fills its list.
type viewCase struct {
	id      string
	factory func(terraform.Service) plugin.Plugin
	loaded  tea.Msg
}

var (
	planView = viewCase{"plan", tfuiplan.New, tfuiplan.PlanResultMsg{
		Summary: changes("aws_instance.web", "aws_s3_bucket.data"),
	}}
	stateView = viewCase{"state", tfuistate.New, tfuistate.StateListMsg{
		Resources: resources("aws_instance.web", "aws_s3_bucket.data"),
	}}
	outputView = viewCase{"output", tfuioutput.New, tfuioutput.OutputResultMsg{
		Outputs: map[string]sdk.OutputValue{"url": {Name: "url", Type: "string", Value: "x"}},
	}}
)

// newListApp returns an App on the view's list.
func newListApp(t *testing.T, v viewCase, standalone bool) (*appDriver, filterPlugin) {
	t.Helper()
	app, p := newOpenFilterApp(t, v.id, v.factory, v.loaded, standalone)
	d := &appDriver{app}
	d.send(tea.WindowSizeMsg{Width: 120, Height: 30})
	d.press(tea.KeyEsc)
	return d, p
}

// follow sends the App the message cmd returns.
func (d *appDriver) follow(cmd tea.Cmd) tea.Cmd { return d.send(firstResult(cmd)) }

// typeKeys presses the keys and follows what each returns.
func (d *appDriver) typeKeys(keys string) {
	for _, r := range keys {
		if cmd := d.key(r); cmd != nil {
			d.follow(cmd)
		}
	}
}

func (d *appDriver) pin(addresses ...string) {
	d.send(sdk.PinToggleRequestMsg{Addresses: addresses})
}

var actionsBar = regexp.MustCompile(`^\s*([a-zA-Z!]\s+[a-z-]+\s*)+$`)
var actionChip = regexp.MustCompile(`([a-zA-Z!])\s+([a-z-]+)`)

// hintedKeys returns the keys the screen offers: the hint bar's and the actions
// bar's.
func hintedKeys(a App) []sdk.KeyHint {
	var hints []sdk.KeyHint
	for _, h := range a.pluginHints() {
		if h.Key != "" {
			hints = append(hints, h)
		}
	}
	lines := strings.Split(strings.TrimRight(ansi.Strip(a.activePlugin.View(120, 24)), "\n "), "\n")
	if last := lines[len(lines)-1]; actionsBar.MatchString(last) {
		for _, chip := range actionChip.FindAllStringSubmatch(last, -1) {
			hints = append(hints, sdk.KeyHint{Key: chip[1], Description: chip[2]})
		}
	}
	return hints
}

func keyOf(t *testing.T, hint sdk.KeyHint) tea.KeyMsg {
	t.Helper()
	special := map[string]tea.KeyType{
		"Enter": tea.KeyEnter, "Space": tea.KeySpace, "Esc": tea.KeyEsc,
		"^c": tea.KeyCtrlC, "^p": tea.KeyCtrlP, "^r": tea.KeyCtrlR,
		"^t": tea.KeyCtrlT, "^u": tea.KeyCtrlU, "^w": tea.KeyCtrlW,
	}
	if keyType, ok := special[hint.Key]; ok {
		return tea.KeyMsg{Type: keyType}
	}
	if len(hint.Key) != 1 {
		t.Fatalf("the test cannot press %q", hint.Key)
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(hint.Key)}
}

type hintState struct {
	name string
	open func(d *appDriver)
}

// checkHints presses every key each state offers, on a fresh App each time. A key
// works when it returns a message the App accepts or changes the screen; one that
// lands in the filter as text does not.
func checkHints(t *testing.T, v viewCase, states []hintState) {
	for _, standalone := range []bool{false, true} {
		for _, state := range states {
			t.Run(fmt.Sprintf("%s/standalone=%t", state.name, standalone), func(t *testing.T) {
				open := func() (*appDriver, filterPlugin) {
					d, p := newListApp(t, v, standalone)
					state.open(d)
					d.app.commandError = ""
					return d, p
				}
				d, _ := open()
				for _, hint := range hintedKeys(d.app) {
					d, p := open()
					before, filtering, filter := d.app.View(), p.Filtering(), p.Filter()

					var result tea.Msg
					if cmd := d.send(keyOf(t, hint)); cmd != nil {
						result = firstResult(cmd)
						d.send(result)
					}

					if d.app.activePlugin == nil {
						continue
					}
					if d.app.commandError != "" {
						t.Errorf("%s %s is refused: %s", hint.Key, hint.Description, d.app.commandError)
					}
					if filtering && p.Filter() != filter {
						t.Errorf("%s %s typed into the filter: %q", hint.Key, hint.Description, p.Filter())
					}
					if result == nil && d.app.View() == before {
						t.Errorf("%s %s does nothing", hint.Key, hint.Description)
					}
				}
			})
		}
	}
}

// openTree shows a tree with one module open and one closed, with the cursor on a
// resource: the actions bar stays the same on a module row, where its keys do
// nothing (docs/reference/tui-ux.md, Actions bar rules).
func openTree(modules tea.Msg) func(d *appDriver) {
	return func(d *appDriver) {
		d.send(modules)
		d.press(tea.KeyCtrlT)
		d.press(tea.KeyEnter)
		d.key('j')
	}
}

func TestPlan_GivenAnyState_ShouldHintOnlyWorkingKeys(t *testing.T) {
	inModules := tfuiplan.PlanResultMsg{Summary: changes("module.a.aws_vpc.main", "module.b.aws_vpc.main")}
	failed := tfuiplan.PlanResultMsg{Err: errors.New("plan failed")}
	rerun := func(d *appDriver, result tea.Msg) {
		d.press(tea.KeyCtrlR)
		d.send(frames.StreamDoneMsg{})
		d.send(result)
	}
	checkHints(t, planView, []hintState{
		{"idle", func(d *appDriver) { d.switchContext(d.app.svc) }},
		{"idle under a filter", func(d *appDriver) { d.typeKeys("/w"); d.switchContext(d.app.svc) }},
		{"loading", func(d *appDriver) { d.press(tea.KeyCtrlR) }},
		{"loading behind the log", func(d *appDriver) { d.press(tea.KeyCtrlR); d.key('q') }},
		{"list", func(*appDriver) {}},
		{"list with pins", func(d *appDriver) { d.pin("aws_instance.web") }},
		{"list without a match", func(d *appDriver) { d.typeKeys("/zz"); d.press(tea.KeyEsc) }},
		{"tree", openTree(inModules)},
		{"tree without modules", func(d *appDriver) { d.press(tea.KeyCtrlT) }},
		{"no changes", func(d *appDriver) { d.send(tfuiplan.PlanResultMsg{Summary: changes()}) }},
		{"list after a run", func(d *appDriver) { rerun(d, planView.loaded) }},
		{"no changes after a run", func(d *appDriver) { rerun(d, tfuiplan.PlanResultMsg{Summary: changes()}) }},
		{"log", func(d *appDriver) { rerun(d, planView.loaded); d.key('l') }},
		{"filter", func(d *appDriver) { d.key('/') }},
		{"filter without a match", func(d *appDriver) { d.typeKeys("/zz") }},
		{"filter on a tree", func(d *appDriver) { openTree(inModules)(d); d.key('/'); d.press(tea.KeyEnter) }},
		{"filter on a tree without modules", func(d *appDriver) { d.press(tea.KeyCtrlT); d.key('/') }},
		{"details", func(d *appDriver) { d.press(tea.KeyEnter) }},
		{"palette", func(d *appDriver) { d.pin("aws_instance.web"); d.key('!') }},
		{"error", func(d *appDriver) { d.send(failed) }},
		{"error with pins", func(d *appDriver) { d.pin("aws_instance.web"); d.send(failed) }},
		{"palette over an error", func(d *appDriver) { d.pin("aws_instance.web"); d.send(failed); d.key('!') }},
		{"locked", func(d *appDriver) { d.send(tfuiplan.PlanResultMsg{Err: errors.New(lockError)}) }},
	})
}

func TestState_GivenAnyState_ShouldHintOnlyWorkingKeys(t *testing.T) {
	inModules := tfuistate.StateListMsg{Resources: resources("module.a.aws_vpc.main", "module.b.aws_vpc.main")}
	invalidate := func(d *appDriver) { d.send(sdk.PlanInvalidatedEvent{}) }
	mutate := func(d *appDriver) { d.follow(d.key('d')); d.key('y') }
	checkHints(t, stateView, []hintState{
		{"idle", invalidate},
		{"loading", func(d *appDriver) { d.press(tea.KeyCtrlR) }},
		{"loading under a filter", func(d *appDriver) { d.typeKeys("/w"); invalidate(d) }},
		{"loading details", func(d *appDriver) { d.press(tea.KeyEnter) }},
		{"list", func(*appDriver) {}},
		{"list with pins", func(d *appDriver) { d.pin("aws_instance.web") }},
		{"list without a match", func(d *appDriver) { d.typeKeys("/zz"); d.press(tea.KeyEsc) }},
		{"empty list", func(d *appDriver) { d.send(tfuistate.StateListMsg{}) }},
		{"tree", openTree(inModules)},
		{"tree without modules", func(d *appDriver) { d.press(tea.KeyCtrlT) }},
		{"filter", func(d *appDriver) { d.key('/') }},
		{"filter without a match", func(d *appDriver) { d.typeKeys("/zz") }},
		{"filter on a tree", func(d *appDriver) { openTree(inModules)(d); d.key('/'); d.press(tea.KeyEnter) }},
		{"filter on a tree without modules", func(d *appDriver) { d.press(tea.KeyCtrlT); d.key('/') }},
		{"details", func(d *appDriver) { d.follow(d.press(tea.KeyEnter)) }},
		{"palette", func(d *appDriver) { d.pin("aws_instance.web"); d.key('!') }},
		{"palette for a batch", func(d *appDriver) { d.pin("aws_instance.web", "aws_s3_bucket.data"); d.key('!') }},
		{"mutation", mutate},
		{"mutation with pins", func(d *appDriver) { d.pin("aws_instance.web"); mutate(d) }},
		{"mutation on a tree", func(d *appDriver) { openTree(inModules)(d); mutate(d) }},
		{"mutation under a filter", func(d *appDriver) { d.pin("aws_instance.web"); mutate(d); d.key('/') }},
		{"mutation under details", func(d *appDriver) { d.follow(d.press(tea.KeyEnter)); mutate(d) }},
		{"mutation after an invalidation", func(d *appDriver) { mutate(d); invalidate(d) }},
		{"error", func(d *appDriver) { d.send(tfuistate.StateListMsg{Err: errors.New("state list failed")}) }},
		{"locked", func(d *appDriver) { d.send(tfuistate.StateListMsg{Err: errors.New(lockError)}) }},
	})
}

func TestOutputs_GivenAnyState_ShouldHintOnlyWorkingKeys(t *testing.T) {
	checkHints(t, outputView, []hintState{
		{"idle", func(d *appDriver) { d.switchContext(d.app.svc) }},
		{"loading", func(d *appDriver) { d.press(tea.KeyCtrlR) }},
		{"loading under a filter", func(d *appDriver) { d.typeKeys("/u"); d.switchContext(d.app.svc) }},
		{"list", func(*appDriver) {}},
		{"list without a match", func(d *appDriver) { d.typeKeys("/zz"); d.press(tea.KeyEsc) }},
		{"empty list", func(d *appDriver) { d.send(tfuioutput.OutputResultMsg{}) }},
		{"filter", func(d *appDriver) { d.key('/') }},
		{"filter without a match", func(d *appDriver) { d.typeKeys("/zz") }},
		{"error", func(d *appDriver) { d.send(tfuioutput.OutputResultMsg{Err: errors.New("output failed")}) }},
	})
}

// A mutation leaves State's filter, details and pins on screen, but the App
// refuses every pin change until it ends.
func TestApp_GivenRemovalRunning_ShouldNotHintPinChanges(t *testing.T) {
	for name, open := range map[string]func(d *appDriver){
		"list":    func(*appDriver) {},
		"filter":  func(d *appDriver) { d.key('/') },
		"details": func(*appDriver) {},
	} {
		t.Run(name, func(t *testing.T) {
			d, _ := newListApp(t, stateView, false)
			d.pin("aws_instance.web")
			if name == "details" {
				d.follow(d.press(tea.KeyEnter))
			}
			d.follow(d.key('d'))
			d.key('y')
			open(d)

			for _, hint := range hintedKeys(d.app) {
				if hint.Key == "Space" || hint.Key == "^u" {
					t.Errorf("hints %s %s, which the App refuses", hint.Key, hint.Description)
				}
			}
		})
	}
}

func TestApp_GivenPlanIdleAfterAContextSwitch_WhenEnterIsPressed_ShouldPlan(t *testing.T) {
	for _, standalone := range []bool{false, true} {
		t.Run(fmt.Sprintf("standalone=%t", standalone), func(t *testing.T) {
			d, p := newListApp(t, planView, standalone)
			d.typeKeys("/w")
			plans := 0
			d.switchContext(&sdktest.MockService{PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
				plans++
				return changes("aws_sqs_queue.jobs"), nil
			}})
			for _, hint := range hintedKeys(d.app) {
				if hint.Key == "Enter" {
					t.Errorf("the filter hints %s %s over an idle Plan", hint.Key, hint.Description)
				}
			}
			d.press(tea.KeyEsc)
			if hints := hintedKeys(d.app); len(hints) == 0 || hints[0] != (sdk.KeyHint{Key: "Enter", Description: "plan"}) {
				t.Errorf("hints = %v, want Enter plan first", hints)
			}

			cmd := d.press(tea.KeyEnter)
			if cmd == nil {
				t.Fatal("the key starts no plan")
			}
			d.follow(cmd)

			if view := p.View(120, 24); plans != 1 || !strings.Contains(view, "aws_sqs_queue.jobs") {
				t.Errorf("ran %d plans, view = %q; want the new plan's changes", plans, view)
			}
		})
	}
}

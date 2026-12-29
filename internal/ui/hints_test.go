package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiforceunlock "github.com/lmarqs/terraform-ui/plugins/forceunlock"
	tfuiimport "github.com/lmarqs/terraform-ui/plugins/import"
	tfuioutput "github.com/lmarqs/terraform-ui/plugins/output"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
	tfuitaint "github.com/lmarqs/terraform-ui/plugins/taint"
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

var actionsBar = regexp.MustCompile(`^\s*([a-zA-Z!]\s+[a-z-]+( [a-z-]{2,})*\s*)+$`)
var actionChip = regexp.MustCompile(`([a-zA-Z!])\s+([a-z-]+(?: [a-z-]{2,})*)`)

// hintedKeys returns the keys the screen offers: the hint bar's and the actions
// bar's.
func hintedKeys(a App) []sdk.KeyHint {
	var hints []sdk.KeyHint
	for _, h := range a.pluginHints() {
		if h.Key != "" {
			hints = append(hints, h)
		}
	}
	lines := strings.Split(strings.TrimRight(ansi.Strip(a.nav.Active().View(120, 24)), "\n "), "\n")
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
	// targets are the addresses the keys act on where that is not the cursor row.
	targets []string
}

// pressedKey is what one hinted key did.
type pressedKey struct {
	d        *appDriver
	p        filterPlugin
	view     viewCase
	targets  []string // the addresses the key must act on
	pins     sdk.Pins // the pins there were
	filtered bool     // whether the filter was open
	folded   bool
	depth    int
	result   tea.Msg // the message the key's command returned
	next     tea.Cmd // what the App answered to it
}

func (k pressedKey) active() string {
	if k.d.app.nav.Active() == nil {
		return ""
	}
	return k.d.app.nav.Active().ID()
}

func (k pressedKey) stack() *sdk.Stack { return k.p.(sdk.Stackable).Stack() }

func (k pressedKey) top() string { return k.stack().Peek().ID() }

func (k pressedKey) shows(text string) bool {
	return strings.Contains(ansi.Strip(k.p.View(120, 24)), text)
}

// offers reports whether the hint bar now offers key with this description.
func (k pressedKey) offers(key, description string) bool {
	return slices.Contains(k.d.app.pluginHints(), sdk.KeyHint{Key: key, Description: description})
}

func (k pressedKey) actsOn(addresses ...string) bool { return slices.Equal(addresses, k.targets) }

func (k pressedKey) taints() bool {
	msg, ok := k.result.(sdk.TaintRequestMsg)
	return ok && k.actsOn(msg.Addresses...) && k.active() == "taint"
}

func (k pressedKey) untaints() bool {
	msg, ok := k.result.(sdk.UntaintRequestMsg)
	return ok && k.actsOn(msg.Addresses...) && k.active() == "untaint"
}

func (k pressedKey) imports() bool {
	msg, ok := k.result.(sdk.ImportRequestMsg)
	return ok && k.actsOn(msg.Address) && k.active() == "import"
}

func (k pressedKey) edits() bool {
	msg, ok := k.result.(sdk.EditRequestMsg)
	return ok && k.actsOn(msg.Addresses...) && k.next != nil // the editor's command
}

func (k pressedKey) asks(prompt string) bool {
	return k.d.app.input.isOpen() && strings.ReplaceAll(shownPrompt(&k.d.app.input), "\u00a0", " ") == prompt+"█"
}

func (k pressedKey) moves() bool { return len(k.targets) == 1 && k.asks("Move to: "+k.targets[0]) }

// deletes answers the prompt too, to see what goes.
func (k pressedKey) deletes() bool {
	question := "Remove " + k.targets[0] + " from state?"
	if len(k.targets) > 1 {
		question = fmt.Sprintf("Remove %d resources from state?", len(k.targets))
		if !slices.Equal(k.d.app.input.lines.rows, indentedRows(k.targets)) {
			return false
		}
	}
	if !k.asks(question + " (y/n) ") {
		return false
	}
	firstResult(k.d.key('y'))
	return k.actsOn(k.d.app.svc.(*sdktest.MockService).StateRmCalls...)
}

func (k pressedKey) togglesPins() bool {
	want := (&sdk.Context{Pins: k.pins}).TogglePins(k.targets...).Pins
	return slices.Equal(k.d.app.holder.current.Pins, want)
}

// closes reports whether the key closed the filter or the top frame, and no more.
func (k pressedKey) closes() bool {
	if k.active() != k.view.id || k.p.Filtering() {
		return false
	}
	return k.filtered || k.stack().Depth() == k.depth-1
}

func (k pressedKey) loads() bool { return reflect.TypeOf(k.result) == reflect.TypeOf(k.view.loaded) }

func (k pressedKey) quits() bool { _, ok := k.result.(tea.QuitMsg); return ok }

func (k pressedKey) onlyExpands() bool { return k.result == nil && k.shows("▼") && !k.shows("▶") }

func (k pressedKey) applies() bool {
	if k.folded {
		return k.onlyExpands()
	}
	if _, ok := k.result.(tfuiplan.ApplyRequestMsg); ok {
		return k.active() == "apply"
	}
	return k.loads() // without a saved plan file, Plan plans again first
}

// hintOutcomes says what each hinted key must have done.
var hintOutcomes = map[string]func(k pressedKey) bool{
	"q home":         func(k pressedKey) bool { return k.active() == "" },
	"q quit":         pressedKey.quits,
	"^c cancel":      func(k pressedKey) bool { return !k.quits() && k.offers("^c", "quit") },
	"Esc back":       pressedKey.closes,
	"Esc cancel":     pressedKey.closes,
	"Enter inspect":  func(k pressedKey) bool { return k.top() == "inspect" && k.shows(k.targets[0]) },
	"Enter plan":     pressedKey.loads,
	"^r refresh":     pressedKey.loads,
	"^r retry":       pressedKey.loads,
	"/ filter":       func(k pressedKey) bool { return k.p.Filtering() },
	"Space pin":      pressedKey.togglesPins,
	"^u unpin all":   func(k pressedKey) bool { return k.pins.HasAny() && !k.d.app.holder.current.Pins.HasAny() },
	"^t tree":        func(k pressedKey) bool { return k.offers("^t", "flat") },
	"^t flat":        func(k pressedKey) bool { return k.offers("^t", "tree") && !k.shows("▶") && !k.shows("▼") },
	"^p pinned":      func(k pressedKey) bool { return k.offers("^p", "all") && k.shows("[pinned]") },
	"^p all":         func(k pressedKey) bool { return k.offers("^p", "pinned") && !k.shows("[pinned]") },
	"[ collapse":     func(k pressedKey) bool { return k.shows("▶") && !k.shows("▼") },
	"] expand":       func(k pressedKey) bool { return k.shows("▼") && !k.shows("▶") },
	"x reveal":       func(k pressedKey) bool { return k.shows(secretValue) && k.offers("x", "hide") },
	"x hide":         func(k pressedKey) bool { return !k.shows(secretValue) && k.offers("x", "reveal") },
	"^w wrap(on)":    func(k pressedKey) bool { return k.offers("^w", "wrap(off)") },
	"^w wrap(off)":   func(k pressedKey) bool { return k.offers("^w", "wrap(on)") },
	"l log":          func(k pressedKey) bool { return k.top() == "stream" },
	"c plan mode":    func(k pressedKey) bool { return k.top() == "actions" && k.shows("Plan mode") },
	"! batch":        func(k pressedKey) bool { return k.top() == "actions" },
	"u force-unlock": func(k pressedKey) bool { return k.active() == "forceunlock" },
	"a apply":        pressedKey.applies,
	"A auto-apply":   pressedKey.applies,
	"d delete":       pressedKey.deletes,
	"m move":         pressedKey.moves,
	"e edit":         pressedKey.edits,
	"t taint":        pressedKey.taints,
	"T untaint":      pressedKey.untaints,
	"n import":       pressedKey.imports,
}

func selectedAddress(p filterPlugin) string {
	switch p := p.(type) {
	case *tfuiplan.Plugin:
		if change := p.SelectedChange(); change != nil {
			return change.Resource.Address
		}
	case *tfuistate.Plugin:
		return p.SelectedResource().Address
	}
	return ""
}

// indexSources lets the App find the resources the views list in source files.
func indexSources(t *testing.T) *terraform.SourceIndex {
	t.Helper()
	dir := t.TempDir()
	source := `
resource "aws_instance" "web" {}
resource "aws_s3_bucket" "data" {}
module "a" {}
module "b" {}
`
	if err := os.WriteFile(filepath.Join(dir, "main.tf"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	index, err := terraform.NewSourceIndex(dir)
	if err != nil {
		t.Fatal(err)
	}
	return index
}

// checkHints presses every key each state offers, on a fresh App each time, and
// checks that the key did what its hint says.
func checkHints(t *testing.T, v viewCase, states []hintState) {
	sources := indexSources(t)
	for _, standalone := range []bool{false, true} {
		for _, state := range states {
			t.Run(fmt.Sprintf("%s/standalone=%t", state.name, standalone), func(t *testing.T) {
				open := func() (*appDriver, filterPlugin) {
					d, p := newListApp(t, v, standalone)
					d.app.sourceIndex = sources
					state.open(d)
					d.app.commandError = ""
					return d, p
				}
				d, _ := open()
				for _, hint := range hintedKeys(d.app) {
					name := hint.Key + " " + hint.Description
					outcome, ok := hintOutcomes[name]
					if !ok {
						t.Errorf("the test does not say what %q must do", name)
						continue
					}
					d, p := open()
					k := pressedKey{d: d, p: p, view: v, targets: []string{selectedAddress(p)}, pins: d.app.holder.current.Pins, filtered: p.Filtering()}
					if state.targets != nil {
						if k.actsOn(state.targets...) {
							t.Fatal("setup: the cursor row is the target, so a key that acts on the wrong one would pass")
						}
						k.targets = state.targets
					}
					k.depth = k.stack().Depth()
					k.folded = k.shows("▶")
					filter := p.Filter()

					if cmd := d.send(keyOf(t, hint)); cmd != nil {
						result := firstResult(cmd)
						k.result = requested(result)
						k.next = d.send(result)
					}

					if d.app.commandError != "" && d.app.nav.Active() != nil {
						t.Errorf("%s is refused: %s", name, d.app.commandError)
					}
					if !outcome(k) {
						t.Errorf("%s did something else: result %T, active %q, screen\n%s", name, k.result, k.active(), ansi.Strip(d.app.View()))
					}
					if k.filtered && p.Filter() != filter {
						t.Errorf("%s typed into the filter: %q", name, p.Filter())
					}
				}
			})
		}
	}
}

// openTree shows a tree with one module open and one closed.
func openTree(modules tea.Msg) func(d *appDriver) {
	return func(d *appDriver) {
		d.send(modules)
		d.press(tea.KeyCtrlT)
		d.press(tea.KeyEnter)
		d.key('j')
	}
}

func openSecretDetails(d *appDriver) {
	d.send(tfuiplan.PlanResultMsg{Summary: secretChanges()})
	d.press(tea.KeyEnter)
}

func planStates() []hintState {
	inModules := tfuiplan.PlanResultMsg{Summary: changes("module.a.aws_vpc.main", "module.b.aws_vpc.main")}
	failed := tfuiplan.PlanResultMsg{Err: errors.New("plan failed")}
	rerun := func(d *appDriver, result tea.Msg) {
		d.press(tea.KeyCtrlR)
		d.send(frames.StreamDoneMsg{})
		d.send(result)
	}
	return []hintState{
		{name: "idle", open: func(d *appDriver) { d.switchContext(d.app.svc) }},
		{name: "idle under a filter", open: func(d *appDriver) { d.typeKeys("/w"); d.switchContext(d.app.svc) }},
		{name: "loading", open: func(d *appDriver) { d.press(tea.KeyCtrlR) }},
		{name: "loading behind the log", open: func(d *appDriver) { d.press(tea.KeyCtrlR); d.key('q') }},
		{name: "list", open: func(*appDriver) {}},
		{name: "list with pins", open: func(d *appDriver) { d.pin(web, "aws_s3_bucket.data") }},
		{name: "pinned only", open: func(d *appDriver) { d.pin(web); d.press(tea.KeyCtrlP) }},
		{name: "list without a match", open: func(d *appDriver) { d.typeKeys("/zz"); d.press(tea.KeyEsc) }},
		{name: "tree", open: openTree(inModules)},
		{name: "tree without modules", open: func(d *appDriver) { d.press(tea.KeyCtrlT) }},
		{name: "no changes", open: func(d *appDriver) { d.send(tfuiplan.PlanResultMsg{Summary: changes()}) }},
		{name: "list after a run", open: func(d *appDriver) { rerun(d, planView.loaded) }},
		{name: "no changes after a run", open: func(d *appDriver) { rerun(d, tfuiplan.PlanResultMsg{Summary: changes()}) }},
		{name: "log", open: func(d *appDriver) { rerun(d, planView.loaded); d.key('l') }},
		{name: "filter", open: func(d *appDriver) { d.key('/') }},
		{name: "filter with pins", open: func(d *appDriver) { d.pin(web); d.key('/') }},
		{name: "filter on pinned only", open: func(d *appDriver) { d.pin(web); d.press(tea.KeyCtrlP); d.key('/') }},
		{name: "filter without a match", open: func(d *appDriver) { d.typeKeys("/zz") }},
		{name: "filter on a tree", open: func(d *appDriver) { openTree(inModules)(d); d.key('/'); d.press(tea.KeyEnter); d.press(tea.KeyDown) }},
		{name: "filter on a tree without modules", open: func(d *appDriver) { d.press(tea.KeyCtrlT); d.key('/') }},
		{"details", func(d *appDriver) {
			// Unpinning the row in the pinned-only view moves the cursor off it.
			d.pin(web, "aws_s3_bucket.data")
			d.press(tea.KeyCtrlP)
			d.press(tea.KeyEnter)
			d.follow(d.press(tea.KeySpace))
		}, []string{web}},
		{name: "details with a sensitive value", open: openSecretDetails},
		{"palette", func(d *appDriver) { d.pin("aws_s3_bucket.data"); d.key('!') }, []string{"aws_s3_bucket.data"}},
		{name: "error", open: func(d *appDriver) { d.send(failed) }},
		{name: "error with pins", open: func(d *appDriver) { d.pin("aws_instance.web"); d.send(failed) }},
		{"palette over an error", func(d *appDriver) { d.pin("aws_s3_bucket.data"); d.send(failed); d.key('!') }, []string{"aws_s3_bucket.data"}},
		{name: "locked", open: func(d *appDriver) { d.send(tfuiplan.PlanResultMsg{Err: errors.New(lockError)}) }},
	}
}

func TestPlan_GivenAnyState_ShouldHintOnlyWorkingKeys(t *testing.T) {
	// Not in planStates: an analysis view does not give the same screen back over a revealed value.
	revealed := hintState{name: "details with a revealed value", open: func(d *appDriver) { openSecretDetails(d); d.key('x') }}
	checkHints(t, planView, append(planStates(), revealed))
}

// openStateDetails opens the first row's details and leaves the cursor on the second:
// the list still takes j while they load.
func openStateDetails(d *appDriver) {
	details := d.press(tea.KeyEnter)
	d.key('j')
	d.follow(details)
}

// openSecretStateDetails opens details with one sensitive attribute, "password".
func openSecretStateDetails(d *appDriver) {
	d.app.svc.(*sdktest.MockService).ShowFn = showSecret
	d.follow(d.press(tea.KeyEnter))
}

func stateStates() []hintState {
	inModules := tfuistate.StateListMsg{Resources: resources("module.a.aws_vpc.main", "module.b.aws_vpc.main")}
	invalidate := func(d *appDriver) { d.send(sdk.PlanInvalidatedEvent{}) }
	mutate := func(d *appDriver) { d.follow(d.key('d')); d.key('y') }
	return []hintState{
		{name: "idle", open: invalidate},
		{name: "loading", open: func(d *appDriver) { d.press(tea.KeyCtrlR) }},
		{name: "loading under a filter", open: func(d *appDriver) { d.typeKeys("/w"); invalidate(d) }},
		{name: "loading details", open: func(d *appDriver) { d.press(tea.KeyEnter) }},
		{name: "list", open: func(*appDriver) {}},
		{name: "list with pins", open: func(d *appDriver) { d.pin(web, "aws_s3_bucket.data") }},
		{name: "pinned only", open: func(d *appDriver) { d.pin(web); d.press(tea.KeyCtrlP) }},
		{name: "list without a match", open: func(d *appDriver) { d.typeKeys("/zz"); d.press(tea.KeyEsc) }},
		{name: "empty list", open: func(d *appDriver) { d.send(tfuistate.StateListMsg{}) }},
		{name: "tree", open: openTree(inModules)},
		{name: "tree without modules", open: func(d *appDriver) { d.press(tea.KeyCtrlT) }},
		{name: "filter", open: func(d *appDriver) { d.key('/') }},
		{name: "filter with pins", open: func(d *appDriver) { d.pin(web); d.key('/') }},
		{name: "filter on pinned only", open: func(d *appDriver) { d.pin(web); d.press(tea.KeyCtrlP); d.key('/') }},
		{name: "filter without a match", open: func(d *appDriver) { d.typeKeys("/zz") }},
		{name: "filter on a tree", open: func(d *appDriver) { openTree(inModules)(d); d.key('/'); d.press(tea.KeyEnter); d.press(tea.KeyDown) }},
		{name: "filter on a tree without modules", open: func(d *appDriver) { d.press(tea.KeyCtrlT); d.key('/') }},
		{"details", openStateDetails, []string{web}},
		{name: "details with a sensitive value", open: openSecretStateDetails},
		{"palette", func(d *appDriver) { d.pin("aws_s3_bucket.data"); d.key('!') }, []string{"aws_s3_bucket.data"}},
		{"palette for a batch", func(d *appDriver) { d.pin(web, "aws_s3_bucket.data"); d.key('!') }, []string{web, "aws_s3_bucket.data"}},
		{name: "mutation", open: mutate},
		{name: "mutation with pins", open: func(d *appDriver) { d.pin("aws_instance.web"); mutate(d) }},
		{name: "mutation on a tree", open: func(d *appDriver) { openTree(inModules)(d); mutate(d) }},
		{name: "mutation under a filter", open: func(d *appDriver) { d.pin("aws_instance.web"); mutate(d); d.key('/') }},
		{"mutation under details", func(d *appDriver) { openStateDetails(d); mutate(d) }, []string{web}},
		{name: "mutation under details with a sensitive value", open: func(d *appDriver) { openSecretStateDetails(d); mutate(d) }},
		{name: "mutation after an invalidation", open: func(d *appDriver) { mutate(d); invalidate(d) }},
		{name: "error", open: func(d *appDriver) { d.send(tfuistate.StateListMsg{Err: errors.New("state list failed")}) }},
		{name: "locked", open: func(d *appDriver) { d.send(tfuistate.StateListMsg{Err: errors.New(lockError)}) }},
	}
}

func TestState_GivenAnyState_ShouldHintOnlyWorkingKeys(t *testing.T) {
	// Not in stateStates, for the reason that planStates lacks them.
	revealing := hintState{name: "details while a value loads", open: func(d *appDriver) { openSecretStateDetails(d); d.key('x') }}
	revealed := hintState{name: "details with a revealed value", open: func(d *appDriver) { openSecretStateDetails(d); d.follow(d.key('x')) }}
	checkHints(t, stateView, append(stateStates(), revealing, revealed))
}

// State's details take m and n without a hint, so checkHints does not press them.
func TestState_GivenDetailsOffTheCursor_WhenMoveOrImportPressed_ShouldTargetTheDetails(t *testing.T) {
	for key, outcome := range map[rune]func(pressedKey) bool{'m': pressedKey.moves, 'n': pressedKey.imports} {
		t.Run(string(key), func(t *testing.T) {
			d, p := newListApp(t, stateView, false)
			openStateDetails(d)
			if got := selectedAddress(p); got == web {
				t.Fatalf("setup: the cursor is still on %s", got)
			}

			result := firstResult(d.key(key))
			d.send(result)

			if !outcome(pressedKey{d: d, targets: []string{web}, result: requested(result)}) {
				t.Errorf("result %#v, screen\n%s\nwant %s as the target", result, d.screen(), web)
			}
		})
	}
}

func outputStates() []hintState {
	return []hintState{
		{name: "idle", open: func(d *appDriver) { d.switchContext(d.app.svc) }},
		{name: "loading", open: func(d *appDriver) { d.press(tea.KeyCtrlR) }},
		{name: "loading under a filter", open: func(d *appDriver) { d.typeKeys("/u"); d.switchContext(d.app.svc) }},
		{name: "list", open: func(*appDriver) {}},
		{name: "list without a match", open: func(d *appDriver) { d.typeKeys("/zz"); d.press(tea.KeyEsc) }},
		{name: "empty list", open: func(d *appDriver) { d.send(tfuioutput.OutputResultMsg{}) }},
		{name: "filter", open: func(d *appDriver) { d.key('/') }},
		{name: "filter without a match", open: func(d *appDriver) { d.typeKeys("/zz") }},
		{name: "error", open: func(d *appDriver) { d.send(tfuioutput.OutputResultMsg{Err: errors.New("output failed")}) }},
	}
}

func TestOutputs_GivenAnyState_ShouldHintOnlyWorkingKeys(t *testing.T) {
	checkHints(t, outputView, outputStates())
}

// newRoutedListApp returns an App on the view's list, with cmd/tfui's routing.
func newRoutedListApp(t *testing.T, v viewCase, standalone bool) (*appDriver, filterPlugin) {
	t.Helper()
	verb := ""
	if standalone {
		verb = v.id
	}
	d := newRoutedApp(t, &sdktest.MockService{}, verb)
	p, _ := d.app.registry.ByID(v.id)
	p.Update(v.loaded)
	d.app.show(p)
	return d, p.(filterPlugin)
}

// An analysis key has one right outcome in each state: a filter takes it as text, a
// busy view refuses it, standalone ignores it, and else its view opens and Esc
// returns to the same screen. An idle view shows nothing to return to, so it loads.
func TestApp_GivenAnyState_WhenAnAnalysisKeyIsPressed_ShouldOpenItsViewOrSayWhyNot(t *testing.T) {
	for _, tc := range []struct {
		view   viewCase
		states []hintState
	}{{planView, planStates()}, {stateView, stateStates()}, {outputView, outputStates()}} {
		for _, standalone := range []bool{false, true} {
			for _, state := range tc.states {
				for key, analysis := range analysisViews {
					t.Run(fmt.Sprintf("%s/%s/%s/standalone=%t", tc.view.id, state.name, analysis, standalone), func(t *testing.T) {
						d, p := newRoutedListApp(t, tc.view, standalone)
						state.open(d)
						d.app.commandError = ""
						before, filter, idle := d.screen(), p.Filter(), p.(sdk.Statusable).Status() == sdk.StatusIdle

						filtering, busy := p.Filtering(), d.app.busyPlugin() != nil
						cmd := d.key(key)

						switch {
						case filtering:
							d.expect(t, tc.view.id)
							if p.Filter() != filter+string(key) {
								t.Errorf("filter = %q, want %c typed after %q", p.Filter(), key, filter)
							}
						case standalone:
							d.expect(t, tc.view.id)
							if cmd != nil || d.screen() != before {
								t.Errorf("standalone, %c did something: screen\n%s", key, d.screen())
							}
						case busy:
							d.expect(t, tc.view.id)
							if !strings.Contains(d.app.commandError, "is running") {
								t.Errorf("commandError = %q, want the refusal", d.app.commandError)
							}
						default:
							d.expect(t, analysis)
							d.follow(d.press(tea.KeyEsc))
							d.expect(t, tc.view.id)
							if idle {
								if got := p.(sdk.Statusable).Status(); got != sdk.StatusLoading {
									t.Errorf("status = %v, want the view to load", got)
								}
							} else if d.screen() != before {
								t.Errorf("screen =\n%s\nwant\n%s", d.screen(), before)
							}
						}
					})
				}
			}
		}
	}
}

// A mutation leaves State's filter, details and pins on screen, but the App
// refuses every pin change until it ends.
func TestApp_GivenRemovalRunning_ShouldHintNoPinChangeButThePinnedOnlyView(t *testing.T) {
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
			if pinned := (sdk.KeyHint{Key: "^p", Description: "pinned"}); name != "details" && !slices.Contains(hintedKeys(d.app), pinned) {
				t.Errorf("hints = %v, want ^p pinned, which works meanwhile", hintedKeys(d.app))
			}
		})
	}
}

// The list's hints fit an 80-column bar, so none is dropped.
func TestApp_GivenPinsAt80Columns_ShouldHintCtrlPAndQ(t *testing.T) {
	for _, v := range []viewCase{planView, stateView} {
		t.Run(v.id, func(t *testing.T) {
			d := newRoutedApp(t, listService(), "")
			d.send(tea.WindowSizeMsg{Width: 80, Height: 24})
			d.visit(v.id)
			d.pin(web)

			if bar := d.hintBar(); !strings.Contains(bar, "^p pinned") || !strings.Contains(bar, "q home") {
				t.Errorf("bottom line = %q, want ^p pinned and q home", bar)
			}

			d.press(tea.KeyCtrlP)

			if bar := d.hintBar(); !strings.Contains(bar, "^p all") || !strings.Contains(bar, "q home") {
				t.Errorf("bottom line = %q, want ^p all and q home", bar)
			}
		})
	}
}

func TestApp_GivenAPinInAModuleTreeAt80Columns_ShouldHintWholeKeysAndQ(t *testing.T) {
	const nested = "module.net.aws_vpc.main"
	for _, v := range []viewCase{planView, stateView} {
		t.Run(v.id, func(t *testing.T) {
			svc := listService()
			svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) { return changes(nested, web), nil }
			svc.StateListFn = func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
				return resources(nested, web), nil
			}
			d := newRoutedApp(t, svc, "")
			d.send(tea.WindowSizeMsg{Width: 80, Height: 24})
			d.visit(v.id)
			d.pin(nested)
			d.press(tea.KeyCtrlT)

			want := "Enter inspect  / filter  ^t flat  [ collapse  ] expand  ^p pinned  q home"
			if bar := strings.TrimSpace(d.hintBar()); bar != want {
				t.Errorf("bottom line = %q, want %q", bar, want)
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

// The actions' commands never run, so each one stays busy.
func TestApp_GivenAnActionRunning_ShouldHintOnlyWorkingKeys(t *testing.T) {
	taint := func(p plugin.Plugin) tea.Cmd {
		return p.(*tfuitaint.Plugin).Activate(tfuitaint.Input{Addrs: []string{web}, AutoConfirm: true})
	}
	for id, start := range map[string]func(p plugin.Plugin) tea.Cmd{
		"taint":   taint,
		"untaint": taint,
		"import": func(p plugin.Plugin) tea.Cmd {
			return p.(*tfuiimport.Plugin).Activate(tfuiimport.Input{Addr: web, ID: "i-1", AutoConfirm: true})
		},
		"forceunlock": func(p plugin.Plugin) tea.Cmd {
			return p.(*tfuiforceunlock.Plugin).Activate(tfuiforceunlock.Input{LockID: "lock-1", Force: true})
		},
	} {
		for _, standalone := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/standalone=%t", id, standalone), func(t *testing.T) {
				open := func() *appDriver {
					verb := ""
					if standalone {
						verb = id
					}
					d := newRoutedApp(t, &sdktest.MockService{}, verb)
					p, _ := d.app.registry.ByID(id)
					if start(p) == nil || !isBusy(p) {
						t.Fatal("setup: the action does not run")
					}
					d.app.show(p)
					return d
				}
				hints := open().app.pluginHints()
				if hints == nil {
					t.Fatal("no hints, so the status bar shows its generic ones")
				}
				for _, hint := range hints {
					d := open()
					var result tea.Msg
					if cmd := d.send(keyOf(t, hint)); cmd != nil {
						if next := d.send(firstResult(cmd)); next != nil {
							result = firstResult(next)
						}
					}
					_, quit := result.(tea.QuitMsg)
					switch name := hint.Key + " " + hint.Description; name {
					case "q home":
						d.expect(t, "")
					case "Esc back":
						if !quit && d.app.nav.Active() != nil {
							t.Errorf("%s did nothing: screen\n%s", name, d.screen())
						}
					default:
						t.Errorf("the test does not say what %q must do", name)
					}
				}
			})
		}
	}
}

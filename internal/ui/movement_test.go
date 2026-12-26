package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuichdir "github.com/lmarqs/terraform-ui/plugins/chdir"
)

var (
	runeKey = func(r rune) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}} }

	enterKey    = tea.KeyMsg{Type: tea.KeyEnter}
	pageUpKey   = tea.KeyMsg{Type: tea.KeyPgUp}
	pageDownKey = tea.KeyMsg{Type: tea.KeyPgDown}
	homeKey     = tea.KeyMsg{Type: tea.KeyHome}
	endKey      = tea.KeyMsg{Type: tea.KeyEnd}

	movementKeys = []tea.KeyMsg{
		runeKey('G'), runeKey('k'), runeKey('g'), runeKey('j'),
		endKey, {Type: tea.KeyUp}, homeKey, {Type: tea.KeyDown},
		pageDownKey, pageUpKey,
	}
)

// movementApp is an App on a view whose every row carries a label of its own.
type movementApp struct {
	*appDriver
	svc *sdktest.MockService
}

// tap draws before each key, as BubbleTea does: a page is what the last frame drew.
func (m movementApp) tap(keys ...tea.KeyMsg) {
	for _, key := range keys {
		m.screen()
		m.drain(m.send(key))
	}
}

func (m movementApp) resize(height int) {
	m.drain(m.send(tea.WindowSizeMsg{Width: 120, Height: height}))
}

func rowLabel(item, line int) string { return fmt.Sprintf("row-%02d-%02d", item, line) }

var (
	rowPattern      = regexp.MustCompile(`row-\d\d-\d\d`)
	counterPattern  = regexp.MustCompile(`\[(\d+)/(\d+)\]`)
	selectedPattern = regexp.MustCompile(`selected (\d+)`)
)

// rows returns the label of each row on the screen that has one, from the top.
func (m movementApp) rows() []string {
	var labels []string
	for _, line := range strings.Split(m.screen(), "\n") {
		if label := rowPattern.FindString(line); label != "" {
			labels = append(labels, label)
		}
	}
	return labels
}

// counter is the cursor or scroll position the view shows as [n/m].
func counter(t *testing.T, m movementApp) int {
	t.Helper()
	return firstNumber(t, counterPattern, m.screen())
}

// topRow is the position of a view that shows no counter: the first item in view.
func topRow(t *testing.T, m movementApp) int {
	t.Helper()
	return firstNumber(t, regexp.MustCompile(`row-(\d\d)`), m.screen())
}

// markedMember is the position in the chdir picker, which marks the cursor's row.
func markedMember(t *testing.T, m movementApp) int {
	t.Helper()
	return firstNumber(t, regexp.MustCompile(`▸ row-(\d\d)`), m.screen())
}

// openedDiagnostic is the position in Validate, which has no counter: Enter opens the
// detail of the diagnostic under the cursor.
func openedDiagnostic(t *testing.T, m movementApp) int {
	t.Helper()
	m.tap(enterKey)
	at := firstNumber(t, selectedPattern, m.screen())
	m.tap(enterKey)
	return at
}

func firstNumber(t *testing.T, pattern *regexp.Regexp, screen string) int {
	t.Helper()
	match := pattern.FindStringSubmatch(screen)
	if match == nil {
		t.Fatalf("no %s on the screen:\n%s", pattern, screen)
	}
	n, err := strconv.Atoi(match[1])
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// ones is a list of n items of one row each.
func ones(n int) []int { return slices.Repeat([]int{1}, n) }

type movementView struct {
	name string
	// open shows the view on one item per size, each of that many labelled rows; a view
	// whose items take one row shows one per size.
	open     func(t *testing.T, sizes []int) movementApp
	position func(t *testing.T, m movementApp) int
	isList   bool
}

var movementViews = []movementView{
	{"Plan list", openPlanList, counter, true},
	{"Plan details", openPlanDetails, counter, false},
	{"Plan log", openPlanLog, topRow, false},
	{"State list", openStateList, counter, true},
	{"State details", openLongStateDetails, counter, false},
	{"Outputs", openOutputs, counter, true},
	{"Workspaces", openWorkspaces, counter, true},
	{"chdir picker", openChdirPicker, markedMember, true},
	{"Risk list", openRiskList, counter, true},
	{"Risk details", openRiskDetails, topRow, false},
	{"Phantom", openPhantoms, counter, true},
	{"Blast Radius", openBlastRadius, counter, true},
	{"Validate", openValidate, openedDiagnostic, true},
}

func openMovementView(t *testing.T, svc *sdktest.MockService, id string) movementApp {
	t.Helper()
	m := movementApp{newRoutedApp(t, svc, ""), svc}
	m.visit(id)
	m.expect(t, id)
	return m
}

type resourceChange struct {
	module, name  string
	before, after map[string]any
}

// planService plans changes that carry what an assessment needs.
func planService(t *testing.T, changes []resourceChange) *sdktest.MockService {
	t.Helper()
	docs := make([]string, len(changes))
	for i, c := range changes {
		address, actions := "terraform_data."+c.name, []string{"update"}
		if c.module != "" {
			address = c.module + "." + address
		}
		if c.before == nil {
			actions = []string{"create"}
		}
		doc, err := json.Marshal(map[string]any{
			"address": address, "module_address": c.module, "mode": "managed", "type": "terraform_data", "name": c.name,
			"provider_name": "terraform.io/builtin/terraform",
			"change":        map[string]any{"actions": actions, "before": c.before, "after": c.after, "after_unknown": map[string]any{}},
		})
		if err != nil {
			t.Fatal(err)
		}
		docs[i] = string(doc)
	}
	return &sdktest.MockService{PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
		return terraform.LoadPlan([]byte(effectsDoc(docs)))
	}}
}

// attributes names a change's attributes after the item's rows below its first.
func attributes(item, size int, value any) map[string]any {
	values := map[string]any{}
	for line := 1; line < size; line++ {
		values[rowLabel(item, line)] = value
	}
	return values
}

func plannedRows(sizes []int) []resourceChange {
	changes := make([]resourceChange, len(sizes))
	for i, size := range sizes {
		changes[i] = resourceChange{name: rowLabel(i, 0), after: attributes(i, size, "new")}
	}
	return changes
}

func openPlanList(t *testing.T, sizes []int) movementApp {
	return openMovementView(t, planService(t, plannedRows(sizes)), "plan")
}

// openPlanWithOutputs lists half of the sizes as resource changes and the rest as outputs.
func openPlanWithOutputs(t *testing.T, sizes []int) movementApp {
	summary := &sdk.PlanSummary{}
	for i := range sizes {
		if i < len(sizes)/2 {
			summary.Changes = append(summary.Changes, sdk.PlanChange{Resource: sdk.Resource{Address: rowLabel(i, 0)}, Action: sdk.ActionCreate})
		} else {
			summary.Outputs = append(summary.Outputs, sdk.OutputChange{Name: rowLabel(i, 0), Action: sdk.ActionCreate})
		}
	}
	return openMovementView(t, &sdktest.MockService{PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
		return summary, nil
	}}, "plan")
}

// detailPlanService plans one change whose details have a labelled row per size: the
// name, the old and the new value of each attribute.
func detailPlanService(t *testing.T, sizes []int) *sdktest.MockService {
	change := resourceChange{name: "web", before: map[string]any{}, after: map[string]any{}}
	for i := 0; i < len(sizes); i += 3 {
		change.before[rowLabel(i, 0)], change.after[rowLabel(i, 0)] = rowLabel(i+1, 0), rowLabel(i+2, 0)
	}
	return planService(t, []resourceChange{change})
}

func openPlanDetails(t *testing.T, sizes []int) movementApp {
	m := openMovementView(t, detailPlanService(t, sizes), "plan")
	m.tap(enterKey)
	return m
}

func openRiskDetails(t *testing.T, sizes []int) movementApp {
	m := openMovementView(t, detailPlanService(t, sizes), "risk")
	m.tap(enterKey)
	return m
}

func openPlanLog(t *testing.T, sizes []int) movementApp {
	m := openMovementView(t, &sdktest.MockService{PlanFn: func(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
		for i := range sizes {
			_, _ = fmt.Fprintln(opts.Writer, rowLabel(i, 0))
		}
		return changes(web), nil
	}}, "plan")
	m.tap(runeKey('l'), runeKey('g'))
	return m
}

func stateRows(sizes []int) *sdktest.MockService {
	return &sdktest.MockService{StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
		listed := []sdk.Resource{}
		for i := range sizes {
			listed = append(listed, sdk.Resource{Address: "terraform_data." + rowLabel(i, 0)})
		}
		return listed, nil
	}}
}

func openStateList(t *testing.T, sizes []int) movementApp {
	return openMovementView(t, stateRows(sizes), "state")
}

func openLongStateDetails(t *testing.T, sizes []int) movementApp {
	m := openMovementView(t, &sdktest.MockService{
		StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) { return resources(web), nil },
		ShowFn: func(context.Context, string) (string, error) {
			lines := make([]string, len(sizes))
			for i := range lines {
				lines[i] = rowLabel(i, 0)
			}
			return strings.Join(lines, "\n"), nil
		},
	}, "state")
	m.tap(enterKey)
	return m
}

func openOutputs(t *testing.T, sizes []int) movementApp {
	return openMovementView(t, &sdktest.MockService{OutputFn: func(context.Context) (map[string]sdk.OutputValue, error) {
		outputs := map[string]sdk.OutputValue{}
		for i, size := range sizes {
			lines := []string{"value"}
			for line := 1; line < size; line++ {
				lines = append(lines, rowLabel(i, line))
			}
			outputs[rowLabel(i, 0)] = sdk.OutputValue{Name: rowLabel(i, 0), Type: "string", Value: strings.Join(lines, "\n")}
		}
		return outputs, nil
	}}, "output")
}

func openWorkspaces(t *testing.T, sizes []int) movementApp {
	names := make([]string, len(sizes))
	for i := range names {
		names[i] = rowLabel(i, 0)
	}
	return openMovementView(t, &sdktest.MockService{
		WorkspaceListFn: func(context.Context) ([]string, error) { return names, nil },
	}, "workspace")
}

func openChdirPicker(t *testing.T, sizes []int) movementApp {
	svc := &sdktest.MockService{}
	m := movementApp{newRoutedApp(t, svc, ""), svc}
	members := make([]string, len(sizes))
	for i := range members {
		members[i] = rowLabel(i, 0)
	}
	p, _ := m.app.registry.ByID("chdir")
	p.(*tfuichdir.Plugin).SetMembers(members)
	m.visit("chdir")
	m.expect(t, "chdir")
	return m
}

func openRiskList(t *testing.T, sizes []int) movementApp {
	return openMovementView(t, planService(t, plannedRows(sizes)), "risk")
}

// openPhantoms lists updates whose attributes differ only in the order of a list.
func openPhantoms(t *testing.T, sizes []int) movementApp {
	planned := make([]resourceChange, len(sizes))
	for i, size := range sizes {
		before, after := attributes(i, size, []int{1, 2}), attributes(i, size, []int{2, 1})
		before["policy"], after["policy"] = []int{1, 2}, []int{2, 1}
		planned[i] = resourceChange{name: rowLabel(i, 0), before: before, after: after}
	}
	m := openMovementView(t, planService(t, planned), "phantom")
	m.expand(sizes)
	return m
}

func openBlastRadius(t *testing.T, sizes []int) movementApp {
	var planned []resourceChange
	for i, size := range sizes {
		module := "module." + rowLabel(i, 0)
		planned = append(planned, resourceChange{module: module, name: "first", after: map[string]any{}})
		for line := 1; line < size; line++ {
			planned = append(planned, resourceChange{module: module, name: rowLabel(i, line), after: map[string]any{}})
		}
	}
	m := openMovementView(t, planService(t, planned), "blastradius")
	m.expand(sizes)
	return m
}

func openValidate(t *testing.T, sizes []int) movementApp {
	m := openMovementView(t, &sdktest.MockService{ValidateFn: func(context.Context) ([]sdk.Diagnostic, error) {
		diagnostics := make([]sdk.Diagnostic, len(sizes))
		for i, size := range sizes {
			lines := []string{fmt.Sprintf("selected %d", i)}
			for line := 1; line < size; line++ {
				lines = append(lines, rowLabel(i, line))
			}
			diagnostics[i] = sdk.Diagnostic{Severity: "error", Summary: rowLabel(i, 0), Detail: strings.Join(lines, "\n")}
		}
		return diagnostics, nil
	}}, "validate")
	m.expand(sizes)
	return m
}

// expand opens every item of more than one row, from the last so that no open item is
// in the cursor's way, and ends on the first item.
func (m movementApp) expand(sizes []int) {
	for range sizes {
		m.tap(runeKey('j'))
	}
	for _, size := range slices.Backward(sizes) {
		if size > 1 {
			m.tap(enterKey)
		}
		m.tap(runeKey('k'))
	}
}

func TestMovement_GivenMoreRowsThanFit_ShouldReachBothEndsAndStepByOne(t *testing.T) {
	const items = 90
	for _, view := range movementViews {
		for _, keys := range []struct {
			name                 string
			start, end, down, up tea.KeyMsg
		}{
			{"letters", runeKey('g'), runeKey('G'), runeKey('j'), runeKey('k')},
			{"named keys", homeKey, endKey, tea.KeyMsg{Type: tea.KeyDown}, tea.KeyMsg{Type: tea.KeyUp}},
		} {
			t.Run(view.name+"/"+keys.name, func(t *testing.T) {
				m := view.open(t, ones(items))
				first := view.position(t, m)

				m.tap(keys.end)
				if rows := m.rows(); !slices.Contains(rows, rowLabel(items-1, 0)) || slices.Contains(rows, rowLabel(0, 0)) {
					t.Fatalf("the end key does not show the last row:\n%s", m.screen())
				}
				last := view.position(t, m)
				if view.isList && last-first != items-1 {
					t.Errorf("the end key moved from %d to %d, want the last of %d items", first, last, items)
				}

				m.tap(keys.up)
				if at := view.position(t, m); at != last-1 {
					t.Errorf("up from the end is at %d, want %d", at, last-1)
				}
				m.tap(keys.down)
				if at := view.position(t, m); at != last {
					t.Errorf("down after up is at %d, want %d", at, last)
				}

				m.tap(keys.start)
				if at := view.position(t, m); at != first || !slices.Contains(m.rows(), rowLabel(0, 0)) {
					t.Errorf("the start key is at %d, want %d:\n%s", at, first, m.screen())
				}
			})
		}
	}
}

// assertPages checks a page down and back up from where the view is, and returns the
// rows on its screen.
func assertPages(t *testing.T, view movementView, m movementApp) int {
	t.Helper()
	from, page := view.position(t, m), len(m.rows())
	m.tap(pageDownKey)
	if moved := view.position(t, m) - from; moved != page {
		t.Errorf("PgDn moved by %d, want the %d rows on the screen:\n%s", moved, page, m.screen())
	}
	m.tap(pageUpKey)
	if at := view.position(t, m); at != from {
		t.Errorf("PgUp is at %d, want %d again", at, from)
	}
	return page
}

func TestMovement_WhenPaging_ShouldMoveByTheRowsOnTheScreen(t *testing.T) {
	for _, view := range movementViews {
		t.Run(view.name, func(t *testing.T) {
			m := view.open(t, ones(90))
			// The first screen can hold a heading, which is not a row of the list.
			m.tap(pageDownKey)
			tall := assertPages(t, view, m)

			m.resize(18)
			if short := assertPages(t, view, m); short >= tall {
				t.Errorf("a shorter terminal shows %d rows, want fewer than %d", short, tall)
			}
		})
	}
}

func TestMovement_GivenAFilterLine_ShouldPageByTheRowsLeft(t *testing.T) {
	for _, view := range movementViews {
		if !filterable(view) {
			continue
		}
		t.Run(view.name, func(t *testing.T) {
			m := view.open(t, ones(90))
			m.tap(pageDownKey)
			unfiltered := assertPages(t, view, m)

			m.tap(runeKey('/'), runeKey('r'), runeKey('o'), runeKey('w'), tea.KeyMsg{Type: tea.KeyEsc})
			if filtered := assertPages(t, view, m); filtered >= unfiltered {
				t.Errorf("the filter line leaves %d rows, want fewer than %d", filtered, unfiltered)
			}
		})
	}
}

func filterable(view movementView) bool {
	return slices.Contains([]string{"Plan list", "State list", "Outputs"}, view.name)
}

// An item taller than the list takes the rows of the view's summary too, so the screen
// after it holds fewer rows than the page that left it.
func TestMovement_WhenPagingThroughAList_ShouldPassNoRowUnseen(t *testing.T) {
	tallSecond := slices.Concat([]int{1, 60}, ones(50))
	cases := []struct {
		name  string
		open  func(t *testing.T, sizes []int) movementApp
		sizes []int
		// firstRowsOnly is for a view that does not scroll inside an item taller than it.
		firstRowsOnly bool
	}{
		{"Plan with outputs", openPlanWithOutputs, ones(60), false},
		{"Risk, three rows each", openRiskList, slices.Repeat([]int{3}, 30), false},
		{"Phantom, expanded", openPhantoms, slices.Repeat([]int{3}, 20), false},
		{"Phantom, one taller than the view", openPhantoms, tallSecond, true},
		{"Blast Radius, expanded", openBlastRadius, slices.Repeat([]int{4}, 20), false},
		{"Blast Radius, one taller than the view", openBlastRadius, slices.Concat([]int{60}, ones(50)), true},
		{"Validate, expanded", openValidate, slices.Repeat([]int{4}, 20), false},
		{"Validate, one taller than the view", openValidate, tallSecond, false},
		{"Outputs, four rows each", openOutputs, slices.Repeat([]int{4}, 20), false},
		{"Outputs, one taller than the view", openOutputs, tallSecond, false},
	}
	for _, view := range movementViews {
		cases = append(cases, struct {
			name          string
			open          func(t *testing.T, sizes []int) movementApp
			sizes         []int
			firstRowsOnly bool
		}{view.name, view.open, ones(90), false})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := tc.open(t, tc.sizes)
			seen := m.pageToTheEnd(pageDownKey)
			for item, size := range tc.sizes {
				if tc.firstRowsOnly {
					size = 1
				}
				for line := range size {
					if !seen[rowLabel(item, line)] {
						t.Errorf("no screen showed %s", rowLabel(item, line))
					}
				}
			}
		})
	}
}

// The first output brings its heading into view, which must not cost a row above the
// cursor's old place. Whether a page lands on that output depends on the row count.
func TestMovement_WhenPagingUpAcrossTheOutputsHeading_ShouldPassNoRowUnseen(t *testing.T) {
	for items := 60; items <= 90; items++ {
		t.Run(strconv.Itoa(items), func(t *testing.T) {
			m := openPlanWithOutputs(t, ones(items))
			m.tap(endKey)
			seen := m.pageToTheEnd(pageUpKey)
			for item := range items {
				if !seen[rowLabel(item, 0)] {
					t.Errorf("no screen showed %s", rowLabel(item, 0))
				}
			}
		})
	}
}

// pageToTheEnd presses key until the screen stays the same, and returns the rows shown.
func (m movementApp) pageToTheEnd(key tea.KeyMsg) map[string]bool {
	seen := map[string]bool{}
	for before := ""; before != m.screen(); m.tap(key) {
		before = m.screen()
		for _, label := range m.rows() {
			seen[label] = true
		}
	}
	return seen
}

func TestMovement_GivenRowsThatFit_ShouldStopAtTheFirstAndTheLast(t *testing.T) {
	const items = 3
	for _, view := range movementViews {
		t.Run(view.name, func(t *testing.T) {
			m := view.open(t, ones(items))
			opened := m.screen()
			for _, keys := range []struct{ to, back tea.KeyMsg }{{pageDownKey, pageUpKey}, {endKey, homeKey}} {
				m.tap(keys.to)
				if rows := m.rows(); len(rows) != items {
					t.Errorf("%s shows %q, want every row", keys.to, rows)
				}
				if view.isList {
					first := view.position(t, m) - (items - 1)
					m.tap(keys.back)
					if at := view.position(t, m); at != first {
						t.Errorf("%s then %s is at %d, want %d", keys.to, keys.back, at, first)
					}
				}
				m.tap(keys.back)
				if screen := m.screen(); screen != opened {
					t.Errorf("%s does not return to the first row:\n%s", keys.back, screen)
				}
			}
		})
	}
}

func TestMovement_GivenAnEmptyList_ShouldChangeNothing(t *testing.T) {
	for _, view := range movementViews {
		// With no member the picker does not open.
		if !view.isList || view.name == "chdir picker" {
			continue
		}
		t.Run(view.name, func(t *testing.T) {
			m := view.open(t, nil)
			empty := m.screen()
			for _, key := range movementKeys {
				m.tap(key)
				if screen := m.screen(); screen != empty {
					t.Errorf("%s changed an empty list:\n%s", key, screen)
				}
			}
		})
	}
}

// serviceCalls is what the mock recorded of every method that runs terraform.
func serviceCalls(svc *sdktest.MockService) string {
	var calls []string
	recorded := reflect.ValueOf(*svc)
	for i := range recorded.NumField() {
		if name := recorded.Type().Field(i).Name; strings.HasSuffix(name, "Calls") {
			calls = append(calls, fmt.Sprintf("%s=%v", name, recorded.Field(i)))
		}
	}
	return strings.Join(calls, " ")
}

func TestMovement_ShouldNeitherRunTerraformNorChangeThePins(t *testing.T) {
	for _, view := range movementViews {
		t.Run(view.name, func(t *testing.T) {
			m := view.open(t, ones(90))
			m.pin(web)
			calls, pins := serviceCalls(m.svc), slices.Clone(m.app.holder.current.Pins)
			m.tap(movementKeys...)
			if got := serviceCalls(m.svc); got != calls {
				t.Errorf("terraform calls = %s, want %s", got, calls)
			}
			if got := m.app.holder.current.Pins; len(pins) != 1 || !slices.Equal(got, pins) {
				t.Errorf("pins = %q, want %q", got, pins)
			}
		})
	}
}

func TestMovement_GivenAnOpenQuestion_ShouldLeaveItAndTheListAlone(t *testing.T) {
	m := openStateList(t, ones(90))
	m.tap(runeKey('j'), runeKey('j'))
	list := m.screen()
	m.tap(runeKey('d'))
	question := m.screen()
	if !strings.Contains(question, "(y/n)") {
		t.Fatalf("want the question:\n%s", question)
	}
	for _, key := range movementKeys {
		m.tap(key)
		if screen := m.screen(); screen != question {
			t.Errorf("%s changed the question:\n%s", key, screen)
		}
	}
	m.tap(runeKey('n'))
	if screen := m.screen(); screen != list {
		t.Errorf("the list moved under the question:\n%s", screen)
	}
	if len(m.svc.StateRmCalls) != 0 {
		t.Errorf("removed %q, want nothing", m.svc.StateRmCalls)
	}
}

func TestMovement_GivenAnOpenFilter_ShouldKeepItsKeys(t *testing.T) {
	for _, view := range movementViews {
		if !filterable(view) {
			continue
		}
		t.Run(view.name, func(t *testing.T) {
			m := view.open(t, ones(90))
			m.tap(runeKey('/'), runeKey('r'), runeKey('o'), runeKey('w'), tea.KeyMsg{Type: tea.KeyDown})
			open := m.screen()
			for _, key := range []tea.KeyMsg{pageDownKey, pageUpKey, endKey, homeKey} {
				m.tap(key)
				if screen := m.screen(); screen != open {
					t.Errorf("%s changed the filtered list:\n%s", key, screen)
				}
			}
			m.tap(runeKey('g'), runeKey('G'), runeKey('j'), runeKey('k'))
			if screen := m.screen(); !strings.Contains(screen, "/ rowgGjk█") {
				t.Errorf("the letters are not in the filter:\n%s", screen)
			}
		})
	}
}

func TestMovement_WhenTheListReloadsAfterAPage_ShouldKeepTheCursorAsAfterSteps(t *testing.T) {
	for _, view := range movementViews {
		if !slices.Contains([]string{"Plan list", "State list", "Outputs", "Workspaces", "Validate"}, view.name) {
			continue
		}
		t.Run(view.name, func(t *testing.T) {
			paged := view.open(t, ones(90))
			first := view.position(t, paged)
			paged.tap(pageDownKey)
			steps := view.position(t, paged) - first
			if steps < 2 {
				t.Fatalf("PgDn moved by %d", steps)
			}
			paged.tap(tea.KeyMsg{Type: tea.KeyCtrlR})

			stepped := view.open(t, ones(90))
			for range steps {
				stepped.tap(runeKey('j'))
			}
			stepped.tap(tea.KeyMsg{Type: tea.KeyCtrlR})

			if got, want := view.position(t, paged), view.position(t, stepped); got != want {
				t.Errorf("after a page and a reload the cursor is at %d, want %d", got, want)
			}
		})
	}
}

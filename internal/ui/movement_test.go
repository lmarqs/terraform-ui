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
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuichdir "github.com/lmarqs/terraform-ui/plugins/chdir"
	"github.com/muesli/termenv"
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

// sized is a list of one item per size, each of that many labelled rows.
func sized(sizes ...int) [][]string {
	items := make([][]string, len(sizes))
	for i, size := range sizes {
		for line := range size {
			items[i] = append(items[i], rowLabel(i, line))
		}
	}
	return items
}

// ones is a list of n items of one row each.
func ones(n int) [][]string { return sized(slices.Repeat([]int{1}, n)...) }

type movementView struct {
	name string
	// open shows the view on items, each a list of its rows; a view whose items take one
	// row shows the first of each.
	open     func(t *testing.T, items [][]string) movementApp
	position func(t *testing.T, m movementApp) int
	isList   bool
	wraps    bool
	multiRow bool // every row of an item shows, not only its first
}

var movementViews = []movementView{
	{"Plan list", openPlanList, counter, true, true, false},
	{"Plan details", openPlanDetails, counter, false, true, false},
	{"Plan log", openPlanLog, topRow, false, false, false},
	{"State list", openStateList, counter, true, true, false},
	{"State details", openLongStateDetails, counter, false, true, false},
	{"Outputs", openOutputs, counter, true, true, true},
	{"Workspaces", openWorkspaces, counter, true, false, false},
	{"chdir picker", openChdirPicker, markedMember, true, true, false},
	{"Risk list", openRiskList, counter, true, true, false},
	{"Risk details", openRiskDetails, topRow, false, true, false},
	{"Phantom", openPhantoms, counter, true, true, true},
	{"Blast Radius", openBlastRadius, counter, true, true, true},
	{"Validate", openValidate, openedDiagnostic, true, true, true},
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
func attributes(item []string, value any) map[string]any {
	values := map[string]any{}
	for _, row := range item[1:] {
		values[row] = value
	}
	return values
}

func plannedRows(items [][]string) []resourceChange {
	changes := make([]resourceChange, len(items))
	for i, item := range items {
		changes[i] = resourceChange{name: item[0], after: attributes(item, "new")}
	}
	return changes
}

func openPlanList(t *testing.T, items [][]string) movementApp {
	return openMovementView(t, planService(t, plannedRows(items)), "plan")
}

// openPlanWithOutputs lists half of the items as resource changes and the rest as outputs.
func openPlanWithOutputs(t *testing.T, items [][]string) movementApp {
	summary := &sdk.PlanSummary{}
	for i, item := range items {
		if i < len(items)/2 {
			summary.Changes = append(summary.Changes, sdk.PlanChange{Resource: sdk.Resource{Address: item[0]}, Action: sdk.ActionCreate})
		} else {
			summary.Outputs = append(summary.Outputs, sdk.OutputChange{Name: item[0], Action: sdk.ActionCreate})
		}
	}
	return openMovementView(t, &sdktest.MockService{PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
		return summary, nil
	}}, "plan")
}

// detailPlanService plans one change whose details have a row per item: the name, the old
// and the new value of each attribute.
func detailPlanService(t *testing.T, items [][]string) *sdktest.MockService {
	change := resourceChange{name: "web", before: map[string]any{}, after: map[string]any{}}
	for i := 0; i+2 < len(items); i += 3 {
		change.before[items[i][0]], change.after[items[i][0]] = items[i+1][0], items[i+2][0]
	}
	return planService(t, []resourceChange{change})
}

func openPlanDetails(t *testing.T, items [][]string) movementApp {
	m := openMovementView(t, detailPlanService(t, items), "plan")
	m.tap(enterKey)
	return m
}

func openRiskDetails(t *testing.T, items [][]string) movementApp {
	m := openMovementView(t, detailPlanService(t, items), "risk")
	m.tap(enterKey)
	return m
}

func openPlanLog(t *testing.T, items [][]string) movementApp {
	m := openMovementView(t, &sdktest.MockService{PlanFn: func(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
		for _, item := range items {
			_, _ = fmt.Fprintln(opts.Writer, item[0])
		}
		return changes(web), nil
	}}, "plan")
	m.tap(runeKey('l'), runeKey('g'))
	return m
}

func stateRows(items [][]string) *sdktest.MockService {
	return &sdktest.MockService{StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
		listed := []sdk.Resource{}
		for _, item := range items {
			listed = append(listed, sdk.Resource{Address: "terraform_data." + item[0]})
		}
		return listed, nil
	}}
}

func openStateList(t *testing.T, items [][]string) movementApp {
	return openMovementView(t, stateRows(items), "state")
}

func openLongStateDetails(t *testing.T, items [][]string) movementApp {
	m := openMovementView(t, &sdktest.MockService{
		StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) { return resources(web), nil },
		ShowFn: func(context.Context, sdk.InstanceKey, string) (sdk.ResourceDetail, error) {
			lines := make([]string, len(items))
			for i, item := range items {
				lines[i] = item[0]
			}
			return sdk.ResourceDetail{Text: strings.Join(lines, "\n")}, nil
		},
	}, "state")
	m.tap(enterKey)
	return m
}

func openOutputs(t *testing.T, items [][]string) movementApp {
	return openMovementView(t, &sdktest.MockService{OutputFn: func(context.Context) (map[string]sdk.OutputValue, error) {
		outputs := map[string]sdk.OutputValue{}
		for _, item := range items {
			value := strings.Join(slices.Concat([]string{"value"}, item[1:]), "\n")
			outputs[item[0]] = sdk.OutputValue{Name: item[0], Type: "string", Value: value}
		}
		return outputs, nil
	}}, "output")
}

func openWorkspaces(t *testing.T, items [][]string) movementApp {
	names := make([]string, len(items))
	for i, item := range items {
		names[i] = item[0]
	}
	return openMovementView(t, &sdktest.MockService{
		WorkspaceListFn: func(context.Context) ([]string, error) { return names, nil },
	}, "workspace")
}

func openChdirPicker(t *testing.T, items [][]string) movementApp {
	svc := &sdktest.MockService{}
	m := movementApp{newRoutedApp(t, svc, ""), svc}
	members := make([]string, len(items))
	for i, item := range items {
		members[i] = item[0]
	}
	p, _ := m.app.registry.ByID("chdir")
	p.(*tfuichdir.Plugin).SetMembers(members)
	m.visit("chdir")
	m.expect(t, "chdir")
	return m
}

func openRiskList(t *testing.T, items [][]string) movementApp {
	return openMovementView(t, planService(t, plannedRows(items)), "risk")
}

// openPhantoms lists updates whose attributes differ only in null against an absent field.
func openPhantoms(t *testing.T, items [][]string) movementApp {
	planned := make([]resourceChange, len(items))
	for i, item := range items {
		before, after := attributes(item, map[string]any{"note": nil}), attributes(item, map[string]any{})
		before["policy"], after["policy"] = map[string]any{"note": nil}, map[string]any{}
		planned[i] = resourceChange{name: item[0], before: before, after: after}
	}
	m := openMovementView(t, planService(t, planned), "phantom")
	m.expand(items)
	return m
}

func openBlastRadius(t *testing.T, items [][]string) movementApp {
	var planned []resourceChange
	for _, item := range items {
		module := "module." + item[0]
		planned = append(planned, resourceChange{module: module, name: "first", after: map[string]any{}})
		for _, row := range item[1:] {
			planned = append(planned, resourceChange{module: module, name: row, after: map[string]any{}})
		}
	}
	m := openMovementView(t, planService(t, planned), "blastradius")
	// The view lists the largest module first.
	m.expand(slices.SortedStableFunc(slices.Values(items), func(a, b []string) int { return len(b) - len(a) }))
	return m
}

func openValidate(t *testing.T, items [][]string) movementApp {
	m := openMovementView(t, &sdktest.MockService{ValidateFn: func(context.Context) ([]sdk.Diagnostic, error) {
		diagnostics := make([]sdk.Diagnostic, len(items))
		for i, item := range items {
			detail := slices.Concat([]string{fmt.Sprintf("selected %d", i)}, item[1:])
			diagnostics[i] = sdk.Diagnostic{Severity: "error", Summary: item[0], Detail: strings.Join(detail, "\n")}
		}
		return diagnostics, nil
	}}, "validate")
	m.expand(items)
	return m
}

// expand opens every item of more than one row, from the last so that no open item is
// in the cursor's way, and ends on the first item.
func (m movementApp) expand(items [][]string) {
	for range items {
		m.tap(runeKey('j'))
	}
	for _, item := range slices.Backward(items) {
		if len(item) > 1 {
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
	tallSecond := sized(slices.Concat([]int{1, 60}, slices.Repeat([]int{1}, 50))...)
	cases := []struct {
		name  string
		open  func(t *testing.T, items [][]string) movementApp
		items [][]string
	}{
		{"Plan with outputs", openPlanWithOutputs, ones(60)},
		{"Risk, three rows each", openRiskList, sized(slices.Repeat([]int{3}, 30)...)},
		{"Phantom, expanded", openPhantoms, sized(slices.Repeat([]int{3}, 20)...)},
		{"Phantom, one taller than the view", openPhantoms, tallSecond},
		{"Blast Radius, expanded", openBlastRadius, sized(slices.Repeat([]int{4}, 20)...)},
		{"Blast Radius, one taller than the view", openBlastRadius, sized(slices.Concat([]int{60}, slices.Repeat([]int{1}, 50))...)},
		{"Validate, expanded", openValidate, sized(slices.Repeat([]int{4}, 20)...)},
		{"Validate, one taller than the view", openValidate, tallSecond},
		{"Outputs, four rows each", openOutputs, sized(slices.Repeat([]int{4}, 20)...)},
		{"Outputs, one taller than the view", openOutputs, tallSecond},
	}
	for _, view := range movementViews {
		cases = append(cases, struct {
			name  string
			open  func(t *testing.T, items [][]string) movementApp
			items [][]string
		}{view.name, view.open, ones(90)})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := tc.open(t, tc.items)
			seen := m.pageToTheEnd(pageDownKey)
			for i, item := range tc.items {
				for line, label := range item {
					if !seen[label] {
						t.Errorf("no screen showed row %d of item %d", line, i)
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

// cell names one place in the text of an item's row: a row of several cells is wider than
// a terminal of 80 columns and wraps.
func cell(item, row, column int) string { return fmt.Sprintf("r%02dl%02dc%03d", item, row, column) }

var cellPattern = regexp.MustCompile(`r\d\dl\d\dc\d\d\d`)

func wideRow(item, row, cells int) string {
	var text strings.Builder
	for column := range cells {
		text.WriteString(cell(item, row, column))
	}
	return text.String()
}

// mixedItems are rows of one line at 80 columns, then from the 17th on of one or two, and
// in the middle one item taller than the view: by its rows, and by wrapping its first.
func mixedItems() [][]string {
	const oneLine, twoLines, taller = 2, 12, 200
	items := make([][]string, 60)
	for i := range items {
		cells := oneLine
		if i >= 17 && i%4 != 0 {
			cells = twoLines
		}
		items[i] = []string{wideRow(i, 0, cells)}
	}
	items[35][0] = wideRow(35, 0, taller)
	for row := 1; row <= 20; row++ {
		items[35] = append(items[35], wideRow(35, row, 1))
	}
	return items
}

// pageCells presses key until the screen stays the same, and returns the cells shown. An
// unmoved cursor row can look the same once, so it takes three presses.
func (m movementApp) pageCells(key tea.KeyMsg) map[string]bool {
	seen := map[string]bool{}
	for before, same := "", 0; same < 3; m.tap(key) {
		screen := m.screen()
		same++
		if screen != before {
			before, same = screen, 0
		}
		for _, shown := range cellPattern.FindAllString(screen, -1) {
			seen[shown] = true
		}
	}
	return seen
}

// unseenLines returns the first cell of each line that no screen showed. Wrapping can cut
// one cell in two at a line's end, so only two missing in a row are a missing line.
func unseenLines(items [][]string, seen map[string]bool, view movementView, wrapped bool) []string {
	var missing []string
	for _, item := range items {
		if !view.multiRow {
			item = item[:1]
		}
		for _, row := range item {
			cells := cellPattern.FindAllString(row, -1)
			if !wrapped {
				cells = cells[:1]
			}
			for i, c := range cells {
				if !seen[c] && (i == 0 || !seen[cells[i-1]]) {
					missing = append(missing, c)
				}
			}
		}
	}
	return missing
}

func TestMovement_WhenPagingFromEndToEnd_ShouldLeaveNoGapBetweenScreens(t *testing.T) {
	views := append(slices.Clone(movementViews), movementView{name: "Plan with outputs", open: openPlanWithOutputs, wraps: true})
	for _, view := range views {
		for _, height := range []int{24, 12} {
			for _, wrapped := range []bool{false, true} {
				if wrapped && !view.wraps {
					continue
				}
				t.Run(fmt.Sprintf("%s/80x%d/wrap %v", view.name, height, wrapped), func(t *testing.T) {
					items := mixedItems()
					m := view.open(t, items)
					m.drain(m.send(tea.WindowSizeMsg{Width: 80, Height: height}))
					if wrapped {
						m.tap(tea.KeyMsg{Type: tea.KeyCtrlW})
					}

					m.tap(homeKey)
					if missing := unseenLines(items, m.pageCells(pageDownKey), view, wrapped); len(missing) > 0 {
						t.Errorf("PgDn never shows %d places, from %s", len(missing), missing[0])
					}
					m.tap(endKey)
					if missing := unseenLines(items, m.pageCells(pageUpKey), view, wrapped); len(missing) > 0 {
						t.Errorf("PgUp never shows %d places, from %s", len(missing), missing[0])
					}
				})
			}
		}
	}
}

// belowHeader is the screen without the header, which names each App's own directory.
func belowHeader(m movementApp) string {
	screen := m.screen()
	return screen[strings.Index(screen, "Workspace:"):]
}

// Two Apps are on the same tall item, one scrolled inside it: each key must do the same.
func TestMovement_WhenScrolledInsideATallItem_ShouldKeepWhatTheKeysActOn(t *testing.T) {
	keys := map[string]tea.KeyMsg{"Enter": enterKey, "Space": {Type: tea.KeySpace, Runes: []rune{' '}}, "Esc": {Type: tea.KeyEsc}}
	for _, view := range movementViews {
		if !slices.Contains([]string{"Risk list", "Phantom", "Blast Radius"}, view.name) {
			continue
		}
		for name, key := range keys {
			t.Run(view.name+"/"+name, func(t *testing.T) {
				onTallItem := func() movementApp {
					m := view.open(t, mixedItems())
					m.drain(m.send(tea.WindowSizeMsg{Width: 80, Height: 24}))
					m.tap(tea.KeyMsg{Type: tea.KeyCtrlW}, homeKey)
					middle := regexp.MustCompile(`r35l00c05\d`)
					for range mixedItems() {
						if middle.MatchString(m.screen()) {
							return m
						}
						m.tap(runeKey('j'))
					}
					t.Fatalf("the tall item never fills the screen:\n%s", m.screen())
					return m
				}
				still, scrolled := onTallItem(), onTallItem()
				at, calls := counter(t, still), serviceCalls(scrolled.svc)

				scrolled.tap(pageDownKey, runeKey('j'))
				if got := counter(t, scrolled); got != at || strings.Contains(scrolled.screen(), cell(35, 0, 0)) {
					t.Fatalf("the cursor is at %d, want %d with the item's first line above the screen:\n%s", got, at, scrolled.screen())
				}

				still.tap(key, homeKey)
				scrolled.tap(key, homeKey)
				if got, want := belowHeader(scrolled), belowHeader(still); got != want {
					t.Errorf("%s acts on something else after a scroll:\n%s\nwant:\n%s", name, got, want)
				}
				if got := scrolled.app.holder.current.Pins; len(got) != 0 || serviceCalls(scrolled.svc) != calls {
					t.Errorf("pins = %q, terraform calls = %s, want no pin and no new call", got, serviceCalls(scrolled.svc))
				}
			})
		}
	}
}

// selectedLines returns the lines of the screen drawn as selected, without their styles.
func (m movementApp) selectedLines() []string {
	cue, _, _ := strings.Cut(strings.TrimPrefix(sdk.StyleSelected.Render("x"), "\x1b["), "m")
	background := cue[strings.LastIndex(cue, "48;"):]
	var selected []string
	for _, line := range strings.Split(m.app.View(), "\n") {
		if strings.Contains(line, background) {
			selected = append(selected, ansi.Strip(line))
		}
	}
	return selected
}

func TestMovement_WhenScrollingThroughATallItem_ShouldAlwaysShowWhichItemIsSelected(t *testing.T) {
	profile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(profile) })

	for _, view := range movementViews {
		if !view.isList {
			continue
		}
		for _, size := range []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 60, Height: 12}} {
			for _, wrapped := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%dx%d/wrap %v", view.name, size.Width, size.Height, wrapped), func(t *testing.T) {
					m := view.open(t, mixedItems())
					m.drain(m.send(size))
					if wrapped && view.wraps {
						m.tap(tea.KeyMsg{Type: tea.KeyCtrlW})
					}
					m.tap(homeKey)
					for _, key := range []tea.KeyMsg{pageDownKey, pageUpKey} {
						for range 40 {
							m.tap(key)
							selected := m.selectedLines()
							if len(selected) != 1 {
								t.Fatalf("after %s %d lines are drawn as selected, want 1:\n%s", key, len(selected), ansi.Strip(m.app.View()))
							}
							if view.name == "chdir picker" && !strings.Contains(selected[0], "▸ ") {
								t.Fatalf("after %s color alone marks the member: %q", key, selected[0])
							}
						}
					}
				})
			}
		}
	}
}

// tallNamed is one item that wraps taller than the view, whose first line starts with its name.
func tallNamed(name string) []string { return []string{"start" + name + strings.Repeat(name, 300)} }

func TestMovement_WhenAnotherItemTakesTheCursorsPlace_ShouldShowItsStart(t *testing.T) {
	refresh := []tea.KeyMsg{{Type: tea.KeyCtrlR}}
	filter := []tea.KeyMsg{runeKey('/'), runeKey('b'), runeKey('e'), runeKey('r'), {Type: tea.KeyEsc}}
	for _, tc := range []struct {
		view string
		name string
		keys []tea.KeyMsg
	}{
		{"State list", "refresh", refresh},
		{"State list", "filter", filter},
		{"Plan list", "filter", filter},
		{"Outputs", "refresh", refresh},
		{"Outputs", "filter", filter},
		{"Validate", "refresh", refresh},
	} {
		t.Run(tc.view+"/"+tc.name, func(t *testing.T) {
			view := movementViews[slices.IndexFunc(movementViews, func(v movementView) bool { return v.name == tc.view })]
			items := [][]string{tallNamed("apple"), tallNamed("berry")}
			m := view.open(t, items)
			m.drain(m.send(tea.WindowSizeMsg{Width: 80, Height: 24}))
			m.tap(tea.KeyMsg{Type: tea.KeyCtrlW}, homeKey, pageDownKey)
			if strings.Contains(m.screen(), "startapple") {
				t.Fatalf("want the first item scrolled:\n%s", m.screen())
			}

			if tc.name == "refresh" {
				items[0] = tallNamed("berry")
				items[1] = tallNamed("cherry")
			}
			m.tap(tc.keys...)

			if screen := m.screen(); !strings.Contains(screen, "startberry") {
				t.Errorf("the new item starts above the view:\n%s", screen)
			}
		})
	}
}

func TestMovement_GivenALineAboveTheRowsThatIsWiderThanThePane_ShouldPassNoRowUnseen(t *testing.T) {
	long := strings.Repeat("abcdefghij", 17)
	labelled := ones(40)
	for i := range labelled {
		labelled[i][0] += long
	}
	filterWith := func(m movementApp) {
		m.tap(runeKey('/'), tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(long)}, tea.KeyMsg{Type: tea.KeyEsc})
	}
	filtered := func(open func(*testing.T, [][]string) movementApp) func(*testing.T) movementApp {
		return func(t *testing.T) movementApp {
			m := open(t, labelled)
			filterWith(m)
			return m
		}
	}
	for name, open := range map[string]func(*testing.T) movementApp{
		"State filter":   filtered(openStateList),
		"Plan filter":    filtered(openPlanList),
		"Outputs filter": filtered(openOutputs),
		"State details address": func(t *testing.T) movementApp {
			m := openMovementView(t, &sdktest.MockService{
				StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
					return []sdk.Resource{{Address: "terraform_data." + long}}, nil
				},
				ShowFn: func(context.Context, sdk.InstanceKey, string) (sdk.ResourceDetail, error) {
					return sdk.ResourceDetail{Text: strings.Join(slices.Concat(ones(40)...), "\n")}, nil
				},
			}, "state")
			m.tap(enterKey)
			return m
		},
		"Plan details address": func(t *testing.T) movementApp {
			after := attributes(slices.Concat([]string{""}, slices.Concat(ones(40)...)), "new")
			m := openMovementView(t, planService(t, []resourceChange{{name: long, after: after}}), "plan")
			m.tap(enterKey)
			return m
		},
	} {
		for _, size := range []tea.WindowSizeMsg{{Width: 48, Height: 14}, {Width: 80, Height: 10}, {Width: 80, Height: 9}} {
			t.Run(fmt.Sprintf("%s/%dx%d", name, size.Width, size.Height), func(t *testing.T) {
				m := open(t)
				m.drain(m.send(size))
				for _, keys := range [][]tea.KeyMsg{{homeKey, pageDownKey}, {endKey, pageUpKey}} {
					m.tap(keys[0])
					seen := m.pageToTheEnd(keys[1])
					for item := range labelled {
						if !seen[rowLabel(item, 0)] {
							t.Errorf("%s never shows %s", keys[1], rowLabel(item, 0))
						}
					}
				}
				if t.Failed() {
					t.Logf("the last screen:\n%s", m.screen())
				}
			})
		}
	}
}

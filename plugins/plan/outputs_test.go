package plan

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func newOutputsPlugin(changes []sdk.PlanChange, outputs ...string) *Plugin {
	return newSectionsPlugin(changes, outputs)
}

func newSectionsPlugin(changes []sdk.PlanChange, outputs []string, invocations ...sdk.ActionInvocation) *Plugin {
	summary := &sdk.PlanSummary{Changes: changes, Invocations: invocations}
	for _, name := range outputs {
		summary.Outputs = append(summary.Outputs, sdk.OutputChange{Name: name, Action: sdk.ActionUpdate})
	}
	p := newTestPlugin(&sdktest.MockService{})
	p.Update(PlanResultMsg{Summary: summary})
	return p
}

func twoChanges() []sdk.PlanChange {
	return []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_instance.a"}, Action: sdk.ActionCreate},
		{Resource: sdk.Resource{Address: "aws_instance.b"}, Action: sdk.ActionUpdate},
	}
}

// assertCursor checks the counter and the resource the keys act on, "" being none.
func assertCursor(t *testing.T, p *Plugin, step string, position, navigable int, address string) {
	t.Helper()
	gotPosition, gotNavigable := p.CursorPosition()
	got := ""
	if change := p.SelectedChange(); change != nil {
		got = change.Resource.Address
	}
	if gotPosition != position || gotNavigable != navigable || got != address || (p.list.CursorNode() == nil) != (address == "") {
		t.Errorf("%s: cursor = [%d/%d] on %q, want [%d/%d] on %q", step, gotPosition, gotNavigable, got, position, navigable, address)
	}
}

func TestPlugin_Cursor_GivenResourcesAndOutputs_ShouldMoveThroughBoth(t *testing.T) {
	p := newOutputsPlugin(twoChanges(), "one", "two")
	assertCursor(t, p, "start", 1, 4, "aws_instance.a")
	for _, step := range []struct {
		key      string
		position int
		address  string
	}{
		{"j", 2, "aws_instance.b"},
		{"j", 3, ""},
		{"j", 4, ""},
		{"j", 4, ""},
		{"k", 3, ""},
		{"k", 2, "aws_instance.b"},
		{"k", 1, "aws_instance.a"},
		{"G", 4, ""},
		{"g", 1, "aws_instance.a"},
	} {
		pressKeys(p, step.key)
		assertCursor(t, p, step.key, step.position, 4, step.address)
	}

	pressKeys(p, "G")
	p.list.SetFilter("+")
	assertCursor(t, p, "after a filter change", 1, 3, "aws_instance.a")
}

func TestPlugin_Cursor_GivenOnlyOutputs_ShouldStartOnTheFirst(t *testing.T) {
	p := newOutputsPlugin(nil, "one", "two")
	for _, step := range []struct {
		key      string
		position int
	}{{"", 1}, {"k", 1}, {"j", 2}, {"k", 1}, {"G", 2}, {"g", 1}} {
		pressKeys(p, step.key)
		assertCursor(t, p, step.key, step.position, 2, "")
	}
}

func TestPlugin_Cursor_GivenNoOutputs_ShouldStayOnResources(t *testing.T) {
	p := newOutputsPlugin(twoChanges())
	pressKeys(p, "Gj")
	assertCursor(t, p, "Gj", 2, 2, "aws_instance.b")
}

func TestPlugin_View_GivenAFilterMatchingNoResource_ShouldKeepTheOutputs(t *testing.T) {
	p := newOutputsPlugin(twoChanges(), "one")
	p.list.SetFilter("-")

	view := ansi.Strip(p.View(80, 20))
	for _, want := range []string{"No matching changes.", "Changes to Outputs:", "~ one", "1 output to change"} {
		if !strings.Contains(view, want) {
			t.Errorf("View() is missing %q:\n%s", want, view)
		}
	}
	assertCursor(t, p, "no resource matches", 1, 1, "")
}

func TestPlugin_View_GivenANote_ShouldPutItAfterTheRiskAndPhantomMarkers(t *testing.T) {
	change := sdk.PlanChange{Resource: sdk.Resource{Address: "aws_instance.gone"}, Action: sdk.ActionUpdate, Risk: sdk.RiskHigh, IsPhantom: true, ImportID: "abc-123"}
	for _, treeMode := range []bool{false, true} {
		p := newOutputsPlugin([]sdk.PlanChange{change})
		classifyAsChangeRisk(p, change)
		if treeMode {
			pressList(p, tea.KeyCtrlT)
		}

		view := ansi.Strip(p.View(120, 20))
		if want := "~ aws_instance.gone [HIGH] (phantom) (imported from abc-123)"; !strings.Contains(view, want) {
			t.Errorf("treeMode=%v: View() is missing %q:\n%s", treeMode, want, view)
		}
	}
}

func TestPlugin_Inspect_GivenAChangeWithoutEffects_ShouldAddNoEffectLine(t *testing.T) {
	p := newOutputsPlugin(twoChanges())
	p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})

	view := ansi.Strip(p.View(80, 20))
	for _, label := range []string{"Effect:", "Moved:", "Import:"} {
		if strings.Contains(view, label) {
			t.Errorf("View() has %q:\n%s", label, view)
		}
	}
}

func TestPlugin_View_GivenOutputs_ShouldDrawThemUnderTheResourcesByNameAndAction(t *testing.T) {
	for name, tc := range map[string]struct {
		changes []sdk.PlanChange
		want    []string
	}{
		"with resources": {twoChanges(), []string{"aws_instance.b", "", "Changes to Outputs:", "  ~ one", "  ~ two"}},
		"outputs only":   {nil, []string{"Changes to Outputs:", "  ~ one", "  ~ two"}},
	} {
		p := newOutputsPlugin(tc.changes, "one", "two")
		pressKeys(p, "G")

		lines := strings.Split(ansi.Strip(p.View(80, 20)), "\n")
		for i := range lines {
			lines[i] = strings.TrimRight(lines[i], " ")
		}
		if want := strings.Join(tc.want, "\n"); !strings.Contains(strings.Join(lines, "\n"), want) {
			t.Errorf("%s: View() is missing %q:\n%s", name, want, strings.Join(lines, "\n"))
		}
	}
}

func TestPlugin_Inspect_GivenForgetMoveOrImport_ShouldSayWhatHappens(t *testing.T) {
	for _, tc := range []struct {
		change sdk.PlanChange
		want   string
	}{
		{sdk.PlanChange{Action: sdk.ActionForget}, "Effect:   will no longer be managed by Terraform, but will not be destroyed"},
		{sdk.PlanChange{Action: sdk.ActionMove, PreviousAddress: "aws_instance.old"}, "Moved:    from aws_instance.old"},
		{sdk.PlanChange{Action: sdk.ActionImport, ImportID: "abc-123"}, "Import:   from abc-123"},
	} {
		tc.change.Resource.Address = "aws_instance.a"
		p := newOutputsPlugin([]sdk.PlanChange{tc.change})

		p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})

		if view := ansi.Strip(p.View(100, 20)); !strings.Contains(view, tc.want) {
			t.Errorf("%s: View() is missing %q:\n%s", tc.change.Action, tc.want, view)
		}
	}
}

func TestPlugin_View_GivenAShortPane_WhenTheCursorIsBackOnTheFirstOutput_ShouldShowTheHeading(t *testing.T) {
	p := newOutputsPlugin(nil, strings.Split("a b c d e f g h i j k l", " ")...)
	pressKeys(p, "G")
	if view := ansi.Strip(p.View(80, 12)); strings.Contains(view, "Changes to Outputs:") {
		t.Fatalf("setup: the heading did not scroll away:\n%s", view)
	}

	pressKeys(p, "g")

	if view := ansi.Strip(p.View(80, 12)); !strings.Contains(view, "Changes to Outputs:") {
		t.Errorf("want the heading over the first output:\n%s", view)
	}
}

func TestPlugin_View_GivenAShortPane_WhenTheCursorIsBackOnTheFirstOutput_ShouldShowTheHeadingUnderTheResources(t *testing.T) {
	p := newOutputsPlugin(twoChanges(), strings.Split("a b c d e f g h i j k l", " ")...)
	pressKeys(p, "G")
	p.View(80, 12)

	for range 11 {
		pressKeys(p, "k")
	}

	if view := ansi.Strip(p.View(80, 12)); !strings.Contains(view, "Changes to Outputs:\n") && !strings.Contains(view, "Changes to Outputs: ") {
		t.Errorf("want the heading over the first output:\n%s", view)
	}
}

func TestPlugin_View_GivenFewerRowsThanItsParts_ShouldGiveUpTheListThenTheSummaryThenTheActions(t *testing.T) {
	changes := twoChanges()
	const narrow = 24
	for _, tc := range []struct {
		height  int
		want    []string
		missing []string
	}{
		{4, []string{"aws_instance.a", "Plan: 1 to add, 1 to", "change", "e edit"}, []string{"aws_instance.b"}},
		{3, []string{"aws_instance.a", "Plan: 1 to add, 1 to", "e edit"}, []string{"change"}},
		{2, []string{"aws_instance.a", "e edit"}, []string{"Plan:"}},
		{1, []string{"aws_instance.a"}, []string{"Plan:", "e edit"}},
	} {
		p := newOutputsPlugin(changes)
		p.summary.ToCreate, p.summary.ToUpdate = 1, 1

		view := ansi.Strip(p.View(narrow, tc.height))

		if got := strings.Count(view, "\n") + 1; got != tc.height {
			t.Errorf("height %d: drew %d rows:\n%s", tc.height, got, view)
		}
		for _, want := range tc.want {
			if !strings.Contains(view, want) {
				t.Errorf("height %d: missing %q:\n%s", tc.height, want, view)
			}
		}
		for _, not := range tc.missing {
			if strings.Contains(view, not) {
				t.Errorf("height %d: has %q:\n%s", tc.height, not, view)
			}
		}
	}
}

func invocations(count int) []sdk.ActionInvocation {
	list := make([]sdk.ActionInvocation, count)
	for i := range list {
		list[i] = sdk.ActionInvocation{Address: fmt.Sprintf("action.local_command.n%d", i)}
	}
	return list
}

func trimmedView(p *Plugin, width, height int) string {
	lines := strings.Split(ansi.Strip(p.View(width, height)), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.Join(lines, "\n")
}

func TestPlugin_View_GivenInvocations_ShouldDrawThemLastWithTheirTrigger(t *testing.T) {
	hello := sdk.ActionInvocation{Address: "action.local_command.hello", Trigger: "AfterCreate of terraform_data.a"}
	asked := sdk.ActionInvocation{Address: "action.local_command.bye"}
	rows := []string{"Actions to invoke:", "  action.local_command.hello (AfterCreate of terraform_data.a)", "  action.local_command.bye\n"}
	for name, tc := range map[string]struct {
		changes []sdk.PlanChange
		outputs []string
		want    []string
	}{
		"with resources": {twoChanges(), nil, append([]string{"aws_instance.b", ""}, rows...)},
		"with outputs":   {twoChanges(), []string{"one"}, append([]string{"aws_instance.b", "", "Changes to Outputs:", "  ~ one", ""}, rows...)},
		"alone":          {nil, nil, rows},
	} {
		p := newSectionsPlugin(tc.changes, tc.outputs, hello, asked)

		view := trimmedView(p, 80, 20)

		if want := strings.Join(tc.want, "\n"); !strings.Contains(view, want) {
			t.Errorf("%s: View() is missing %q:\n%s", name, want, view)
		}
		if strings.Contains(view, "up-to-date") {
			t.Errorf("%s: View() says up-to-date:\n%s", name, view)
		}
	}
}

func TestPlugin_Cursor_GivenOutputsAndInvocations_ShouldReachEveryRowAndActOnNone(t *testing.T) {
	p := newSectionsPlugin(twoChanges(), []string{"one"}, invocations(2)...)
	assertCursor(t, p, "start", 1, 5, "aws_instance.a")

	pressKeys(p, "G")
	assertCursor(t, p, "G", 5, 5, "")
	if view := ansi.Strip(p.View(80, 20)); strings.Contains(view, "taint") {
		t.Errorf("View() offers taint on an invocation:\n%s", view)
	}
	for _, key := range []string{"e", "t", "T", " "} {
		if cmd := pressKeys(p, key); cmd != nil {
			t.Errorf("%q on an invocation returned %#v", key, cmd())
		}
	}
	p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !p.listOnTop() {
		t.Error("enter on an invocation left the list")
	}
}

func TestPlugin_GivenOnlyInvocations_ShouldOfferApplyAndExitTwo(t *testing.T) {
	p := newSectionsPlugin(nil, nil, invocations(1)...)

	assertCursor(t, p, "start", 1, 1, "")
	view := ansi.Strip(p.View(80, 20))
	for _, want := range []string{"Plan: 1 action to invoke", "a apply", "A auto-apply"} {
		if !strings.Contains(view, want) {
			t.Errorf("View() is missing %q:\n%s", want, view)
		}
	}
	if !p.offersApply() {
		t.Error("offersApply() = false, want true")
	}
	if code := p.ExitCode(); code != 2 {
		t.Errorf("ExitCode() = %d, want 2", code)
	}
}

func TestPlugin_View_GivenAFilterMatchingNoResource_ShouldKeepTheInvocations(t *testing.T) {
	for name, outputs := range map[string][]string{"alone": nil, "with outputs": {"one"}} {
		p := newSectionsPlugin(twoChanges(), outputs, invocations(1)...)
		p.list.SetFilter("-")

		view := ansi.Strip(p.View(80, 20))

		for _, want := range []string{"No matching changes.", "Actions to invoke:", "action.local_command.n0", "1 action to invoke"} {
			if !strings.Contains(view, want) {
				t.Errorf("%s: View() is missing %q:\n%s", name, want, view)
			}
		}
		assertCursor(t, p, name, 1, len(outputs)+1, "")
	}
}

func TestPlugin_View_GivenAShortPane_WhenTheCursorIsBackOnTheFirstOfASection_ShouldShowItsHeading(t *testing.T) {
	const count = 12
	names := strings.Split("a b c d e f g h i j k l", " ")
	for _, tc := range []struct {
		name    string
		changes []sdk.PlanChange
		outputs []string
		heading string
		first   string
		back    int
		filter  string
	}{
		{"invocations alone", nil, nil, "Actions to invoke:", "action.local_command.n0", count - 1, ""},
		{"invocations under resources", twoChanges(), nil, "Actions to invoke:", "action.local_command.n0", count - 1, ""},
		{"invocations under outputs", twoChanges(), names, "Actions to invoke:", "action.local_command.n0", count - 1, ""},
		{"outputs over invocations", twoChanges(), names, "Changes to Outputs:", "~ a", 2*count - 1, ""},
		{"invocations under no matching change", twoChanges(), nil, "Actions to invoke:", "action.local_command.n0", count - 1, "-"},
		{"invocations under outputs and no matching change", twoChanges(), names, "Actions to invoke:", "action.local_command.n0", count - 1, "-"},
		{"outputs under no matching change", twoChanges(), names, "Changes to Outputs:", "~ a", 2*count - 1, "-"},
	} {
		p := newSectionsPlugin(tc.changes, tc.outputs, invocations(count)...)
		p.list.SetFilter(tc.filter)
		pressKeys(p, "G")
		if view := ansi.Strip(p.View(80, 12)); strings.Contains(view, tc.heading) {
			t.Fatalf("%s: setup: the heading did not scroll away:\n%s", tc.name, view)
		}

		for range tc.back {
			pressKeys(p, "k")
			p.View(80, 12)
		}

		view := ansi.Strip(p.View(80, 12))
		if !strings.Contains(view, tc.heading) || !strings.Contains(view, tc.first) {
			t.Errorf("%s: want %q over %q:\n%s", tc.name, tc.heading, tc.first, view)
		}
	}
}

// newDriftPlugin shows a refresh-only run that found every address deleted.
func newDriftPlugin(t *testing.T, addresses ...string) *Plugin {
	t.Helper()
	summary := &sdk.PlanSummary{}
	for _, address := range addresses {
		summary.Drift = append(summary.Drift, sdk.DriftChange{Address: address, Action: sdk.ActionDelete})
	}
	svc, _ := modeService(summary)
	return drainActivate(t, newTestPlugin(svc), Input{Mode: refreshOnlyMode})
}

func TestPlanView_GivenDrift_ShouldListItInItsOwnSection(t *testing.T) {
	p := newDriftPlugin(t, "local_file.a")

	view := trimmedView(p, 80, 20)

	for _, want := range []string{"Changed outside Terraform:\n  - local_file.a\n", "Plan: 1 changed outside Terraform [refresh-only]\n", "a apply", "A auto-apply"} {
		if !strings.Contains(view, want) {
			t.Errorf("View() is missing %q:\n%s", want, view)
		}
	}
	for _, not := range []string{"No changes", "taint", "edit", "Overall risk"} {
		if strings.Contains(view, not) {
			t.Errorf("View() has %q:\n%s", not, view)
		}
	}
	assertCursor(t, p, "start", 1, 1, "")
}

func TestPlanView_GivenDriftAndOutputs_ShouldPutTheDriftFirst(t *testing.T) {
	p := newDriftPlugin(t, "local_file.a", "local_file.b")
	p.summary.Outputs = []sdk.OutputChange{{Name: "one", Action: sdk.ActionUpdate}}
	p.showPlan(p.summary)

	view := trimmedView(p, 80, 20)

	if want := "Changed outside Terraform:\n  - local_file.a\n  - local_file.b\n\nChanges to Outputs:\n  ~ one\n"; !strings.Contains(view, want) {
		t.Errorf("View() is missing %q:\n%s", want, view)
	}
	pressKeys(p, "G")
	assertCursor(t, p, "G", 3, 3, "")
}

func TestPlanView_GivenMoreDriftThanRows_ShouldReachEveryRowAndTheHeading(t *testing.T) {
	addresses := make([]string, 12)
	for i := range addresses {
		addresses[i] = fmt.Sprintf("local_file.n%02d", i)
	}
	p := newDriftPlugin(t, addresses...)
	p.View(80, 12)

	pressKeys(p, "G")
	if view := ansi.Strip(p.View(80, 12)); !strings.Contains(view, "local_file.n11") || strings.Contains(view, driftHeading) {
		t.Fatalf("want the last row and the heading scrolled away:\n%s", view)
	}
	pressKeys(p, "g")

	if view := ansi.Strip(p.View(80, 12)); !strings.Contains(view, driftHeading) || !strings.Contains(view, "local_file.n00") {
		t.Errorf("want the heading over the first row:\n%s", view)
	}
}

func TestPlanView_GivenDriftAndAKeyForARow_ShouldActOnNothing(t *testing.T) {
	p := newDriftPlugin(t, "local_file.a")
	before := p.View(80, 20)

	for _, key := range []string{"e", "t", "T", " ", "i", "/"} {
		if cmd := pressKeys(p, key); cmd != nil {
			t.Errorf("%q returned %#v", key, cmd())
		}
		if after := p.View(80, 20); after != before {
			t.Errorf("%q did something:\n%s", key, after)
		}
	}
}

func TestPlan_GivenDriftWithAnEscapeCharacter_ShouldPrintItEscaped(t *testing.T) {
	p := newDriftPlugin(t, "local_file.a[\"\x1b[2J\"]")
	const escaped = `- local_file.a["\x1b[2J"]`

	stdout, _ := p.Stdout()

	for where, text := range map[string]string{"View()": p.View(80, 20), "Stdout()": string(stdout)} {
		if !strings.Contains(ansi.Strip(text), escaped) || strings.Contains(text, "\x1b[2J") {
			t.Errorf("%s should print %q: %q", where, escaped, text)
		}
	}
}

package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/internal/riskassess"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiapply "github.com/lmarqs/terraform-ui/plugins/apply"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
)

func confirmAddresses(n int, name string) []string {
	addresses := make([]string, n)
	for i := range addresses {
		addresses[i] = fmt.Sprintf("null_resource.%s%02d", name, i)
	}
	return addresses
}

// newPromptApp returns an App of the given size with the addresses pinned in
// State and the confirmation of the batch action open.
func newPromptApp(t *testing.T, standalone bool, action string, addresses []string, width, height int) *appDriver {
	t.Helper()
	list := viewCase{"state", tfuistate.New, tfuistate.StateListMsg{Resources: resources(addresses...)}}
	d, _ := newListApp(t, list, standalone)
	d.send(tea.WindowSizeMsg{Width: width, Height: height})
	d.pin(addresses...)
	d.key('!')
	// Taint needs a second round: the request, then the plugin's prompt.
	for cmd := d.key(rune(action[0])); cmd != nil && !d.app.input.isOpen(); {
		cmd = d.follow(cmd)
	}
	if !d.app.input.isOpen() {
		t.Fatalf("!%s should open a prompt", action)
	}
	return d
}

// newRowPromptApp returns an App of the given size that asks to remove address, the
// row under the cursor. Its question names the address whole however long it is.
func newRowPromptApp(t *testing.T, standalone bool, address string, width, height int) *appDriver {
	t.Helper()
	list := viewCase{"state", tfuistate.New, tfuistate.StateListMsg{Resources: resources(address)}}
	d, _ := newListApp(t, list, standalone)
	d.send(tea.WindowSizeMsg{Width: width, Height: height})
	d.follow(d.key('d'))
	if !d.app.input.isOpen() {
		t.Fatal("d should open a prompt")
	}
	return d
}

// assertDrawn checks that the view fits the terminal and holds every text.
// BubbleTea drops the top rows of a taller view.
func assertDrawn(t *testing.T, a App, texts ...string) {
	t.Helper()
	view := ansi.Strip(a.View())
	if got := lipgloss.Height(view); got > a.height {
		t.Errorf("view is %d rows on a terminal of %d:\n%s", got, a.height, view)
	}
	for _, text := range texts {
		if !strings.Contains(view, text) {
			t.Errorf("view should show %q:\n%s", text, view)
		}
	}
}

func forEachLayout(t *testing.T, test func(t *testing.T, standalone bool)) {
	t.Helper()
	for _, standalone := range []bool{false, true} {
		t.Run(fmt.Sprintf("standalone=%t", standalone), func(t *testing.T) { test(t, standalone) })
	}
}

func TestApp_View_GivenABatchPrompt_ShouldShowTheQuestionAndItsAnswerKeys(t *testing.T) {
	long := confirmAddresses(10, strings.Repeat("long_name_", 8))
	tests := []struct {
		name      string
		action    string
		addresses []string
		height    int
		texts     []string
	}{
		{"remove 50", "d", confirmAddresses(50, "r"), 24, []string{"Remove 50 resources from state?", "null_resource.r17", "and 32 more, marked as pinned in the list (y/n)"}},
		{"taint 50", "t", confirmAddresses(50, "r"), 24, []string{"Taint 50 resources? (will recreate on next apply)", "null_resource.r17", "and 32 more, marked as pinned in the list (y/n)"}},
		{"remove 50 on a short terminal", "d", confirmAddresses(50, "r"), 12, []string{"Remove 50 resources from state?", "null_resource.r05", "and 44 more, marked as pinned in the list (y/n)"}},
		{"taint 50 on a short terminal", "t", confirmAddresses(50, "r"), 12, []string{"Taint 50 resources?", "null_resource.r05", "and 44 more, marked as pinned in the list (y/n)"}},
		{"long addresses", "d", long, 24, []string{"Remove 10 resources from state?", "(y/n)"}},
		{"long addresses on a short terminal", "d", long, 12, []string{"Remove 10 resources from state?", "(y/n)"}},
	}
	forEachLayout(t, func(t *testing.T, standalone bool) {
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				d := newPromptApp(t, standalone, tt.action, tt.addresses, 80, tt.height)

				assertDrawn(t, d.app, tt.texts...)
			})
		}
	})
}

// The cursor follows "(y/n)" and can wrap onto a row of its own.
func TestApp_View_GivenAnyAddressLength_ShouldShowTheAnswerKeys(t *testing.T) {
	forEachLayout(t, func(t *testing.T, standalone bool) {
		for length := 40; length <= 320; length++ {
			d := newRowPromptApp(t, standalone, "null_resource."+strings.Repeat("n", length), 80, 8)

			if view := ansi.Strip(d.app.View()); !strings.Contains(view, "(y/n)") {
				t.Errorf("with %d extra cells the view should show (y/n):\n%s", length, view)
			}
		}
	})
}

var longAddress = "null_resource." + strings.Repeat("n", 900)

// Below the chrome plus three rows the view is taller than the terminal, so the
// prompt has to be its bottom rows.
func TestApp_View_GivenATerminalShorterThanTheChrome_ShouldEndWithThePrompt(t *testing.T) {
	forEachLayout(t, func(t *testing.T, standalone bool) {
		rows := 3 + 3 // header, prompt
		if standalone {
			rows = 1 + 2 + 1 + 3 // header, blank rows, content, prompt
		}
		for _, height := range []int{1, 4, 6} {
			d := newRowPromptApp(t, standalone, longAddress, 80, height)

			lines := strings.Split(ansi.Strip(d.app.View()), "\n")
			if len(lines) != rows {
				t.Errorf("height %d: view is %d rows, want %d:\n%s", height, len(lines), rows, strings.Join(lines, "\n"))
			}
			for i, want := range []string{"Remove", "…", "(y/n)"} {
				if got := lines[len(lines)-3+i]; !strings.Contains(got, want) {
					t.Errorf("height %d: bottom row %d = %q, want %q", height, i, got, want)
				}
			}
		}
	})
}

func TestApp_View_GivenAPromptAndACommandError_ShouldShowBoth(t *testing.T) {
	wrapped := "Plan is running — press :q! to force-quit (blocked: " + strings.Repeat("terraform holds the state lock, ", 3) + "end)"
	forEachLayout(t, func(t *testing.T, standalone bool) {
		for _, height := range []int{24, 12} {
			t.Run(fmt.Sprint(height), func(t *testing.T) {
				d := newPromptApp(t, standalone, "d", confirmAddresses(50, "r"), 80, height)
				d.app.commandError = wrapped

				assertDrawn(t, d.app, "Plan is running", "end)", "Remove 50 resources from state?", "(y/n)")
			})
		}
	})
}

// A content height of zero is no limit to lipgloss, so a status bar of several
// rows must not take the content's last one.
func TestApp_View_GivenAWrappedCommandErrorOnAShortTerminal_ShouldKeepTheContentClipped(t *testing.T) {
	const errorRows = 2
	forEachLayout(t, func(t *testing.T, standalone bool) {
		want := 3 + 2 + 1 + errorRows // header, borders, content, error
		if standalone {
			want = 7
		}
		d, _ := newListApp(t, stateView, standalone)
		d.send(tea.WindowSizeMsg{Width: 40, Height: 7})
		d.app.commandError = "Plan is running — press :q! to force-quit (blocked: quit)"

		view := ansi.Strip(d.app.View())

		if got := lipgloss.Height(view); got != want {
			t.Errorf("view is %d rows, want %d:\n%s", got, want, view)
		}
		if !strings.Contains(view, "Plan is running") {
			t.Errorf("view should show the error:\n%s", view)
		}
	})
}

// A question that takes the rows of the content frame replaces it, so the header
// stays and no row of the question is lost.
func TestApp_View_GivenAPromptOfAnyHeight_ShouldKeepTheHeaderAndEveryRow(t *testing.T) {
	forEachLayout(t, func(t *testing.T, standalone bool) {
		for names := 2; names <= 19; names++ {
			addresses := confirmAddresses(names, "r")
			d := newPromptApp(t, standalone, "d", addresses, 80, 24)

			assertDrawn(t, d.app, append(addresses, fmt.Sprintf("Remove %d resources from state?", names), "(y/n)")...)
			if got := lipgloss.Height(d.app.View()); !standalone && got != 24 {
				t.Errorf("%d names: view is %d rows, want 24:\n%s", names, got, ansi.Strip(d.app.View()))
			}
			if header := strings.SplitN(ansi.Strip(d.app.View()), "\n", 2)[0]; !strings.Contains(header, "Project:") && !strings.Contains(header, "tfui") {
				t.Errorf("%d names: first row = %q, want the header", names, header)
			}
		}
	})
}

func TestApp_View_GivenAnElidedPrompt_ShouldAlignTheElisionWithTheQuestion(t *testing.T) {
	forEachLayout(t, func(t *testing.T, standalone bool) {
		d := newRowPromptApp(t, standalone, longAddress, 80, 12)

		var question, elision string
		for _, line := range strings.Split(ansi.Strip(d.app.View()), "\n") {
			switch {
			case strings.HasPrefix(strings.TrimSpace(line), "Remove"):
				question = line
			case strings.TrimSpace(line) == "…":
				elision = line
			}
		}

		if got, want := strings.Index(elision, "…"), strings.Index(question, "Remove"); got != want {
			t.Errorf("… is in column %d, want %d as the question", got, want)
		}
		if got := lipgloss.Width(elision); got != 80 {
			t.Errorf("the … row is %d cells wide, want 80 as the other prompt rows", got)
		}
	})
}

// newConfirmApp returns an App of 80x24 on the review of a targeted plan that
// deletes aws_db_instance.database, and the assessment of that plan, not delivered.
// Standalone it is the program `tfui apply` runs.
func newConfirmApp(t *testing.T, standalone bool) (d *appDriver, assessed tea.Msg) {
	t.Helper()
	svc := newMockService("default", nil)
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{Keybinding: "p"})
	registry.RegisterFactory("apply", tfuiapply.New, plugin.PluginMeta{Keybinding: "a"})
	registry.Build(svc, nil)
	var sc *StandaloneConfig
	if standalone {
		sc = &StandaloneConfig{PluginID: "apply", EntryID: "plan", Activate: func(p sdk.Plugin) tea.Cmd {
			return p.(*tfuiplan.Plugin).Activate(tfuiplan.Input{Targets: []string{"aws_db_instance.database"}})
		}}
	}
	app := NewApp(config.Config{Dir: t.TempDir()}, svc, registry, nil, sc)
	app.Init()
	d = &appDriver{app}
	d.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	if standalone {
		d.send(workspaceLoadedMsg{workspace: sdk.WorkspaceDefault})
	} else {
		d.pin("aws_db_instance.database")
		d.key('p')
	}
	if p := d.app.ActivePlugin(); p == nil || p.ID() != "plan" || !p.(*tfuiplan.Plugin).Busy() {
		t.Fatalf("setup: active plugin = %v, want Plan running its plan", p)
	}

	for _, msg := range flatten(d.send(tfuiplan.PlanResultMsg{Summary: databaseDeletion()})) {
		if _, ok := msg.(riskassess.Result); ok {
			assessed = msg
			continue
		}
		deliver(&d.app, msg)
	}
	if assessed == nil {
		t.Fatal("setup: Plan requested no assessment")
	}
	return d, assessed
}

// databaseDeletion returns a plan that deletes aws_db_instance.database and
// updates aws_sqs_queue.jobs, with the evidence that assesses it.
func databaseDeletion() *sdk.PlanSummary {
	summary := reviewedRiskSummary()
	summary.ToUpdate, summary.ToDelete = 1, 1
	summary.Changes = []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "aws_db_instance.database"}, Action: sdk.ActionDelete},
		{Resource: sdk.Resource{Address: "aws_sqs_queue.jobs"}, Action: sdk.ActionUpdate},
	}
	queue := summary.PolicyEvidence.Resources[0]
	input := *queue.Input
	queue.Address, queue.Actions, queue.Input = "aws_sqs_queue.jobs", []string{"update"}, &input
	input.Resource.Address, input.Resource.Type, input.Resource.Name = "aws_sqs_queue.jobs", "aws_sqs_queue", "jobs"
	input.Change.Actions = queue.Actions
	summary.PolicyEvidence.Resources = append(summary.PolicyEvidence.Resources, queue)
	return summary
}

// viewRow returns the row of the view that holds text, without its margins.
func viewRow(t *testing.T, a App, text string) string {
	t.Helper()
	view := ansi.Strip(a.View())
	for _, row := range strings.Split(view, "\n") {
		if strings.Contains(row, text) {
			return strings.Trim(row, " │")
		}
	}
	t.Fatalf("no row of the view holds %q:\n%s", text, view)
	return ""
}

func TestApplyConfirmation_GivenAnAssessedPlan_ShouldShowWhatPlansListShowed(t *testing.T) {
	forEachLayout(t, func(t *testing.T, standalone bool) {
		d, assessed := newConfirmApp(t, standalone)
		deliver(&d.app, assessed)
		summary, risk := viewRow(t, d.app, "Plan: "), viewRow(t, d.app, "Overall risk: ")
		if !strings.Contains(summary, "[targeted]") {
			t.Fatalf("setup: Plan's summary %q is not marked targeted", summary)
		}

		d.follow(d.key('a'))

		assertDrawn(t, d.app, "Are you sure you want to apply these changes?", "Destroys or replaces:", "aws_db_instance.database", "[y]es / [n]o")
		if got := viewRow(t, d.app, "Plan: "); got != summary {
			t.Errorf("summary = %q, want %q as Plan's list", got, summary)
		}
		if got := viewRow(t, d.app, "Overall risk: "); got != risk {
			t.Errorf("risk = %q, want %q as Plan's list", got, risk)
		}
		if view := ansi.Strip(d.app.View()); strings.Contains(view, "aws_sqs_queue.jobs") {
			t.Errorf("the confirmation lists an update as destroyed:\n%s", view)
		}
	})
}

// These changes are none of add, change, destroy or replace, so the confirmation has
// to count them, or a plan of nothing else reads as empty.
func TestApplyConfirmation_GivenAPlanWithOnlyOneOtherEffect_ShouldCountItAsPlanDoes(t *testing.T) {
	for _, tc := range []struct{ name, doc, count string }{
		{"forget", effectsDoc([]string{forgetResource}), "Plan: 1 to forget"},
		{"move", effectsDoc([]string{moveResource}), "Plan: 1 to move"},
		{"import", effectsDoc([]string{importResource}), "Plan: 1 to import"},
		{"output", effectsDoc(nil, plainOutput), "Plan: 1 output to change"},
		{"all", effectsDoc([]string{forgetResource, moveResource, importResource}, plainOutput, sensitiveOutput), "Plan: 1 to import, 1 to move, 1 to forget, 2 outputs to change"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := openEffectsPlan(t, tc.doc)
			reviewed := viewRow(t, s.app, "Plan: ")

			s.press("a")

			assertDrawn(t, s.app, "Are you sure you want to apply these changes?", "[y]es / [n]o")
			if got := viewRow(t, s.app, "Plan: "); got != tc.count || got != reviewed {
				t.Errorf("summary = %q, want %q as Plan's list, which shows %q", got, tc.count, reviewed)
			}
			for _, wrong := range []string{"no changes", "No changes", "Destroys or replaces:", "s3cr3t"} {
				if screen := s.screen(); strings.Contains(screen, wrong) {
					t.Errorf("the confirmation shows %q:\n%s", wrong, screen)
				}
			}

			s.press("y")
			s.assertAppliesReviewedPlan(t)
		})
	}
}

func TestApplyConfirmation_WhenTheRiskArrivesLate_ShouldNotChange(t *testing.T) {
	forEachLayout(t, func(t *testing.T, standalone bool) {
		d, assessed := newConfirmApp(t, standalone)
		d.follow(d.key('a'))
		assertDrawn(t, d.app, "Risk not assessed yet")
		plan, _ := d.app.registry.ByID("plan")
		before := d.app.View()

		deliver(&d.app, assessed)

		if plan.(*tfuiplan.Plugin).Assessment() == nil {
			t.Fatal("setup: Plan did not get the assessment")
		}
		if after := d.app.View(); after != before {
			t.Errorf("the open confirmation changed from\n%s\nto\n%s", before, after)
		}
	})
}

func TestApplyRequestMsg_GivenAPluginIsBusy_ShouldOpenNothing(t *testing.T) {
	forEachLayout(t, func(t *testing.T, standalone bool) {
		t.Run("Plan replans", func(t *testing.T) {
			d, _ := newConfirmApp(t, standalone)
			request := firstResult(d.key('a'))
			d.press(tea.KeyCtrlR)

			d.send(request)

			assertBlockedApply(t, d, "plan")
		})
		t.Run("an apply runs", func(t *testing.T) {
			d, _ := newConfirmApp(t, standalone)
			request := firstResult(d.key('a'))
			d.send(request)
			d.key('y')

			d.send(request)

			assertBlockedApply(t, d, "apply")
		})
	})
}

// assertBlockedApply checks that the App still shows the busy plugin's run and
// says why it opened no confirmation.
func assertBlockedApply(t *testing.T, d *appDriver, busy string) {
	t.Helper()
	p := d.app.ActivePlugin()
	if p == nil || p.ID() != busy || !p.(sdk.Busy).Busy() {
		t.Fatalf("active plugin = %v, want %s still running", p, busy)
	}
	view := ansi.Strip(d.app.View())
	if strings.Contains(view, "Are you sure") {
		t.Errorf("a confirmation opened while %s runs:\n%s", busy, view)
	}
	if want := "(blocked: apply)"; !strings.Contains(view, want) {
		t.Errorf("view should show %q:\n%s", want, view)
	}
}

// Leaving the confirmation ends the request: Plan can replace the plan it showed,
// so Apply must ask again only for a plan that Plan hands over anew.
func TestApplyConfirmation_WhenTheUserLeavesIt_ShouldForgetTheReviewedPlan(t *testing.T) {
	leave := map[string]func(d *appDriver){
		"q":     func(d *appDriver) { deliver(&d.app, flatten(d.key('q'))...) },
		"n":     func(d *appDriver) { d.follow(d.key('n')) },
		"esc":   func(d *appDriver) { d.follow(d.press(tea.KeyEsc)) },
		":plan": func(d *appDriver) { d.open("plan") },
	}
	for name, leave := range leave {
		t.Run(name, func(t *testing.T) {
			d, _ := newConfirmApp(t, false)
			d.follow(d.key('a'))
			assertDrawn(t, d.app, "aws_db_instance.database", "[y]es / [n]o")

			leave(d)
			d.goHome()
			d.key('a')
			assertIdleApply(t, d)

			d.goHome()
			d.key('p')
			d.press(tea.KeyCtrlR)
			replanned := &sdk.PlanSummary{ToDelete: 1, Changes: []sdk.PlanChange{
				{Resource: sdk.Resource{Address: "aws_instance.replanned"}, Action: sdk.ActionDelete},
			}}
			deliver(&d.app, flatten(d.send(tfuiplan.PlanResultMsg{Summary: replanned}))...)
			d.goHome()
			d.key('a')
			assertIdleApply(t, d)

			d.goHome()
			d.key('p')
			request := firstResult(d.key('a')).(tfuiplan.ApplyRequestMsg)
			d.send(request)
			assertDrawn(t, d.app, "aws_instance.replanned", "[y]es / [n]o")
			firstResult(d.key('y'))
			calls := d.app.holder.current.Service.(*sdktest.MockService).ApplyCalls
			if len(calls) != 1 || calls[0].PlanFile != request.PlanFile {
				t.Errorf("applies = %+v, want one of the new plan file %q", calls, request.PlanFile)
			}
		})
	}
}

func (d *appDriver) goHome() {
	if d.app.ActivePlugin() != nil {
		deliver(&d.app, flatten(d.key('q'))...)
	}
}

// assertIdleApply checks that Apply is open without a plan and that no key starts
// or offers one.
func assertIdleApply(t *testing.T, d *appDriver) {
	t.Helper()
	p, ok := d.app.ActivePlugin().(*tfuiapply.Plugin)
	if !ok {
		t.Fatalf("active plugin = %v, want Apply", d.app.ActivePlugin())
	}
	if p.Status() != sdk.StatusIdle {
		t.Errorf("Status() = %v, want idle", p.Status())
	}
	if hints := p.Hints(); len(hints) != 1 || hints[0].Key != "q" {
		t.Errorf("Hints() = %v, want only q", hints)
	}
	d.press(tea.KeyEnter)
	d.key('y')
	if p.Status() != sdk.StatusIdle {
		t.Errorf("Status() = %v after Enter and y, want idle", p.Status())
	}
	if view := ansi.Strip(d.app.View()); strings.Contains(view, "Are you sure") || strings.Contains(view, "aws_") {
		t.Errorf("Apply still shows a plan:\n%s", view)
	}
}

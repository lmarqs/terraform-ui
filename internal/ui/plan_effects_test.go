package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiapply "github.com/lmarqs/terraform-ui/plugins/apply"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	tfuitaint "github.com/lmarqs/terraform-ui/plugins/taint"
)

const (
	noChangesVerdict = "No changes. Infrastructure is up-to-date."

	createResource = `{"address":"terraform_data.new","mode":"managed","type":"terraform_data","name":"new","change":{"actions":["create"],"before":null,"after":{"input":"a"},"after_unknown":{}}}`
	updateResource = `{"address":"terraform_data.web","mode":"managed","type":"terraform_data","name":"web","change":{"actions":["update"],"before":{"input":"a"},"after":{"input":"b"},"after_unknown":{}}}`
	forgetResource = `{"address":"terraform_data.gone","mode":"managed","type":"terraform_data","name":"gone","change":{"actions":["forget"],"before":{"input":"s3cr3t-attr"},"after":null,"after_unknown":{},"before_sensitive":{"input":true}}}`
	moveResource   = `{"address":"terraform_data.renamed","previous_address":"terraform_data.old","mode":"managed","type":"terraform_data","name":"renamed","change":{"actions":["no-op"],"before":{"input":"a"},"after":{"input":"a"},"after_unknown":{}}}`
	importResource = `{"address":"terraform_data.adopted","mode":"managed","type":"terraform_data","name":"adopted","change":{"actions":["no-op"],"before":{"input":"a"},"after":{"input":"a"},"after_unknown":{},"importing":{"id":"abc-123"}}}`

	plainOutput     = `"endpoint":{"actions":["create"],"before":null,"after":"s3cr3t-plain","after_unknown":false}`
	sensitiveOutput = `"password":{"actions":["update"],"before":"s3cr3t-before","after":"s3cr3t-after","after_unknown":false,"before_sensitive":true,"after_sensitive":true}`
)

func effectsDoc(resources []string, outputs ...string) string {
	doc := `{"format_version":"1.2"`
	if len(resources) > 0 {
		doc += `,"resource_changes":[` + strings.Join(resources, ",") + `]`
	}
	if len(outputs) > 0 {
		doc += `,"output_changes":{` + strings.Join(outputs, ",") + `}`
	}
	return doc + `}`
}

type effectsPlanApp struct {
	stateActionsApp
	svc *sdktest.MockService
}

// openEffectsPlan opens Plan in the full App on the plan terraform shows as doc.
func openEffectsPlan(t *testing.T, doc string) *effectsPlanApp {
	t.Helper()
	svc := &sdktest.MockService{
		PlanFn: func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
			return terraform.LoadPlan([]byte(doc))
		},
	}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("plan", tfuiplan.New, plugin.PluginMeta{})
	registry.RegisterFactory("apply", tfuiapply.New, plugin.PluginMeta{})
	registry.RegisterFactory("taint", tfuitaint.New, plugin.PluginMeta{})
	registry.RegisterFactory("untaint", tfuitaint.NewUntaint, plugin.PluginMeta{})
	registry.Build(svc, nil)
	s := &effectsPlanApp{svc: svc}
	s.app = NewApp(config.Config{Dir: t.TempDir(), PreloadedData: true}, svc, registry, nil)
	drainPolicyAppCommand(&s.app, s.app.Init())
	s.send(smallScreen)
	s.send(sdk.NavigateMsg{PluginID: "plan"})
	return s
}

func (s *effectsPlanApp) assertAppliesReviewedPlan(t *testing.T) {
	t.Helper()
	if len(s.svc.ApplyCalls) != 1 || len(s.svc.PlanCalls) != 1 {
		t.Fatalf("applies = %d, plans = %d, want one of each:\n%s", len(s.svc.ApplyCalls), len(s.svc.PlanCalls), s.screen())
	}
	if got, want := s.svc.ApplyCalls[0].PlanFile, s.svc.PlanCalls[0].PlanFile; got != want || want == "" {
		t.Errorf("applied plan file %q, want the reviewed %q", got, want)
	}
}

func TestPlanEffects_GivenAPlanWithOnlyOneEffect_ShouldShowAndApplyIt(t *testing.T) {
	for _, tc := range []struct {
		name string
		doc  string
		want []string
	}{
		{"forget", effectsDoc([]string{forgetResource}), []string{". terraform_data.gone (will no longer be managed by Terraform)", "1 to forget"}},
		{"move", effectsDoc([]string{moveResource}), []string{"~. terraform_data.renamed (moved from terraform_data.old)", "1 to move"}},
		{"import", effectsDoc([]string{importResource}), []string{"+. terraform_data.adopted (imported from abc-123)", "1 to import"}},
		{"output", effectsDoc(nil, plainOutput), []string{"Changes to Outputs:", "+ endpoint", "1 output to change"}},
	} {
		for _, keys := range []string{"ay", "A"} {
			t.Run(tc.name+"/"+keys, func(t *testing.T) {
				s := openEffectsPlan(t, tc.doc)

				screen := s.screen()
				if strings.Contains(screen, "No changes") {
					t.Errorf("the plan is reported as empty:\n%s", screen)
				}
				for _, want := range tc.want {
					if !strings.Contains(screen, want) {
						t.Errorf("screen is missing %q:\n%s", want, screen)
					}
				}

				s.press(keys)

				s.assertAppliesReviewedPlan(t)
			})
		}
	}
}

func TestPlanEffects_GivenARefreshOnlyPlan_ShouldListTheDriftWithoutRiskOrDestroys(t *testing.T) {
	s := openEffectsPlan(t, `{"format_version":"1.2","applyable":true,"resource_drift":[`+
		`{"address":"terraform_data.web","mode":"managed","type":"terraform_data","name":"web","provider_name":"p","change":{"actions":["update"],"before":{"input":"plum"},"after":{"input":"pear"},"after_unknown":{}}},`+
		`{"address":"terraform_data.old","mode":"managed","type":"terraform_data","name":"old","provider_name":"p","change":{"actions":["delete"],"before":{"input":"plum"},"after":null,"after_unknown":{}}}]}`)
	const summary = "Plan: 2 changed outside terraform [refresh-only]"
	assertShows := func(wanted ...string) {
		t.Helper()
		screen := s.screen()
		for _, want := range wanted {
			if !strings.Contains(screen, want) {
				t.Errorf("screen is missing %q:\n%s", want, screen)
			}
		}
		for _, wrong := range []string{"risk", "Destroys or replaces"} {
			if strings.Contains(screen, wrong) {
				t.Errorf("screen shows %q:\n%s", wrong, screen)
			}
		}
	}
	assertShows("~ terraform_data.web", "- terraform_data.old", summary)

	s.press("a")

	assertShows("Are you sure", summary)
	s.press("y")
	s.assertAppliesReviewedPlan(t)
}

func TestPlanEffects_GivenAMixedPlan_ShouldShowEveryRowAndCount(t *testing.T) {
	s := openEffectsPlan(t, effectsDoc(
		[]string{createResource, updateResource, forgetResource, moveResource, importResource},
		plainOutput, sensitiveOutput,
	))
	s.resize(140, 30)

	screen := s.screen()
	t.Logf("mixed plan:\n%s", screen)
	for _, want := range []string{
		"+ terraform_data.new",
		"~ terraform_data.web",
		". terraform_data.gone [risk unavailable: input_incomplete] (will no longer be managed by Terraform)",
		"~. terraform_data.renamed [risk unavailable: input_incomplete] (moved from terraform_data.old)",
		"+. terraform_data.adopted [risk unavailable: input_incomplete] (imported from abc-123)",
		"Changes to Outputs:",
		"  + endpoint",
		"  ~ password",
		"Plan: 1 to import, 1 to add, 1 to change, 1 to move, 1 to forget, 2 outputs to change",
		"[1/7]",
	} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen is missing %q:\n%s", want, screen)
		}
	}
}

func TestPlanEffects_GivenSensitiveValues_ShouldShowNone(t *testing.T) {
	s := openEffectsPlan(t, effectsDoc([]string{forgetResource, moveResource, importResource}, plainOutput, sensitiveOutput))
	s.resize(100, 30)
	assertNoSecret := func() {
		t.Helper()
		if screen := s.screen(); strings.Contains(screen, "s3cr3t") {
			t.Errorf("a value is on screen:\n%s", screen)
		}
	}
	assertNoSecret()
	for _, details := range [][]string{
		{"Effect:   will no longer be managed by Terraform, but will not be destroyed"},
		{"Moved:    from terraform_data.old"},
		{"Import:   from abc-123"},
	} {
		s.send(tea.KeyMsg{Type: tea.KeyEnter})
		screen := s.screen()
		for _, want := range details {
			if !strings.Contains(screen, want) {
				t.Errorf("detail is missing %q:\n%s", want, screen)
			}
		}
		assertNoSecret()
		s.send(tea.KeyMsg{Type: tea.KeyEsc})
		s.press("j")
	}
}

func TestPlanEffects_GivenAnEmptyPlan_ShouldSayNoChangesAndApplyItAfterTheConfirmation(t *testing.T) {
	s := openEffectsPlan(t, effectsDoc(nil))
	if screen := s.screen(); !strings.Contains(screen, noChangesVerdict) || strings.Contains(screen, "Outputs") {
		t.Fatalf("want %q:\n%s", noChangesVerdict, screen)
	}

	s.press("a")

	if screen := s.screen(); !strings.Contains(screen, "Plan: no changes") || len(s.svc.ApplyCalls) != 0 {
		t.Fatalf("a does not ask first:\n%s", screen)
	}
	s.press("y")
	s.assertAppliesReviewedPlan(t)
}

func TestPlanEffects_GivenAHiddenForget_ShouldShowItBeforeApplying(t *testing.T) {
	const forgetRow = ". terraform_data.gone"
	for _, tc := range []struct {
		name string
		hide func(s *effectsPlanApp)
	}{
		{"filtered", func(s *effectsPlanApp) { filterList(&s.stateActionsApp, "+") }},
		{"pinned only", func(s *effectsPlanApp) {
			s.press(" ")
			// Pinning leaves the plan stale: replan for the pins.
			s.send(tea.KeyMsg{Type: tea.KeyCtrlR})
			s.send(tea.KeyMsg{Type: tea.KeyCtrlP})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := openEffectsPlan(t, effectsDoc([]string{createResource, forgetResource}))
			tc.hide(s)
			if screen := s.screen(); strings.Contains(screen, forgetRow) {
				t.Fatalf("setup: the forget row is not hidden:\n%s", screen)
			}

			s.press("a")

			if screen := s.screen(); !strings.Contains(screen, forgetRow) || len(s.svc.ApplyCalls) != 0 {
				t.Fatalf("the first a: applies = %d, want the forget row and none:\n%s", len(s.svc.ApplyCalls), screen)
			}
			s.press("ay")
			if len(s.svc.ApplyCalls) != 1 {
				t.Fatalf("the second a: applies = %d, want 1:\n%s", len(s.svc.ApplyCalls), s.screen())
			}
		})
	}
}

func TestPlanEffects_GivenMoreOutputsThanRows_ShouldReachEveryOne(t *testing.T) {
	outputs := make([]string, 40)
	for i := range outputs {
		outputs[i] = fmt.Sprintf(`"out_%02d":{"actions":["create"],"before":null,"after":"a","after_unknown":false}`, i)
	}
	for _, tc := range []struct {
		name      string
		resources []string
	}{
		{"with a resource", []string{createResource}},
		{"outputs only", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := openEffectsPlan(t, effectsDoc(tc.resources, outputs...))
			s.resize(80, 12)

			var drawn []string
			for range len(outputs) + 2 {
				for i := range outputs {
					name := fmt.Sprintf("out_%02d", i)
					if !slices.Contains(drawn, name) && strings.Contains(s.screen(), name) {
						drawn = append(drawn, name)
					}
				}
				s.press("j")
			}

			total := len(outputs) + len(tc.resources)
			if len(drawn) != len(outputs) {
				t.Errorf("drew %d of %d outputs:\n%s", len(drawn), len(outputs), s.screen())
			}
			if screen := s.screen(); !strings.Contains(screen, "out_39") || !strings.Contains(screen, fmt.Sprintf("[%d/%d]", total, total)) {
				t.Errorf("want the cursor on the last output:\n%s", screen)
			}

			assertFirstOutput := func(keys string) {
				t.Helper()
				s.press(keys)
				if screen := s.screen(); !strings.Contains(screen, "Changes to Outputs:") || !strings.Contains(screen, "out_00") {
					t.Errorf("want the heading over the first output after %q:\n%s", keys, screen)
				}
			}
			assertFirstOutput(strings.Repeat("k", len(outputs)-1))
			// With a resource row, g goes to that row instead.
			if len(tc.resources) == 0 {
				s.press("G")
				assertFirstOutput("g")
			}
		})
	}
}

func TestPlanEffects_GivenTheCursorOnAnOutput_ShouldActOnNothing(t *testing.T) {
	for _, treeMode := range []bool{false, true} {
		t.Run(fmt.Sprintf("tree %v", treeMode), func(t *testing.T) {
			s := openEffectsPlan(t, effectsDoc([]string{updateResource}, plainOutput))
			if treeMode {
				s.send(tea.KeyMsg{Type: tea.KeyCtrlT})
			}
			s.press("G")
			before := s.screen()
			if !strings.Contains(before, "[2/2]") || strings.Contains(before, "inspect") {
				t.Fatalf("setup: want the cursor on the output and no row hints:\n%s", before)
			}

			for _, key := range []tea.KeyMsg{
				{Type: tea.KeyRunes, Runes: []rune{'t'}},
				{Type: tea.KeyRunes, Runes: []rune{'T'}},
				{Type: tea.KeyRunes, Runes: []rune{' '}},
				{Type: tea.KeyRunes, Runes: []rune{'e'}},
				{Type: tea.KeyRunes, Runes: []rune{'i'}},
				{Type: tea.KeyEnter},
			} {
				s.send(key)
				if after := s.screen(); after != before {
					t.Errorf("%q did something:\n%s", key.String(), after)
				}
			}
			if len(s.svc.TaintCalls)+len(s.svc.UntaintCalls) != 0 || s.app.holder.current.Pins.Count() != 0 {
				t.Errorf("taint = %v, untaint = %v, pins = %d, want nothing", s.svc.TaintCalls, s.svc.UntaintCalls, s.app.holder.current.Pins.Count())
			}
		})
	}
}

func TestPlanEffects_GivenAForgetRow_ShouldTaintThroughTerraform(t *testing.T) {
	s := openEffectsPlan(t, effectsDoc([]string{forgetResource}))

	s.press("t")
	if screen := s.screen(); !strings.Contains(screen, "(y/n)") {
		t.Fatalf("want the taint confirmation:\n%s", screen)
	}
	s.press("y")

	if !slices.Equal(s.svc.TaintCalls, []string{"terraform_data.gone"}) {
		t.Errorf("tainted %v, want the forgotten resource", s.svc.TaintCalls)
	}
}

func TestPlanEffects_GivenAnActionMarkerTypedInTheFilter_ShouldShowOnlyThatAction(t *testing.T) {
	rows := map[string]string{
		".":  ". terraform_data.gone",
		"~.": "~. terraform_data.renamed",
		"+.": "+. terraform_data.adopted",
	}
	for marker, row := range rows {
		t.Run(marker, func(t *testing.T) {
			s := openEffectsPlan(t, effectsDoc([]string{createResource, updateResource, forgetResource, moveResource, importResource}))

			s.press("/" + marker)

			screen := s.screen()
			for _, name := range []string{"new", "web", "gone", "renamed", "adopted"} {
				address := "terraform_data." + name
				if want := strings.HasSuffix(row, " "+address); strings.Contains(screen, address) != want {
					t.Errorf("want only the row %q:\n%s", row, screen)
				}
			}
			if !strings.Contains(screen, row) {
				t.Errorf("want the row %q:\n%s", row, screen)
			}
		})
	}
}

func TestPlanEffects_GivenTheFilterOpenOnAnOutput_ShouldActOnNothing(t *testing.T) {
	s := openEffectsPlan(t, effectsDoc([]string{updateResource}, plainOutput))
	s.press("/")
	s.send(tea.KeyMsg{Type: tea.KeyDown})
	before := s.screen()
	if !strings.Contains(before, "[2/2]") {
		t.Fatalf("setup: want the cursor on the output:\n%s", before)
	}

	for _, key := range []tea.KeyMsg{{Type: tea.KeyRunes, Runes: []rune{' '}}, {Type: tea.KeyEnter}} {
		s.send(key)
		if after := s.screen(); after != before {
			t.Errorf("%q did something:\n%s", key.String(), after)
		}
	}
	// t is filter text.
	s.press("t")

	if screen := s.screen(); !strings.Contains(screen, "/ t█") || strings.Contains(screen, "(y/n)") {
		t.Errorf("want only the filter to take t:\n%s", screen)
	}
	if len(s.svc.TaintCalls) != 0 || s.app.holder.current.Pins.Count() != 0 {
		t.Errorf("taint = %v, pins = %d, want nothing", s.svc.TaintCalls, s.app.holder.current.Pins.Count())
	}
}

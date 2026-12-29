package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func resourceJSON(name, change string) string {
	return fmt.Sprintf(`{"address":"terraform_data.%[1]s","mode":"managed","type":"terraform_data","name":"%[1]s","provider_name":"terraform.io/builtin/terraform",%[2]s}`, name, change)
}

// everyEffectDoc is a plan with 25 creates and one of every other effect. Its
// summary line is wider than an 80 column pane.
func everyEffectDoc() string {
	const before, after = `"before":{"input":"a"}`, `"after":{"input":"b"},"after_unknown":{}`
	var resources []string
	for i := range 25 {
		resources = append(resources, resourceJSON(fmt.Sprintf("new_%02d", i), `"change":{"actions":["create"],"before":null,`+after+`}`))
	}
	resources = append(resources,
		resourceJSON("web", `"change":{"actions":["update"],`+before+`,`+after+`}`),
		resourceJSON("dropped", `"change":{"actions":["delete"],`+before+`,"after":null,"after_unknown":{}}`),
		resourceJSON("swapped", `"change":{"actions":["delete","create"],`+before+`,`+after+`}`),
		forgetResource, moveResource, importResource,
	)
	return effectsDoc(resources, plainOutput)
}

// paneText is the screen's text without the frame, one space between words, so a
// wrapped line reads as one.
func paneText(screen string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("│", " ", "┃", " ", "▲", " ", "▼", " ").Replace(screen)), " ")
}

const (
	everyEffectSummary = "Plan: 1 to import, 25 to add, 1 to change, 1 to destroy, 1 to replace, 1 to move, 1 to forget, 1 output to change"
	applyChips         = "a apply A auto-apply c plan mode"
)

var planViews = []struct {
	name     string
	show     func(s *effectsPlanApp)
	firstRow string
	bar      string
}{
	{"plain", func(*effectsPlanApp) {}, "terraform_data.new_00", applyChips},
	{"tree", func(s *effectsPlanApp) { s.send(tea.KeyMsg{Type: tea.KeyCtrlT}) }, "terraform_data", applyChips},
	{"filtered", func(s *effectsPlanApp) { filterList(&s.stateActionsApp, "+") }, "terraform_data.new_00", applyChips},
	{"filter open", func(s *effectsPlanApp) { s.press("/+") }, "terraform_data.new_00", ""},
	{"nothing matches", func(s *effectsPlanApp) { filterList(&s.stateActionsApp, "zzz") }, "+ endpoint", applyChips},
	{"pinned only", func(s *effectsPlanApp) {
		s.press(" ")
		s.send(tea.KeyMsg{Type: tea.KeyCtrlR})
		s.send(tea.KeyMsg{Type: tea.KeyCtrlP})
	}, "terraform_data.new_00", applyChips},
}

func TestPlanFooter_GivenASummaryWiderThanThePane_ShouldShowItWithTheActionBar(t *testing.T) {
	for _, view := range planViews {
		t.Run(view.name, func(t *testing.T) {
			s := openEffectsPlan(t, everyEffectDoc())
			view.show(s)
			s.resize(80, 24)

			text := paneText(s.screen())

			for _, want := range []string{view.firstRow, everyEffectSummary, "Overall risk: medium", view.bar} {
				if !strings.Contains(text, want) {
					t.Errorf("screen is missing %q:\n%s", want, s.screen())
				}
			}
		})
	}
}

func TestPlanFooter_GivenAShortPane_ShouldShortenTheListBeforeTheActionBar(t *testing.T) {
	for _, view := range planViews {
		t.Run(view.name, func(t *testing.T) {
			s := openEffectsPlan(t, everyEffectDoc())
			view.show(s)
			for height := 10; height < 24; height++ {
				s.resize(80, height)

				text := paneText(s.screen())

				for _, want := range []string{view.firstRow, "Plan: 1 to import, 25 to add", view.bar} {
					if !strings.Contains(text, want) {
						t.Errorf("80x%d: screen is missing %q:\n%s", height, want, s.screen())
					}
				}
			}
		})
	}
}

func TestPlanFooter_GivenADetailView_ShouldShowTheActionBar(t *testing.T) {
	for _, height := range []int{24, 10} {
		t.Run(fmt.Sprint(height), func(t *testing.T) {
			s := openEffectsPlan(t, everyEffectDoc())
			s.send(tea.KeyMsg{Type: tea.KeyEnter})
			s.resize(80, height)

			text := paneText(s.screen())

			for _, want := range []string{"terraform_data.new_00", "Action:", "e edit"} {
				if !strings.Contains(text, want) {
					t.Errorf("screen is missing %q:\n%s", want, s.screen())
				}
			}
		})
	}
}

func TestPlanOutputs_GivenAFilterThatMatchesNoResource_ShouldStayWithTheirCount(t *testing.T) {
	for _, view := range []struct {
		name string
		show func(s *effectsPlanApp)
	}{
		{"open", func(s *effectsPlanApp) { s.press("/-") }},
		{"applied", func(s *effectsPlanApp) { filterList(&s.stateActionsApp, "-") }},
	} {
		t.Run(view.name, func(t *testing.T) {
			s := openEffectsPlan(t, effectsDoc([]string{createResource}, plainOutput))

			view.show(s)

			screen := s.screen()
			for _, want := range []string{"No matching changes.", "Changes to Outputs:", "+ endpoint", "1 output to change", "(0/1) [1/1]"} {
				if !strings.Contains(screen, want) {
					t.Errorf("screen is missing %q:\n%s", want, screen)
				}
			}
			if strings.Contains(screen, "terraform_data.new") {
				t.Errorf("the filter does not hide the create:\n%s", screen)
			}
		})
	}
}

func TestPlanOutputs_GivenAFilterThatMatchesNoResource_ShouldShowTheHiddenChangeBeforeApplying(t *testing.T) {
	for _, keys := range []string{"ay", "A"} {
		t.Run(keys, func(t *testing.T) {
			s := openEffectsPlan(t, effectsDoc([]string{createResource}, plainOutput))
			filterList(&s.stateActionsApp, "-")

			s.press(keys[:1])

			if screen := s.screen(); !strings.Contains(screen, "+ terraform_data.new") || strings.Contains(screen, "Are you sure") || len(s.svc.ApplyCalls) != 0 {
				t.Fatalf("applies = %d, want only the hidden create shown:\n%s", len(s.svc.ApplyCalls), screen)
			}
			s.press(keys)
			s.assertAppliesReviewedPlan(t)
		})
	}
}

func TestPlanActions_GivenAnOutputsOnlyPlan_ShouldOfferNoResourceAction(t *testing.T) {
	s := openEffectsPlan(t, effectsDoc(nil, plainOutput))

	text := paneText(s.screen())

	if !strings.Contains(text, applyChips) || strings.Contains(text, "e edit") || strings.Contains(text, "t taint") || strings.Contains(text, "T untaint") {
		t.Errorf("want only the apply actions:\n%s", s.screen())
	}
}

func TestPlanImport_GivenAnIDWithControlCharacters_ShouldStayOnOneRow(t *testing.T) {
	doc := effectsDoc([]string{strings.Replace(importResource, `"abc-123"`, `"first\nsecond\u001b[31m \"q\" C:\\x"`, 1)})
	s := openEffectsPlan(t, doc)
	const id = `first\nsecond\x1b[31m "q" C:\x`

	if screen := s.screen(); !strings.Contains(screen, "(imported from "+id+")") {
		t.Errorf("row is missing the escaped ID:\n%s", screen)
	}
	s.send(tea.KeyMsg{Type: tea.KeyEnter})
	if screen := s.screen(); !strings.Contains(screen, "Import:   from "+id) {
		t.Errorf("details are missing the escaped ID:\n%s", screen)
	}
}

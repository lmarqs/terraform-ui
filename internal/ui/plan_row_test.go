package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func rowWith(t *testing.T, screen, text string) string {
	t.Helper()
	for _, line := range strings.Split(screen, "\n") {
		if strings.Contains(line, text) {
			return line
		}
	}
	t.Fatalf("no row has %q:\n%s", text, screen)
	return ""
}

func TestPlanRow_GivenANoteWiderThanThePane_ShouldKeepTheMarkersAndCutTheNote(t *testing.T) {
	longID := "arn:aws:s3:::" + strings.Repeat("bucket-0123456789/", 5) + "end"
	longAddress := "module." + strings.Repeat("network_", 10) + "end.terraform_data.web"
	inModule := strings.NewReplacer(`"address":"terraform_data`, `"module_address":"module.app","address":"module.app.terraform_data`)
	change := `"change":{"actions":["update"],"before":{"input":"a"},"after":{"input":"b"},"after_unknown":{}`
	for _, tc := range []struct {
		name     string
		resource string
		note     string
		full     string
	}{
		{"import", resourceJSON("web", change+`,"importing":{"id":"`+longID+`"}}`), "(imported from arn:aws:s3:::", longID},
		{"move", resourceJSON("web", `"previous_address":"`+longAddress+`",`+change+`}`), "(moved from module.network_", longAddress},
	} {
		for _, view := range []struct {
			name string
			show func(s *effectsPlanApp)
			row  string
		}{
			{"flat", func(*effectsPlanApp) {}, "~ module.app.terraform_data.web [low] "},
			{"tree", func(s *effectsPlanApp) {
				s.send(tea.KeyMsg{Type: tea.KeyCtrlT})
				s.press("]G")
				rowWith(t, s.screen(), "▼ module.app")
			}, "└─~ terraform_data.web [low] "},
		} {
			t.Run(tc.name+"/"+view.name, func(t *testing.T) {
				s := openEffectsPlan(t, effectsDoc([]string{inModule.Replace(tc.resource)}))
				view.show(s)

				row := rowWith(t, s.screen(), tc.note)
				if want := "[ ] " + view.row + tc.note; !strings.Contains(row, want) {
					t.Errorf("row = %q, want %q in it", row, want)
				}
				if strings.Contains(row, tc.full) {
					t.Errorf("setup: the whole note fits: %q", row)
				}

				s.press(" ")
				if row, want := rowWith(t, s.screen(), tc.note), "[*] "+view.row+tc.note; !strings.Contains(row, want) {
					t.Errorf("pinned row = %q, want %q in it", row, want)
				}

				s.send(tea.KeyMsg{Type: tea.KeyEnter})
				s.send(tea.KeyMsg{Type: tea.KeyCtrlW})
				if details := strings.ReplaceAll(paneText(s.screen()), " ", ""); !strings.Contains(details, tc.full) {
					t.Errorf("details are missing %q:\n%s", tc.full, s.screen())
				}
			})
		}
	}
}

func TestPlanActions_GivenAMixedPlan_ShouldOfferResourceActionsOnlyOnAResource(t *testing.T) {
	const all = "e edit t taint T untaint a apply A auto-apply c plan mode"
	s := openEffectsPlan(t, effectsDoc([]string{updateResource}, plainOutput))
	assertBar := func(step, want string) {
		t.Helper()
		if bar := paneText(rowWith(t, s.screen(), "auto-apply")); bar != want {
			t.Errorf("%s: action bar = %q, want %q:\n%s", step, bar, want, s.screen())
		}
	}

	assertBar("on the resource", all)
	s.press("j")
	assertBar("on the output", applyChips)
	s.press("k")
	assertBar("back on the resource", all)

	s.press(" ")
	assertBar("on the pinned resource", all+" ! batch")
	s.press("j")
	assertBar("on the output with a pin", applyChips+" ! batch")
}

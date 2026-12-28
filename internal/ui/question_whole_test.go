package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuiapply "github.com/lmarqs/terraform-ui/plugins/apply"
	tfuiworkspace "github.com/lmarqs/terraform-ui/plugins/workspace"
)

// wideCluster is one character of 86 cells, wider than a row of 80.
var wideCluster = "\u0915" + strings.Repeat("\u093e", 85)

var (
	emptyKey = `terraform_data.web[""]`
	wideKey  = `terraform_data.web["` + wideCluster + `"]`
)

func TestQuestion_GivenACharacterWiderThanTheRow_ShouldNotAskAboutAnotherAddress(t *testing.T) {
	for name, tc := range map[string]struct {
		open func(t *testing.T) *stateActionsApp
	}{
		"standalone taint of one": {func(t *testing.T) *stateActionsApp {
			s := startStandaloneTaint(t, []string{wideKey})
			s.send(smallScreen)
			return s
		}},
		"standalone taint of both": {func(t *testing.T) *stateActionsApp {
			s := startStandaloneTaint(t, []string{emptyKey, wideKey})
			s.send(smallScreen)
			return s
		}},
		"state delete of one": {func(t *testing.T) *stateActionsApp {
			s := openStateListing(t, smallScreen, []string{wideKey})
			s.press("d")
			return s
		}},
		"state delete of both": {func(t *testing.T) *stateActionsApp {
			s := openStateListing(t, smallScreen, []string{emptyKey, wideKey}, emptyKey, wideKey)
			s.press("!d")
			return s
		}},
	} {
		t.Run(name, func(t *testing.T) {
			assertRefusedAsTooSmall(t, tc.open(t))
		})
	}
}

func TestQuestion_GivenARowForTheWideCharacter_ShouldShowItAndPassIt(t *testing.T) {
	large := tea.WindowSizeMsg{Width: 200, Height: 24}
	for _, addresses := range [][]string{{wideKey}, {emptyKey}, {emptyKey, wideKey}} {
		t.Run(fmt.Sprint(len(addresses), len(addresses[0])), func(t *testing.T) {
			s := startStandaloneTaint(t, addresses)
			s.send(large)
			for _, address := range addresses {
				if !strings.Contains(s.screen(), address) {
					t.Errorf("the screen lacks %q:\n%s", address, s.screen())
				}
			}
			assertPasses(t, s, addresses)
		})
	}
}

func unmark(rows []string) string {
	text := ""
	for i, row := range rows {
		if i < len(rows)-1 {
			row = strings.TrimSuffix(row, "↵")
		}
		text += row
	}
	return text
}

// drawnPrompt reads the open question back from the terminal.
func drawnPrompt(s *stateActionsApp) string {
	rows := strings.Split(s.screen(), "\n")
	rows = rows[len(rows)-len(s.app.input.rows(s.app.promptWidth())):]
	for i, row := range rows {
		rows[i] = strings.TrimRight(strings.TrimPrefix(row, " "), " ")
	}
	if last := len(rows) - 1; last > 0 && !strings.HasSuffix(rows[last-1], "↵") {
		rows = append(rows[:last-1], rows[last-1]+" "+strings.TrimPrefix(rows[last], " "))
	}
	return strings.Join(strings.Fields(unmark(rows)), " ")
}

// drawnLines reads the lines of the open question back from the terminal, up from the
// blank row over the prompt.
func drawnLines(s *stateActionsApp) []string {
	rows := strings.Split(s.screen(), "\n")
	rows = rows[:len(rows)-len(s.app.input.rows(s.app.promptWidth()))-1]
	var lines []string
	for i := len(rows) - 1; i >= 0 && rows[i] != ""; i-- {
		start := i
		for start > 0 && strings.HasSuffix(rows[start-1], "↵") {
			start--
		}
		lines = append([]string{unmark(rows[start : i+1])}, lines...)
		i = start
	}
	return lines
}

func TestQuestion_GivenAwkwardOperands_ShouldBeWholeOnTheTerminalOrRefused(t *testing.T) {
	keys := []string{
		"", wideCluster, "x" + wideCluster, wideCluster + "x", strings.Repeat("\u1100", 12), strings.Repeat("界", 9), "a" + strings.Repeat("\u093e", 7),
		strings.Repeat("e\u0301", 30), "\u0301\u093e\u093e\u093e", "↵↵↵", "a\u034fb", "\t", "a\x00b\x85", `\x{9}`, "🇧🇷🇧🇷🇧", "👩\u200d🚀", "क्क्क्क्क्", strings.Repeat("ab-", 20),
	}
	for _, key := range keys {
		address := `terraform_data.web["` + key + `"]`
		pair := []string{address, "terraform_data.other"}
		t.Run(fmt.Sprintf("%.20q", key), func(t *testing.T) {
			asked := 0
			for width := 1; width <= 130; width++ {
				size := tea.WindowSizeMsg{Width: width, Height: 60}
				one, both := startStandaloneTaint(t, []string{address}), startStandaloneTaint(t, pair)
				one.send(size)
				both.send(size)
				if one.app.input.isOpen() {
					asked++
					if got, want := drawnPrompt(one), "Taint "+sdk.EscapeOperand(address)+"? (will recreate on next apply) (y/n) █"; got != want {
						t.Errorf("width %d: the terminal asks %q, want %q", width, got, want)
					}
				} else {
					assertPasses(t, one, nil)
				}
				if both.app.input.isOpen() {
					want := []string{"  " + sdk.EscapeOperand(address), "  terraform_data.other"}
					if got := drawnLines(both); !slices.Equal(got, want) {
						t.Errorf("width %d: the terminal lists %q, want %q", width, got, want)
					}
				} else {
					assertPasses(t, both, nil)
				}
			}
			if asked < 30 {
				t.Errorf("asked in %d of 130 widths", asked)
			}
		})
	}
}

func TestQuestionLines_GivenTheScrollGutter_ShouldCountItsCells(t *testing.T) {
	cluster := "\u0915" + strings.Repeat("\u093e", 77)
	listed := append(instances("terraform_data.web", 30), `terraform_data.web["`+cluster+`"]`)
	for height, asks := range map[int]bool{60: true, 20: false} {
		s := startStandaloneTaint(t, listed)
		s.send(tea.WindowSizeMsg{Width: 80, Height: height})
		if s.app.input.isOpen() != asks {
			t.Errorf("height %d: asks = %t, want %t:\n%s", height, !asks, asks, s.screen())
		}
	}
}

func TestViewQuestion_GivenACharacterWiderThanTheRow_ShouldTakeNoYes(t *testing.T) {
	forEachLayout(t, func(t *testing.T, standalone bool) {
		deleted := false
		s := newAskingView(t, standalone, "workspace", tfuiworkspace.New, &sdktest.MockService{})
		s.app.ActivePlugin().(sdk.Stackable).Stack().Push(frames.NewConfirmFrame(`Delete workspace "`+wideCluster+`"?`, func() tea.Cmd { deleted = true; return nil }, nil))

		s.press("y")

		if deleted || !strings.Contains(s.screen(), tooSmallScreen) {
			t.Errorf("deleted = %t over\n%s", deleted, s.screen())
		}
	})
}

func TestApplyConfirmation_GivenADestroyedAddressThatDoesNotDrawWhole_ShouldNumberIt(t *testing.T) {
	plan := func(address string) tfuiapply.Input {
		return tfuiapply.Input{Risk: "Overall risk: HIGH", Plan: &sdk.PlanSummary{ToDelete: 1, Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: address}, Action: sdk.ActionDelete}}}}
	}
	forEachLayout(t, func(t *testing.T, standalone bool) {
		if screen := openApplyConfirmation(t, standalone, plan(wideKey)).screen(); strings.Contains(screen, "terraform_data.web") || !strings.Contains(screen, "Destroys or replaces: 1") {
			t.Errorf("want the number in place of the address:\n%s", screen)
		}
		if screen := openApplyConfirmation(t, standalone, plan("terraform_data.web[\"a\u034fb\"]")).screen(); !strings.Contains(screen, `terraform_data.web["a\x{34f}b"]`) {
			t.Errorf("want the address escaped:\n%s", screen)
		}
	})
}

func TestSetup_WideClusterIsOneCharacter(t *testing.T) {
	if width := ansi.StringWidth(wideCluster); width != 86 {
		t.Errorf("width = %d, want 86", width)
	}
}

func TestApplyConfirmation_GivenAddressesThatDifferInASpaceAtTheEdge_ShouldNotDrawThemAlike(t *testing.T) {
	forEachLayout(t, func(t *testing.T, standalone bool) {
		for filled := 70; filled <= 80; filled++ {
			prefix := `terraform_data.web["`
			prefix += strings.Repeat("x", filled-len("  ")-len(prefix))
			drawn := func(address string) string {
				// The project line above the list names a directory of its own for each app.
				screen := openApplyConfirmation(t, standalone, tfuiapply.Input{Risk: "Overall risk: HIGH", Plan: &sdk.PlanSummary{ToDelete: 1, Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: address}, Action: sdk.ActionDelete}}}}).screen()
				_, list, found := strings.Cut(screen, "Destroys or replaces:")
				if !found {
					t.Fatalf("no list:\n%s", screen)
				}
				return list
			}
			if screen := drawn(prefix + `界"]`); screen == drawn(prefix+` 界"]`) {
				t.Errorf("%d cells before the space: both draw\n%s", filled, screen)
			}
		}
	})
}

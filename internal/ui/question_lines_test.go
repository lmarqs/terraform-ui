package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	sdkui "github.com/lmarqs/terraform-ui/pkg/sdk/ui"
	tfuitaint "github.com/lmarqs/terraform-ui/plugins/taint"
)

// startStandaloneTaint starts `tfui taint addresses...` in a terminal that has not
// reported its size.
func startStandaloneTaint(t *testing.T, addresses []string) *stateActionsApp {
	t.Helper()
	s := &stateActionsApp{}
	svc := &sdktest.MockService{TaintFn: s.record}
	registry := plugin.NewRegistry()
	registry.RegisterFactory("taint", tfuitaint.New, plugin.PluginMeta{})
	registry.Build(svc, nil)
	s.app = NewApp(config.Config{Dir: t.TempDir()}, svc, registry, nil, &StandaloneConfig{PluginID: "taint", Activate: func(p sdk.Plugin) tea.Cmd {
		return p.(*tfuitaint.Plugin).Activate(tfuitaint.Input{Addrs: addresses})
	}})
	drainPolicyAppCommand(&s.app, s.app.Init())
	return s
}

// questionCases open a question about several resources, each in its own way.
func questionCases() []batchCase {
	cases := []batchCase{{"standalone taint", "t", func(t *testing.T, listed []string, _ ...string) *stateActionsApp {
		s := startStandaloneTaint(t, listed)
		s.send(smallScreen)
		return s
	}}}
	for _, tc := range batchCases() {
		open := tc.open
		tc.open = func(t *testing.T, listed []string, pins ...string) *stateActionsApp {
			s := open(t, listed, pins...)
			s.press("!" + tc.key)
			return s
		}
		cases = append(cases, tc)
	}
	return cases
}

// lineRows returns the rows of the question's lines on the screen, without the frame
// and the scroll gutter.
func (s *stateActionsApp) lineRows() []string {
	rows := strings.Split(s.screen(), "\n")
	if s.app.standalone != nil {
		rows = rows[2:]
		rows = rows[:max(0, slices.Index(rows, ""))]
	} else {
		isBorder := func(corner string) func(string) bool {
			return func(row string) bool { return strings.HasPrefix(row, corner) }
		}
		rows = rows[slices.IndexFunc(rows, isBorder("┌"))+1 : slices.IndexFunc(rows, isBorder("└"))]
	}
	for i, row := range rows {
		if s.app.standalone == nil {
			row = strings.TrimSuffix(strings.TrimPrefix(row, "│"), "│")
		}
		rows[i] = strings.TrimRight(strings.TrimRight(row, "▲┃│▼"), " ")
	}
	return rows
}

// allLines scrolls through the question's lines and returns them unwrapped.
func (s *stateActionsApp) allLines() []string {
	offset := func() int {
		s.app.View()
		return s.app.input.lines.offset
	}
	s.send(homeKey)
	rows := s.lineRows()
	for top := offset(); ; top = offset() {
		s.press("j")
		if offset() == top {
			break
		}
		drawn := s.lineRows()
		rows = append(rows, drawn[len(drawn)-1])
	}
	var lines []string
	for _, row := range rows {
		if strings.HasPrefix(row, "  ") {
			lines = append(lines, row)
		} else if len(lines) > 0 {
			lines[len(lines)-1] = strings.TrimSuffix(lines[len(lines)-1], "↵") + row
		}
	}
	return lines
}

func indentedRows(addresses []string) []string {
	rows := make([]string, len(addresses))
	for i, address := range addresses {
		rows[i] = "  " + address
	}
	return rows
}

func assertLineRows(t *testing.T, s *stateActionsApp, want []string) {
	t.Helper()
	got := s.lineRows()
	for len(got) > 0 && got[len(got)-1] == "" {
		got = got[:len(got)-1]
	}
	if !slices.Equal(got, want) {
		t.Errorf("lines on the screen = %q, want %q:\n%s", got, want, s.screen())
	}
}

func TestQuestionLines_GivenMoreThanTheScreenHolds_ShouldScrollToEach(t *testing.T) {
	listed := instances("terraform_data.web", 50)
	all := indentedRows(listed)
	for _, tc := range questionCases() {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.open(t, listed, listed...)
			page := len(s.lineRows())
			if s.question(tc.key, 50) == "" || page < 10 {
				t.Fatalf("want the question under a page of lines:\n%s", s.screen())
			}
			if title := s.app.ActivePlugin().Name() + " (50) ─"; s.app.standalone == nil && !strings.Contains(s.screen(), title) {
				t.Errorf("the frame lacks the title %q:\n%s", title, s.screen())
			}
			last := len(all) - page
			for _, step := range []struct {
				key tea.KeyMsg
				top int
			}{
				{keyPress("k"), 0}, {pageDownKey, page}, {pageUpKey, 0}, {keyPress("j"), 1}, {keyPress("up"), 0},
				{endKey, last}, {homeKey, 0}, {keyPress("G"), last}, {keyPress("j"), last}, {keyPress("g"), 0},
			} {
				s.send(step.key)
				assertLineRows(t, s, all[step.top:step.top+page])
			}
			assertPasses(t, s, listed)
		})
	}
}

func TestQuestionLines_ShouldIgnoreEveryOtherKey(t *testing.T) {
	listed := instances(`terraform_data.web["`+strings.Repeat("k", 80)+`"]`, 30)
	for _, tc := range questionCases() {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.open(t, listed, listed...)
			asked := s.screen()
			for _, key := range []tea.KeyMsg{
				{Type: tea.KeyCtrlW}, {Type: tea.KeyLeft}, {Type: tea.KeyRight}, {Type: tea.KeyEnter}, {Type: tea.KeySpace},
				{Type: tea.KeyCtrlT}, {Type: tea.KeyCtrlR}, keyPress("/"), keyPress(":"), keyPress("q"), keyPress("d"), keyPress("!"),
			} {
				s.send(key)
				if screen := s.screen(); screen != asked {
					t.Errorf("%s changed the question:\n%s", key, screen)
				}
			}
		})
	}
}

func TestQuestionLines_WhenDeclined_ShouldChangeNothingAndBringTheViewBack(t *testing.T) {
	listed := instances("terraform_data.web", 30)
	for _, tc := range batchCases() {
		for _, key := range []string{"n", "N", "esc"} {
			t.Run(tc.name+"/"+key, func(t *testing.T) {
				s := tc.open(t, listed, listed...)
				list := s.screen()
				s.press("!" + tc.key)
				s.press("G")

				s.send(keyPress(key))

				screen := s.screen()
				if strings.Contains(screen, "(y/n)") || strings.Contains(screen, listed[29]) {
					t.Errorf("the question stays:\n%s", screen)
				}
				if asker := s.app.ActivePlugin().ID(); asker == "state" && screen != list {
					t.Errorf("the list changed under the question:\n%s", screen)
				}
				assertPasses(t, s, nil)
			})
		}
	}
}

func TestQuestionLines_GivenAddressesThatDifferInASpace_ShouldLookDifferent(t *testing.T) {
	pins := []string{`terraform_data.gone["a b"]`, `terraform_data.gone["a  b"]`}
	for _, tc := range batchCases()[:3] {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.open(t, []string{"terraform_data.web"}, pins...)
			s.press("!" + tc.key)
			assertLineRows(t, s, indentedRows(pins))
			assertPasses(t, s, pins)
		})
	}
}

func TestQuestionLines_GivenAnAddressWiderThanTheScreen_ShouldShowEveryCell(t *testing.T) {
	addresses := []string{
		fmt.Sprintf(`terraform_data.web["%s"]`, strings.Repeat("ab  c ", 50)),
		fmt.Sprintf(`terraform_data.web["%s"]`, strings.Repeat("界", 150)),
		"terraform_data.web[7]",
	}
	for _, tc := range questionCases() {
		for _, width := range []int{80, 45} {
			t.Run(fmt.Sprintf("%s/%d", tc.name, width), func(t *testing.T) {
				s := tc.open(t, addresses, addresses...)
				s.resize(width, 40)
				inner := width - 2
				if s.app.standalone != nil {
					inner = width
				}
				var want []string
				for _, address := range indentedRows(addresses) {
					for _, row := range sdkui.WrapMarked(address, inner) {
						want = append(want, strings.TrimRight(row, " "))
					}
				}
				assertLineRows(t, s, want)
				assertPasses(t, s, addresses)
			})
		}
	}
}

func TestQuestionLines_GivenAShortTerminal_ShouldReachEveryLineOrNotAsk(t *testing.T) {
	listed := instances("terraform_data.web", 11)
	for _, tc := range questionCases() {
		for height := 9; height >= 4; height-- {
			t.Run(fmt.Sprintf("%s/%d", tc.name, height), func(t *testing.T) {
				s := tc.open(t, listed, listed...)
				s.resize(80, height)
				smallest := 7
				if s.app.standalone != nil {
					smallest = 5
				}
				if height < smallest {
					assertRefusedAsTooSmall(t, s)
					return
				}
				if s.question(tc.key, len(listed)) == "" {
					t.Fatalf("the question is not on the screen:\n%s", s.screen())
				}
				seen := map[string]bool{}
				for range listed {
					for _, row := range s.lineRows() {
						seen[row] = true
					}
					s.press("j")
				}
				for _, row := range indentedRows(listed) {
					if !seen[row] {
						t.Errorf("never drew %q:\n%s", row, s.screen())
					}
				}
				assertPasses(t, s, listed)
			})
		}
	}
}

func TestQuestionLines_WhenResizedAtTheEnd_ShouldStayWithinTheLines(t *testing.T) {
	listed := instances("terraform_data.web", 50)
	for _, tc := range questionCases() {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.open(t, listed, listed...)
			s.send(endKey)
			for _, size := range []tea.WindowSizeMsg{{Width: 80, Height: 40}, {Width: 20, Height: 12}, {Width: 80, Height: 9}, {Width: 200, Height: 70}} {
				s.send(size)
				rows := s.lineRows()
				if blank := slices.Index(rows, ""); blank >= 0 && blank < 50 {
					t.Errorf("%v: scrolled past the last line:\n%s", size, s.screen())
				}
			}
			if rows := s.lineRows(); !slices.Equal(rows[:min(50, len(rows))], indentedRows(listed)) {
				t.Errorf("a terminal with room for all lines hides some:\n%s", s.screen())
			}
			assertPasses(t, s, listed)
		})
	}
}

func TestQuestionLines_GivenAQuestionBeforeTheTerminalReportsItsSize_ShouldOpenIt(t *testing.T) {
	addresses := instances("terraform_data.web", 50)
	s := startStandaloneTaint(t, addresses)
	s.send(keyPress("j"))
	s.send(smallScreen)

	if rows := s.lineRows(); !slices.Contains(rows, "  "+addresses[5]) || s.question("t", 50) == "" {
		t.Errorf("want the question and its lines:\n%s", s.screen())
	}
	assertPasses(t, s, addresses)
}

func TestQuestion_GivenALongAddress_ShouldLeaveTheRestOfTheScreenInPlace(t *testing.T) {
	address := "terraform_data." + strings.Repeat("n", 600)
	forEachLayout(t, func(t *testing.T, standalone bool) {
		d := newRowPromptApp(t, standalone, address, 80, 24)
		if rows := strings.Count(ansi.Strip(d.app.View()), "\n") + 1; rows > 24 {
			t.Errorf("the question pushes the view to %d rows:\n%s", rows, terminal(d.app))
		}
	})
}

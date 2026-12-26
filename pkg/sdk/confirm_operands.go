package sdk

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const (
	maxSkippedNames = 2
	cutWidth        = 110

	statusBarPadding = 2
	headerAndFooter  = 4
	// listChrome is what the App's header and footer, the frame's borders and the
	// filter line take, so any taller terminal draws a row of the list.
	listChrome = headerAndFooter + 2 + 2
)

// BatchAction words the messages of an action on several resources.
type BatchAction struct {
	Changed  string // what the action does to them, e.g. "tainted"
	question string
	rest     string // says which operands the confirmation only counts
}

const pinnedInList = "marked as pinned in the list"

var (
	BatchTaint   = BatchAction{Changed: "tainted", question: "Taint %s? (will recreate on next apply)", rest: pinnedInList}
	BatchUntaint = BatchAction{Changed: "untainted", question: "Untaint %s?", rest: pinnedInList}
	BatchRemove  = BatchAction{Changed: "removed", question: "Remove %s from state?", rest: pinnedInList}
	// RemoveInstances removes a resource by its address without an instance key. In
	// ConfirmOperands its instances are the marked operands.
	RemoveInstances = BatchAction{Changed: "removed", question: "Remove %s from state?", rest: "instances of the same resource"}
)

// Question asks for the confirmation of the action on subject.
func (a BatchAction) Question(subject string) string { return fmt.Sprintf(a.question, subject) }

// Screen is the size of the terminal in cells. A confirmation cannot scroll, so its
// methods word one that fits.
type Screen struct{ Width, Height int }

// DefaultScreen stands in for a terminal that has not reported its size.
var DefaultScreen = Screen{Width: 80, Height: 24}

// fits wraps text as the status bar does. The width counts too: lipgloss lets a
// long word of wide characters run past it, where the terminal cuts it off.
func (s Screen) fits(text string) bool {
	limit := s.Width - statusBarPadding
	if limit < 1 {
		return false
	}
	width, rows := lipgloss.Size(lipgloss.NewStyle().Width(limit).Render(text))
	return width <= limit && rows <= s.Height-headerAndFooter
}

func (s Screen) hasListRoom() bool { return s.Height > listChrome }

func (s Screen) confirmFits(action BatchAction, skipped, subject string, names []string) bool {
	question := action.Question(subject)
	if skipped != "" {
		question = skipped + "\n" + question
	}
	return s.fits(strings.Join(append([]string{question}, names...), "\n") + " (y/n) █")
}

// linesThatFit returns all the lines, or as many of the first ones as fit together
// with the line that counts the rest, which more words.
func linesThatFit(lines []string, more string, fits func([]string) bool) []string {
	if fits(lines) {
		return lines
	}
	fitting := []string{fmt.Sprintf(more, len(lines))}
	for n := 1; n < len(lines); n++ {
		next := append(slices.Clone(lines[:n]), fmt.Sprintf(more, len(lines)-n))
		if !fits(next) {
			break
		}
		fitting = next
	}
	return fitting
}

func indented(addresses []string) []string {
	lines := make([]string, len(addresses))
	for i, address := range addresses {
		lines[i] = "  " + address
	}
	return lines
}

func countResources(addresses []string) string {
	return fmt.Sprintf("%d resources", len(addresses))
}

// ConfirmNamesAll reports whether ConfirmOperands names every address whole. When
// it does not, the list the user came from has to show them. skipped is the
// ConfirmSkipped text that the confirmation starts with.
func (s Screen) ConfirmNamesAll(action BatchAction, addresses []string, skipped string) bool {
	if len(addresses) == 1 {
		return s.confirmFits(action, skipped, addresses[0], nil)
	}
	return s.confirmFits(action, skipped, countResources(addresses), indented(addresses))
}

// ConfirmOperands words the operands of a confirmation: subject goes into its
// question ("aws_instance.web", "30 resources"), and names, which goes under the
// question, lists several operands, one indented line each. When they do not all
// fit the screen below skipped, it names as many as do and counts the rest. marked
// holds the leading addresses, which the list the user came from shows as pinned
// rows, or which are the instances for RemoveInstances; the others are named first,
// because the user can find them nowhere else.
// Without marked ones no list can show the rest, so it names every operand in full.
// ok reports whether the confirmation fits, names every operand that is not marked,
// and, when it counts or cuts a marked one, leaves room for the list to show it.
func (s Screen) ConfirmOperands(action BatchAction, addresses, marked []string, skipped string) (subject, names string, ok bool) {
	if len(addresses) == 1 {
		subject = addresses[0]
		pointsToList := len(marked) > 0 && !s.ConfirmNamesAll(action, addresses, skipped)
		if pointsToList {
			subject = cutAddress(subject)
		}
		return subject, "", s.confirmFits(action, skipped, subject, nil) && (!pointsToList || s.hasListRoom())
	}
	subject = countResources(addresses)
	if len(marked) == 0 {
		return subject, strings.Join(indented(addresses), "\n"), s.ConfirmNamesAll(action, addresses, skipped)
	}
	unlistedFirst := slices.Concat(addresses[len(marked):], marked)
	lines := s.operandLines(action, unlistedFirst, skipped)
	pointsToList := !slices.Equal(lines, indented(unlistedFirst))
	ok = len(lines) > len(addresses)-len(marked) && s.confirmFits(action, skipped, subject, lines) &&
		(!pointsToList || s.hasListRoom())
	return subject, strings.Join(lines, "\n"), ok
}

func (s Screen) operandLines(action BatchAction, addresses []string, skipped string) []string {
	return linesThatFit(indented(addresses), "  and %d more, "+action.rest, func(lines []string) bool {
		return s.confirmFits(action, skipped, countResources(addresses), lines)
	})
}

// RefuseBatch answers a batch whose confirmation does not fit the screen, or would
// leave out or cut an unlisted operand, which the user could see nowhere in full.
// It is nil for a batch that can go on. The arguments are those of ConfirmOperands.
func (s Screen) RefuseBatch(action BatchAction, addresses, marked []string, skipped string) tea.Cmd {
	if _, _, ok := s.ConfirmOperands(action, addresses, marked, skipped); ok {
		return nil
	}
	unlisted := addresses[len(marked):]
	if len(unlisted) == 0 || len(marked) > 0 && !s.hasListRoom() {
		return refuse(fmt.Sprintf("Nothing %s: the terminal is too small for the confirmation", action.Changed))
	}
	pins := fmt.Sprintf("%d pins match", len(unlisted))
	if len(unlisted) == 1 {
		pins = "1 pin matches"
	}
	reason := fmt.Sprintf("Nothing %s: %s nothing in the list, and a confirmation in this terminal cannot name every one in full\n", action.Changed, pins)
	cut := make([]string, len(unlisted))
	for i, address := range unlisted {
		cut[i] = "  " + cutAddress(address)
	}
	reason += strings.Join(linesThatFit(cut, "  and %d more", func(lines []string) bool {
		return s.fits(reason + strings.Join(lines, "\n"))
	}), "\n")
	return refuse(reason)
}

func refuse(reason string) tea.Cmd {
	return func() tea.Msg { return ActionRefusedMsg{Reason: reason} }
}

// ConfirmSkipped names the first few pins that the confirmed action leaves out,
// one line each with the reason, and counts the rest. It is empty without pins.
func ConfirmSkipped(reason string, pins []string) string {
	var lines []string
	for _, pin := range pins[:min(len(pins), maxSkippedNames)] {
		lines = append(lines, reason+": "+cutAddress(pin))
	}
	if rest := len(pins) - maxSkippedNames; rest > 0 {
		lines = append(lines, fmt.Sprintf("%s: and %d more", reason, rest))
	}
	return strings.Join(lines, "\n")
}

// cutAddress cuts the middle out of a long address: its end holds the resource
// name and the instance key, which tell it from its siblings.
func cutAddress(address string) string {
	if ansi.StringWidth(address) <= cutWidth {
		return address
	}
	half := (cutWidth - 1) / 2
	runes := []rune(address)
	start := len(runes)
	for width := 0; ; start-- {
		width += ansi.StringWidth(string(runes[start-1]))
		if width > half {
			break
		}
	}
	return ansi.Truncate(address, half, "") + "…" + string(runes[start:])
}

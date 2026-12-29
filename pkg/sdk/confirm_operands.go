package sdk

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
)

// BatchAction words the messages of an action on several resources.
type BatchAction struct {
	Changed  string // what the action does to them, e.g. "tainted"
	question string
}

var (
	BatchTaint   = BatchAction{Changed: "tainted", question: "Taint %s? (will recreate on next apply)"}
	BatchUntaint = BatchAction{Changed: "untainted", question: "Untaint %s?"}
	BatchRemove  = BatchAction{Changed: "removed", question: "Remove %s from state?"}
)

// Confirm asks to run the action on addresses. The question names a single address,
// or counts several, which its lines list in the order given.
func (a BatchAction) Confirm(addresses []string, onYes func() tea.Cmd) InputRequest {
	shown := make([]string, len(addresses))
	for i, address := range addresses {
		shown[i] = Printable(address)
	}
	request := InputConfirm(fmt.Sprintf(a.question, NameOrCount(shown)), onYes)
	if len(shown) > 1 {
		request.Lines = indented(shown)
	}
	return request
}

// NameOrCount returns the only address, or how many there are.
func NameOrCount(addresses []string) string {
	if len(addresses) == 1 {
		return addresses[0]
	}
	return fmt.Sprintf("%d resources", len(addresses))
}

// indented sets each address apart from the rows it wraps onto, which start at the edge.
func indented(addresses []string) []string {
	lines := make([]string, len(addresses))
	for i, address := range addresses {
		lines[i] = "  " + address
	}
	return lines
}

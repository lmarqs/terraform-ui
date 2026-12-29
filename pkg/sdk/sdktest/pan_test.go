package sdktest

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

func TestPanOf_ShouldReturnTheColumnsLeftOfTheView(t *testing.T) {
	panel := ui.NewContentPanel()
	for _, want := range []int{0, 10, 20} {
		if got := PanOf(panel); got != want {
			t.Errorf("PanOf() = %d, want %d", got, want)
		}
		panel.HandleKey(tea.KeyMsg{Type: tea.KeyRight})
	}
}

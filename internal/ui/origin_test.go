package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestUserRequest_ShouldReturnTheRequestAndLeaveOtherMessages(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("state")
	carrier := d.press(tea.KeyEsc)()
	if _, bare := carrier.(sdk.DeactivateMsg); bare {
		t.Fatal("setup: esc returned a bare request")
	}
	if got := UserRequest(carrier); got != (sdk.DeactivateMsg{}) {
		t.Errorf("UserRequest(%T) = %T, want sdk.DeactivateMsg", carrier, got)
	}
	size := tea.WindowSizeMsg{Width: 80}
	if got := UserRequest(size); got != size {
		t.Errorf("UserRequest(%T) = %T, want it unchanged", size, got)
	}
}

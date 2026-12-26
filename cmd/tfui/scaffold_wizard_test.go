package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/scaffold"
)

const previewedHCL = "terraform {\n  bin = \"terraform\"\n}\n"

func newConfirmingWizard() *scaffoldWizard {
	return &scaffoldWizard{
		binary:  "terraform",
		members: []scaffold.DetectedMember{{Path: "envs/prod", Enabled: true}},
		state:   scaffoldConfirm,
		preview: previewedHCL,
	}
}

func key(name string) tea.KeyMsg {
	switch name {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "ctrl+c":
		return tea.KeyMsg{Type: tea.KeyCtrlC}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(name)}
}

func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestScaffoldWizard_GivenTheFinalConfirmation_WhenEnter_ShouldDoNothing(t *testing.T) {
	w := newConfirmingWizard()

	_, cmd := w.Update(key("enter"))

	if w.state != scaffoldConfirm {
		t.Errorf("state = %v, want scaffoldConfirm", w.state)
	}
	if cmd != nil {
		t.Error("Enter returned a command, want none")
	}
}

func TestScaffoldWizard_GivenTheFinalConfirmation_WhenYes_ShouldWriteThePreview(t *testing.T) {
	for _, name := range []string{"y", "Y"} {
		t.Run(name, func(t *testing.T) {
			w := newConfirmingWizard()

			_, cmd := w.Update(key(name))

			if !quits(cmd) {
				t.Fatal("want the wizard to quit")
			}
			if got := w.result(); got != (scaffoldResult{Content: previewedHCL}) {
				t.Errorf("result() = %+v, want the previewed content", got)
			}
			if w.state != scaffoldDone {
				t.Errorf("state = %v, want scaffoldDone", w.state)
			}
		})
	}
}

func TestScaffoldWizard_GivenTheFinalConfirmation_WhenNo_ShouldReturnToTheMembers(t *testing.T) {
	for _, name := range []string{"n", "N", "esc"} {
		t.Run(name, func(t *testing.T) {
			w := newConfirmingWizard()

			_, cmd := w.Update(key(name))

			if w.state != scaffoldReview {
				t.Errorf("state = %v, want scaffoldReview", w.state)
			}
			if cmd != nil {
				t.Error("returned a command, want none")
			}
		})
	}
}

func TestScaffoldWizard_GivenTheFinalConfirmation_WhenQuit_ShouldAbort(t *testing.T) {
	for _, name := range []string{"q", "ctrl+c"} {
		t.Run(name, func(t *testing.T) {
			w := newConfirmingWizard()

			_, cmd := w.Update(key(name))

			if !quits(cmd) {
				t.Fatal("want the wizard to quit")
			}
			if got := w.result(); got != (scaffoldResult{Aborted: true}) {
				t.Errorf("result() = %+v, want aborted", got)
			}
		})
	}
}

func TestScaffoldWizard_GivenTheFinalConfirmation_ShouldNameOnlyKeysThatWork(t *testing.T) {
	view := newConfirmingWizard().View()

	if !strings.HasSuffix(view, "Write this file? (y/n)\n\ny write · n back · q abort") {
		t.Errorf("view = %q, want the question followed by the hint line", view)
	}
}

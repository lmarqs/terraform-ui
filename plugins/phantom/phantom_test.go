package phantom

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func TestPlugin_Lifecycle(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)

	if p.ID() != "phantom" {
		t.Errorf("ID() = %q, want %q", p.ID(), "phantom")
	}
	if p.Name() != "Phantom Changes" {
		t.Errorf("Name() = %q, want %q", p.Name(), "Phantom Changes")
	}
	if p.Description() == "" {
		t.Error("Description() should not be empty")
	}
	if err := p.Configure(map[string]interface{}{}); err != nil {
		t.Errorf("Configure() = %v, want nil", err)
	}
	if cmd := p.Init(&sdk.PluginDeps{Service: svc}); cmd != nil {
		t.Error("Init() should return nil cmd")
	}
	if p.Ready() {
		t.Error("Ready() should be false before analysis")
	}
}

func TestUpdate_WhenUnknownMsg_ShouldReturnSelfWithNoCmd(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)

	type unknownMsg struct{}
	result, cmd := p.Update(unknownMsg{})
	if cmd != nil {
		t.Errorf("Update(unknownMsg) cmd = %v, want nil", cmd)
	}
	if result != p {
		t.Error("Update(unknownMsg) returned different plugin reference")
	}
}

func TestView_WhenInvalidStatus_ShouldReturnEmptyString(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.status = sdk.Status(99)

	view := p.View(80, 24)
	if view != "" {
		t.Errorf("View(invalid status) = %q, want empty", view)
	}
}

func TestAnalyze_GivenForgetMoveAndImport_ShouldCountAsWithoutThem(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)

	p.Analyze(&sdk.PlanSummary{Changes: []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionForget},
		{Resource: sdk.Resource{Address: "b"}, Action: sdk.ActionUpdate, IsPhantom: true},
		{Resource: sdk.Resource{Address: "c"}, Action: sdk.ActionMove},
		{Resource: sdk.Resource{Address: "d"}, Action: sdk.ActionUpdate},
		{Resource: sdk.Resource{Address: "e"}, Action: sdk.ActionImport},
	}})

	if p.TotalCount() != 2 || p.RealCount() != 1 || p.PhantomCount() != 1 {
		t.Errorf("total, real, phantom = %d, %d, %d; want 2, 1, 1", p.TotalCount(), p.RealCount(), p.PhantomCount())
	}
}

func TestKeys_GivenNoRow_ShouldDoNothing(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status sdk.Status
		view   string
	}{
		{"idle", sdk.StatusIdle, "Run a plan first to detect phantom changes..."},
		{"no phantoms", sdk.StatusDone, "No phantom changes detected.\nAll 0 changes are real modifications."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := doneWith(t, nil)
			p.status = tc.status

			for _, key := range []tea.KeyMsg{keyDown, keyEnter, keyRight, keyWrap} {
				if _, cmd := p.Update(key); cmd != nil {
					t.Errorf("%s returned a command", key)
				}
				if got := drawn(p.View(80, 24)); got != tc.view {
					t.Errorf("after %s: View() = %q, want %q", key, got, tc.view)
				}
				if pos, total := p.CursorPosition(); pos != 0 || total != 0 || p.Selected() != 0 {
					t.Errorf("after %s: CursorPosition() = (%d, %d), selected = %d, want none", key, pos, total, p.Selected())
				}
				if got, want := p.Hints(), sdk.HintSetQuit.Hints(); !slices.Equal(got, want) {
					t.Errorf("after %s: Hints() = %v, want %v", key, got, want)
				}
			}
		})
	}
}

func TestView_GivenNoPhantoms_ShouldCountTheRealChanges(t *testing.T) {
	p := New(&sdktest.MockService{}).(*Plugin)
	p.Analyze(&sdk.PlanSummary{Changes: []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "a"}, Action: sdk.ActionUpdate},
		{Resource: sdk.Resource{Address: "b"}, Action: sdk.ActionCreate},
	}})
	if got, want := ansi.Strip(p.View(80, 24)), "All 2 changes are real modifications."; !strings.Contains(got, want) {
		t.Errorf("View() = %q, want %q", got, want)
	}

	p.Analyze(nil)

	if got, want := ansi.Strip(p.View(80, 24)), "All 0 changes are real modifications."; !strings.Contains(got, want) {
		t.Errorf("View() without a summary = %q, want %q", got, want)
	}
	if p.RealCount() != 0 {
		t.Errorf("RealCount() without a summary = %d, want 0", p.RealCount())
	}
}

func TestEnterAndI_ShouldOpenAndCloseTheAttributes(t *testing.T) {
	const list = `Detected 1 phantom change(s) out of 2 total
Their values differ only in null against an absent field.

 > ~ aws_s3_bucket.data  (2 attrs)`
	const open = `Detected 1 phantom change(s) out of 2 total
Their values differ only in null against an absent field.

 v ~ aws_s3_bucket.data  (2 attrs)
   Reason: null on one side, absent on the other
     policy:
       - {"a":null}
       + {}
     secret: (sensitive)
`
	for _, key := range []tea.KeyMsg{keyEnter, {Type: tea.KeyRunes, Runes: []rune{'i'}}} {
		t.Run(key.String(), func(t *testing.T) {
			p := doneWith(t, nil)
			p.Analyze(&sdk.PlanSummary{Changes: []sdk.PlanChange{
				{Resource: sdk.Resource{Address: "aws_s3_bucket.data"}, Action: sdk.ActionUpdate, IsPhantom: true, AttributeDiffs: []sdk.AttributeDiff{
					{Key: "policy", OldValue: `{"a":null}`, NewValue: "{}"},
					{Key: "secret", OldValue: "x", NewValue: "y", Sensitive: true},
				}},
				{Resource: sdk.Resource{Address: "aws_instance.real"}, Action: sdk.ActionUpdate},
			}})

			for _, want := range []string{list, open, list} {
				if got := drawn(p.View(80, 24)); got != want {
					t.Fatalf("View() =\n%s\nwant:\n%s", got, want)
				}
				p.Update(key)
			}
		})
	}
}

// drawn is the view without styles and the padding of the selected row.
func drawn(view string) string {
	lines := strings.Split(ansi.Strip(view), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.Join(lines, "\n")
}

func TestView_GivenTextThatDoesNotPrint_ShouldShowItEscaped(t *testing.T) {
	p := doneWith(t, []sdk.PlanChange{{
		Resource: sdk.Resource{Address: "a.b[\"\x1b[31m\"]"}, Action: sdk.ActionUpdate, IsPhantom: true,
		AttributeDiffs: []sdk.AttributeDiff{{Key: "k\x1b[2J", OldValue: "old\nvalue\r", NewValue: "new\tvalue\x1b[1A"}},
	}})
	p.Update(keyEnter)

	view := ansi.Strip(p.View(80, 20))

	for _, want := range []string{`a.b["\x1b[31m"]`, `k\x1b[2J:`, `- old\nvalue\r`, `+ new\tvalue\x1b[1A`} {
		if !strings.Contains(view, want) {
			t.Errorf("View() =\n%s\nwant %s", view, want)
		}
	}
}

package sdk_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func addresses(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("aws_x.w[%d]", i)
	}
	return out
}

func TestBatchAction_Confirm(t *testing.T) {
	long := `module.app["` + strings.Repeat("界", 1000) + `"].aws_x.web`
	for _, tc := range []struct {
		name      string
		action    sdk.BatchAction
		addresses []string
		prompt    string
		lines     []string
	}{
		{"one", sdk.BatchTaint, addresses(1), "Taint aws_x.w[0]? (will recreate on next apply) (y/n)", nil},
		{"one long address", sdk.BatchRemove, []string{long}, "Remove " + long + " from state? (y/n)", nil},
		{"several, in the order given", sdk.BatchUntaint, []string{"b.b", long, "a.a"}, "Untaint 3 resources? (y/n)", []string{"  b.b", "  " + long, "  a.a"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ran := false
			request := tc.action.Confirm(tc.addresses, func() tea.Cmd { ran = true; return nil })

			if request.Mode != sdk.InputRequestBool || request.Prompt != tc.prompt || !slices.Equal(request.Lines, tc.lines) {
				t.Errorf("Confirm() = %q with the lines %q, want %q with %q", request.Prompt, request.Lines, tc.prompt, tc.lines)
			}
			if request.Callback("n"); ran {
				t.Error("no runs the action")
			}
			if request.Callback("y"); !ran {
				t.Error("yes does not run the action")
			}
		})
	}
}

func TestConfirmSkipped(t *testing.T) {
	for count, want := range map[int]string{
		0: "",
		2: "Kept: aws_x.w[0]\nKept: aws_x.w[1]",
		5: "Kept: aws_x.w[0]\nKept: aws_x.w[1]\nKept: and 3 more",
	} {
		if got := sdk.ConfirmSkipped("Kept", addresses(count)); got != want {
			t.Errorf("ConfirmSkipped(%d pins) = %q, want %q", count, got, want)
		}
	}
}

func TestConfirmSkipped_GivenALongAddress_ShouldCutItsMiddle(t *testing.T) {
	for _, key := range []string{strings.Repeat("k", 1600), strings.Repeat("界", 800)} {
		got := sdk.ConfirmSkipped("Kept", []string{`module.app["` + key + `"].aws_x.web[7]`})
		if !strings.HasPrefix(got, `Kept: module.app["`) || !strings.HasSuffix(got, `"].aws_x.web[7]`) || !strings.Contains(got, "…") {
			t.Errorf("cut address = %q, want its start and end around …", got)
		}
		if width := ansi.StringWidth(strings.TrimPrefix(got, "Kept: ")); width > 110 {
			t.Errorf("cut address takes %d cells, want at most 110", width)
		}
	}
}

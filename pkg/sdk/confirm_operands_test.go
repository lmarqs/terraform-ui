package sdk_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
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

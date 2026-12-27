package plan

import (
	"context"
	"errors"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func assertStdout(t *testing.T, p *Plugin, want string) {
	t.Helper()
	got, err := p.Stdout()
	if err != nil || string(got) != want {
		t.Errorf("Stdout() = %q, %v; want %q", got, err, want)
	}
}

func TestStdout_GivenAPrintedJSONPlan_WhenRefreshRunsAndFails_ShouldBeEmpty(t *testing.T) {
	const first = `{"format_version":"1.2","resource_changes":[]}`
	var fail bool
	svc := &sdktest.MockService{PlanJSONFn: func(context.Context, sdk.PlanOptions) ([]byte, error) {
		if fail {
			return nil, errors.New("reading plan file: gone")
		}
		return []byte(first), nil
	}}
	p := drainActivate(t, newTestPlugin(svc), Input{JSON: true})
	assertStdout(t, p, first)

	fail = true
	failed := jsonMsgFrom(t, p.Refresh())
	assertStdout(t, p, "")

	p.Update(failed)
	assertStdout(t, p, "")
	if got := p.ExitCode(); got != 1 {
		t.Errorf("ExitCode() after the failed run = %d, want 1", got)
	}
}

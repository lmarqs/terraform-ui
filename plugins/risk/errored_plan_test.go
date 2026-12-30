package risk

import (
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

const planFailed = "Plan failed: terraform hit an error, so changes may be missing.\n"

func TestActivate_GivenAPlanThatFailed_ShouldOnlyAddTheLineOnStderrAndExitOne(t *testing.T) {
	critical := reportAssessment(sdk.RiskCritical)
	for name, tc := range map[string]struct {
		input      Input
		assessment sdk.PolicyAssessment
	}{
		"no threshold":        {Input{}, critical},
		"json":                {Input{JSON: true}, critical},
		"threshold met":       {Input{Threshold: ptr("high")}, critical},
		"nothing eligible":    {Input{}, sdk.PolicyAssessment{Status: sdk.AssessmentEmpty}},
		"assessment unusable": {Input{}, partialAssessment()},
	} {
		t.Run(name, func(t *testing.T) {
			run := func(errored bool) *Plugin {
				summary := lifecycleSummary("aws_instance.a")
				summary.Errored = errored
				p, _, _ := newAssessedPlugin(t, summary, tc.assessment)
				runLifecycleCmd(p, p.Activate(tc.input))
				return p
			}

			usual, failed := run(false), run(true)

			want, _ := usual.Stdout()
			if got, err := failed.Stdout(); err != nil || string(got) != string(want) {
				t.Errorf("Stdout() = %q, %v, want that of any plan %q", got, err, want)
			}
			if got, want := failed.View(100, 20), usual.View(100, 20); got != want {
				t.Errorf("View() =\n%s\nwant that of any plan:\n%s", got, want)
			}
			if got, want := string(failed.Stderr()), planFailed+string(usual.Stderr()); got != want {
				t.Errorf("Stderr() = %q, want %q", got, want)
			}
			if got := failed.ExitCode(); got != 1 {
				t.Errorf("ExitCode() = %d, want 1", got)
			}
		})
	}
}

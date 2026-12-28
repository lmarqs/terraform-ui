package risk

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

const planFailed = "Plan failed: terraform hit an error, so changes may be missing."

func TestActivate_GivenAPlanThatFailed_ShouldFailWithoutAReport(t *testing.T) {
	low := reportAssessment(sdk.RiskLow)
	critical := reportAssessment(sdk.RiskCritical)
	for _, tc := range []struct {
		name       string
		input      Input
		assessment sdk.PolicyAssessment
		wantStderr string
	}{
		{"no threshold", Input{}, low, planFailed + "\n"},
		{"json", Input{JSON: true}, low, planFailed + "\n"},
		{"below the threshold", Input{Threshold: ptr("high")}, low, planFailed + "\n"},
		{"threshold met", Input{Threshold: ptr("high")}, critical, planFailed + "\n"},
		{"nothing eligible", Input{}, sdk.PolicyAssessment{Status: sdk.AssessmentEmpty}, planFailed + "\n"},
		{"assessment unusable", Input{}, partialAssessment(), planFailed + "\nrisk unavailable: result_invalid\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			summary := lifecycleSummary("aws_instance.a")
			summary.Errored = true
			p, _, _ := newAssessedPlugin(t, summary, tc.assessment)

			runLifecycleCmd(p, p.Activate(tc.input))

			if out, err := p.Stdout(); err != nil || len(out) != 0 {
				t.Errorf("Stdout() = %q, %v, want no report", out, err)
			}
			if got := string(p.Stderr()); got != tc.wantStderr {
				t.Errorf("Stderr() = %q, want %q", got, tc.wantStderr)
			}
			if got := p.ExitCode(); got != 1 {
				t.Errorf("ExitCode() = %d, want 1", got)
			}
			if got := p.Status(); got != sdk.StatusError {
				t.Errorf("Status() = %v, want an error", got)
			}
		})
	}
}

func TestView_GivenAPlanThatFailed_ShouldSaySoAboveTheClassifiedChanges(t *testing.T) {
	for _, tc := range []struct {
		name       string
		assessment sdk.PolicyAssessment
		height     int
		want       []string
	}{
		{"classified", reportAssessment(sdk.RiskLow), 20, []string{"LOW (1)", "aws_instance.a"}},
		{"classified, 1 row", reportAssessment(sdk.RiskLow), 1, nil},
		{"partial", partialAssessment(), 20, []string{"aws_instance.a"}},
		{"nothing eligible", sdk.PolicyAssessment{Status: sdk.AssessmentEmpty}, 20, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			summary := lifecycleSummary("aws_instance.a")
			summary.Errored = true
			p, _, _ := newAssessedPlugin(t, summary, tc.assessment)
			runLifecycleCmd(p, p.Activate(Input{}))

			view := ansi.Strip(p.View(100, tc.height))

			if !strings.HasPrefix(view, planFailed) {
				t.Errorf("view should start with %q:\n%s", planFailed, view)
			}
			for _, want := range tc.want {
				if !strings.Contains(view, want) {
					t.Errorf("view should contain %q:\n%s", want, view)
				}
			}
			for _, claim := range []string{"Risk: low", "No eligible mutations"} {
				if strings.Contains(view, claim) {
					t.Errorf("view claims a complete assessment with %q:\n%s", claim, view)
				}
			}
		})
	}
}

func TestHints_GivenAPlanThatFailed_ShouldOfferARetryOnlyWhereTheAssessmentFailedToo(t *testing.T) {
	for name, tc := range map[string]struct {
		assessment sdk.PolicyAssessment
		want       bool
	}{
		"usable assessment":   {reportAssessment(sdk.RiskLow), false},
		"unusable assessment": {partialAssessment(), true},
	} {
		t.Run(name, func(t *testing.T) {
			summary := lifecycleSummary("aws_instance.a")
			summary.Errored = true
			p, _, _ := newAssessedPlugin(t, summary, tc.assessment)
			runLifecycleCmd(p, p.Activate(Input{}))

			_, cmd := p.Update(ctrlR)

			if got := cmd != nil; got != tc.want {
				t.Errorf("ctrl+r asked again = %v, want %v", got, tc.want)
			}
		})
	}
}

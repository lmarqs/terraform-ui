package ui

import (
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestApp_WhenAPlanCompletes_ShouldUnpinWhatItLeavesUnchangedUnlessItFailed(t *testing.T) {
	const changed = "aws_s3_bucket.logs"
	for _, tc := range []struct {
		name    string
		summary sdk.PlanSummary
		kept    bool
	}{
		{"loaded plan that failed", sdk.PlanSummary{Preseeded: true, Incomplete: true, Errored: true}, true},
		{"run plan that failed", sdk.PlanSummary{Incomplete: true, Errored: true}, true},
		{"complete plan", sdk.PlanSummary{}, false},
		{"loaded complete plan", sdk.PlanSummary{Preseeded: true}, false},
		{"targeted plan", sdk.PlanSummary{Incomplete: true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.summary.Changes = []sdk.PlanChange{{Resource: sdk.Resource{Address: changed}, Action: sdk.ActionUpdate}}
			app, msgs := newReviewedPlanApp(t, []string{changed, prunedPin}, &tc.summary)

			deliver(&app, msgs...)

			pins := app.holder.current.Pins
			if !pins.Contains(changed) {
				t.Errorf("pins = %v, want %s kept", pins, changed)
			}
			if got := pins.Contains(prunedPin); got != tc.kept {
				t.Errorf("%s, which the plan does not change, kept = %v, want %v", prunedPin, got, tc.kept)
			}
		})
	}
}

func TestApp_WhenARefreshOnlyPlanCompletes_ShouldKeepThePinsOfWhatItRecords(t *testing.T) {
	const drifted = "local_file.a"
	summary := &sdk.PlanSummary{Preseeded: true, Drift: []sdk.DriftChange{{Address: drifted, Action: sdk.ActionDelete}}}
	app, msgs := newReviewedPlanApp(t, []string{drifted, prunedPin}, summary)

	deliver(&app, msgs...)

	if pins := app.holder.current.Pins; !pins.Contains(drifted) || pins.Contains(prunedPin) {
		t.Errorf("pins = %v, want only %s", pins, drifted)
	}
}

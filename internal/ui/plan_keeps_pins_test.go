package ui

import (
	"slices"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestApp_WhenAPlanCompletes_ShouldKeepEveryPin(t *testing.T) {
	const changed = "aws_s3_bucket.logs"
	for _, tc := range []struct {
		name    string
		summary sdk.PlanSummary
	}{
		{"loaded plan that failed", sdk.PlanSummary{Preseeded: true, Incomplete: true, Errored: true}},
		{"run plan that failed", sdk.PlanSummary{Incomplete: true, Errored: true}},
		{"complete plan", sdk.PlanSummary{}},
		{"loaded complete plan", sdk.PlanSummary{Preseeded: true}},
		{"targeted plan", sdk.PlanSummary{Incomplete: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.summary.Changes = []sdk.PlanChange{{Resource: sdk.Resource{Address: changed}, Action: sdk.ActionUpdate}}
			pins := sdk.Pins{changed, unchangedPin}
			app, msgs := newReviewedPlanApp(t, pins, &tc.summary)

			deliver(&app, msgs...)

			if got := app.holder.current.Pins; !slices.Equal(got, pins) {
				t.Errorf("pins = %v, want %v", got, pins)
			}
		})
	}
}

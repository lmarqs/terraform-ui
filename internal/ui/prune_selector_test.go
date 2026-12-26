package ui

import (
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// Terraform reads a pin without an instance key as every instance of the
// resource, so the prune must not compare it to the planned addresses exactly.
func TestPlanCompletedEvent_GivenAPin_ShouldKeepItOnlyWhileItSelectsAChange(t *testing.T) {
	summary := &sdk.PlanSummary{}
	for _, addr := range []string{
		`module.app["blue"].aws_instance.api`,
		"aws_instance.web[0]",
		`aws_s3_bucket.logs["k"]`,
		"aws_instance.webserver",
	} {
		summary.Changes = append(summary.Changes, sdk.PlanChange{Resource: sdk.Resource{Address: addr}})
	}
	cases := []struct {
		pin  string
		kept bool
	}{
		{"aws_instance.web", true},
		{"aws_s3_bucket.logs", true},
		{"aws_instance.webserver", true},
		{`module.app["blue"].aws_instance.api`, true},
		{"aws_instance.webs", false},
		{"aws_instance.db", false},
	}
	for _, tc := range cases {
		t.Run(tc.pin, func(t *testing.T) {
			app := setupTestAppWithBusyPlugin(false)
			app.Init()
			app.holder.current = app.holder.current.WithPins(sdk.Pins{tc.pin})
			app.activePlugin = app.registry.All()[0]

			model, _ := app.Update(sdk.PlanCompletedEvent{Context: app.holder.current, Summary: summary})
			app = model.(App)

			if got := app.holder.current.Pins.Contains(tc.pin); got != tc.kept {
				t.Errorf("pin kept = %v, want %v", got, tc.kept)
			}
		})
	}
}

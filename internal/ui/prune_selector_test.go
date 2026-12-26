package ui

import (
	"reflect"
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
		`aws_sqs_queue.jobs["a[0]"]`,
		`aws_sns_topic.alerts["["]`,
		`aws_iam_role.app["say [\"hi\"]"]`,
		`module.app["blue"].aws_lambda_function.fn[1]`,
		"malformed]",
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
		{"aws_sqs_queue.jobs", true},
		{`aws_sqs_queue.jobs["a[0]"]`, true},
		{"aws_sns_topic.alerts", true},
		{"aws_iam_role.app", true},
		{`module.app["blue"].aws_lambda_function.fn`, true},
		{"module.app.aws_lambda_function.fn", false},
		{"malformed]", true},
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

// The stale instance pin is also selected by the live pin on its resource, which
// must survive the prune.
func TestPlanCompletedEvent_GivenAStaleInstanceOfALivePin_ShouldPruneOnlyTheInstance(t *testing.T) {
	app := setupTestAppWithBusyPlugin(false)
	app.Init()
	app.holder.current = app.holder.current.WithPins(sdk.Pins{"aws_instance.web", "aws_instance.web[5]"})
	app.activePlugin = app.registry.All()[0]
	summary := &sdk.PlanSummary{Changes: []sdk.PlanChange{{Resource: sdk.Resource{Address: "aws_instance.web[0]"}}}}

	app = update(t, app, sdk.PlanCompletedEvent{Context: app.holder.current, Summary: summary})

	if got, want := app.holder.current.Pins, (sdk.Pins{"aws_instance.web"}); !reflect.DeepEqual(got, want) {
		t.Errorf("pins after the prune = %q, want %q", got, want)
	}
}

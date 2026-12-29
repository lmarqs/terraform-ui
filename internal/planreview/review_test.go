package planreview

import (
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func issue(r *Review) sdk.AssessmentID {
	run, _ := r.Issue()
	return run
}

func mustComplete(t *testing.T, r *Review, run sdk.AssessmentID) {
	t.Helper()
	if !r.Complete(run) {
		t.Fatalf("setup: Complete(%d) = false, want true", run)
	}
}

// events are what can happen after a plan ran, and whether they end it.
var events = []struct {
	name   string
	happen func(r *Review)
	ends   bool
}{
	{"nothing", func(*Review) {}, false},
	{"a later run issued", func(r *Review) { r.Issue() }, false},
	{"an invalidation", (*Review).Invalidate, true},
}

func TestCurrent_GivenAnIssuedRun_WhenSomethingHappens_ShouldEndOnlyWithWhatOutdatesThePlan(t *testing.T) {
	for _, completed := range []bool{false, true} {
		for _, tc := range events {
			name := "running/" + tc.name
			if completed {
				name = "completed/" + tc.name
			}
			t.Run(name, func(t *testing.T) {
				r := New()
				run := issue(r)
				if completed {
					mustComplete(t, r, run)
				}

				tc.happen(r)

				if got := r.Current(run); got == tc.ends {
					t.Errorf("Current = %v, want %v", got, !tc.ends)
				}
				if got := r.Complete(run); got == tc.ends {
					t.Errorf("Complete = %v, want %v", got, !tc.ends)
				}
			})
		}
	}
}

func TestIssue_GivenWhatCanHappenToAPlan_ShouldEndTheContextOnlyWithThePlan(t *testing.T) {
	for _, tc := range events {
		t.Run(tc.name, func(t *testing.T) {
			r := New()
			run, ctx := r.Issue()
			mustComplete(t, r, run)

			tc.happen(r)

			if ended := ctx.Err() != nil; ended != tc.ends {
				t.Errorf("context ended = %v, want %v", ended, tc.ends)
			}
		})
	}
}

func TestIssue_GivenAnInvalidation_ShouldIssueACurrentRunWithAnOpenContext(t *testing.T) {
	r := New()
	issue(r)
	r.Invalidate()

	run, ctx := r.Issue()

	if !r.Current(run) || ctx.Err() != nil {
		t.Errorf("Current = %v, context error = %v, want a current run with an open context", r.Current(run), ctx.Err())
	}
}

func TestIssue_GivenInvalidationsBetweenRuns_ShouldNumberEveryRunAboveTheLast(t *testing.T) {
	r := New()
	var last sdk.AssessmentID
	for i := range 6 {
		run := issue(r)
		if run <= last {
			t.Fatalf("run %d is numbered %d, want more than %d", i, run, last)
		}
		last = run
		if i%2 == 1 {
			r.Invalidate()
		}
	}
}

func TestComplete_GivenANewerRunCompleted_ShouldRefuseTheOlderRun(t *testing.T) {
	r := New()
	older, newer := issue(r), issue(r)
	mustComplete(t, r, newer)

	if r.Current(older) {
		t.Error("the older run is current, want it superseded")
	}
	if r.Complete(older) {
		t.Error("the older run completed, want it refused")
	}
	if !r.Current(newer) {
		t.Error("the newer run is not current after the refusal")
	}
}

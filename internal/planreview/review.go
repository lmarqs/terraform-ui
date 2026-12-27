// Package planreview decides whether the plan the user reviewed may still be
// applied. It numbers the host's requests, one of which identifies each plan run.
package planreview

import (
	"context"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// Review is shared by App copies and used only on the Update loop. The contexts
// it issues may be read anywhere.
type Review struct {
	issued    sdk.AssessmentID
	floor     sdk.AssessmentID // the first run issued after the last invalidation
	completed sdk.AssessmentID
	ranIn     *sdk.Context // of the reviewed plan, nil once another Context replaced it

	ctx    context.Context
	cancel context.CancelFunc
}

// New returns a Review without a plan.
func New() *Review {
	r := &Review{}
	r.ctx, r.cancel = context.WithCancel(context.Background())
	return r
}

// Issue returns the next run's number, which is never zero nor reused, and a
// context that ends at the next invalidation.
func (r *Review) Issue() (sdk.AssessmentID, context.Context) {
	r.issued++
	return r.issued, r.ctx
}

// Invalidate ends every run issued so far, because the configuration or state
// changed, or because terraform applied the plan, whatever the result.
func (r *Review) Invalidate() {
	r.floor = r.issued + 1
	r.cancel()
	r.ctx, r.cancel = context.WithCancel(context.Background())
}

// ContextReplaced invalidates, unless the replacement is the unpin a completed
// plan causes, which leaves the plans that ran before it current.
func (r *Review) ContextReplaced(reason sdk.ContextChangeReason) {
	if reason != sdk.ContextPinsPruned {
		r.Invalidate()
		r.ranIn = nil
	}
}

// Complete makes run, planned in ranIn, the reviewed plan. It returns false and
// changes nothing when run is not Current.
func (r *Review) Complete(run sdk.AssessmentID, ranIn *sdk.Context) bool {
	if !r.Current(run) {
		return false
	}
	r.completed, r.ranIn = run, ranIn
	return true
}

// Current reports whether the plan of run may be applied: nothing invalidated it
// and no newer run completed. A run is current from the moment it is issued.
func (r *Review) Current(run sdk.AssessmentID) bool {
	return run >= r.floor && run >= r.completed
}

// Targeted reports whether the reviewed plan ran with pins, even if its own unpin
// has removed them all since. Only a Context change other than that unpin ends it.
func (r *Review) Targeted() bool {
	return r.ranIn != nil && r.ranIn.Pins.HasAny()
}

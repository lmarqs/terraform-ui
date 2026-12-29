package apply

import "github.com/lmarqs/terraform-ui/pkg/sdk"

// Input is the typed DTO carrying parsed CLI flags into the apply plugin's
// lifecycle. The flags that go to terraform are in the Context's settings.
type Input struct {
	// AutoApprove skips the confirm step and starts the apply immediately.
	AutoApprove bool
	// Plan is the reviewed plan the confirmation describes. nil when no reviewed
	// plan was handed over.
	Plan *sdk.PlanSummary
	// Risk is the plan's risk as one rendered line, empty when there is none to show.
	Risk string
	// Targeted marks a plan that covers only its targets.
	Targeted bool
}

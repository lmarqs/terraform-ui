package apply

import "github.com/lmarqs/terraform-ui/pkg/sdk"

// Input is the typed DTO carrying parsed CLI flags into the apply plugin's
// lifecycle. cmd/tfui/apply_command.go binds cobra flags directly into this
// struct and hands it to Plugin.Activate.
type Input struct {
	// AutoApprove skips the confirm step and starts the apply immediately.
	AutoApprove bool
	// Targets are passed to terraform's `-target=` flag on a one-shot apply
	// (no plan file). Ignored when a staged plan file is present, per
	// terraform's own constraint (ADR-0019).
	Targets []string
	// JSON signals the caller wants JSON-shaped stdout. Apply has no stdout
	// content today; the field exists for symmetry with other plugins.
	JSON bool
	// Plan is the reviewed plan the confirmation describes. nil when no reviewed
	// plan was handed over.
	Plan *sdk.PlanSummary
	// Risk is the plan's risk as one rendered line, empty when there is none to show.
	Risk string
	// Targeted marks a plan that covers only its targets.
	Targeted bool
	// Destroy marks a plan made with -destroy.
	Destroy bool
	// ModeLabel names the mode of a plan that is not a normal one, such as "destroy".
	ModeLabel string
}

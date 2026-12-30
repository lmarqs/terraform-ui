package sdk

import (
	"fmt"
	"strings"
)

// ErroredPlanNotice says that a plan with Errored set shows only part of the changes.
const ErroredPlanNotice = "Plan failed: terraform hit an error, so changes may be missing."

// OutputChange is a change to a root output value. It carries no value: an output
// may be sensitive, and only its name and action are shown.
type OutputChange struct {
	Name   string
	Action Action
}

// ActionInvocation is a provider action that applying the plan invokes.
type ActionInvocation struct {
	Address string
	Trigger string // e.g. "AfterCreate of aws_instance.web"; empty for one asked for with -invoke
}

// PlanSummary holds the resource and output changes from a terraform plan
// along with aggregate counts by action type, which follow terraform's: a replacement
// is one create and one delete, and an import that also changes something counts in both.
type PlanSummary struct {
	// JSON is terraform's document that the plan was parsed from, byte for byte.
	JSON           []byte
	PolicyEvidence *PolicyEvidence
	Changes        []PlanChange
	ToCreate       int
	ToUpdate       int
	ToDelete       int
	ToRead         int
	ToForget       int
	ToMove         int
	ToImport       int
	Outputs        []OutputChange
	Invocations    []ActionInvocation
	// Preseeded marks a plan loaded with -plan instead of made by terraform for
	// the request, so the request's options, such as its targets, say nothing
	// about what it covers.
	Preseeded bool
	// AppliedFile is what an apply of a loaded plan gives terraform, a path or "-" for
	// stdin. It is empty when an apply takes the file that the request named.
	AppliedFile string
	// Incomplete is terraform's "complete": false: changes are left out, as with -target.
	Incomplete bool
	// Errored is terraform's "errored": true: the plan failed, so it holds only part of the changes.
	Errored bool
	// Destroy marks a plan made with -destroy, which its JSON does not say.
	Destroy bool
	// RefreshOnly marks a refresh-only plan. Its Changes happened outside terraform, and
	// applying it only records them in the state, so they are in none of the counts above.
	RefreshOnly bool
}

// Marks renders what follows the counts of a plan that is not a full, normal one, e.g.
// " [targeted] [destroy]". The caller knows whether the plan covers only its targets.
func (s *PlanSummary) Marks(targeted bool) string {
	marks := ""
	if targeted {
		marks += " " + StyleUpdate.Render("[targeted]")
	}
	if s.Destroy {
		marks += " " + StyleUpdate.Render("[destroy]")
	}
	if s.RefreshOnly {
		marks += " " + StyleUpdate.Render("[refresh-only]")
	}
	return marks
}

// PlainSummary is the line that terraform prints for the plan, without styles. Terraform
// prints none for a refresh-only plan.
func (s *PlanSummary) PlainSummary() string {
	if s.RefreshOnly {
		return fmt.Sprintf("Plan: %d changed outside terraform [refresh-only]", len(s.Changes))
	}
	line := "Plan: "
	if s.ToImport > 0 {
		line += fmt.Sprintf("%d to import, ", s.ToImport)
	}
	line += fmt.Sprintf("%d to add, %d to change, %d to destroy.", s.ToCreate, s.ToUpdate, s.ToDelete)
	if invocations := len(s.Invocations); invocations > 0 {
		line += fmt.Sprintf(" Actions: %d to invoke.", invocations)
	}
	return line
}

// SummaryLine renders the action counts as a single styled line, e.g.
// "Plan: 1 to add, 2 to change", omitting any action with a zero count. It
// returns a faint "Plan: no changes" when nothing will change.
func (s *PlanSummary) SummaryLine() string {
	parts := []string{}
	if s.RefreshOnly && len(s.Changes) > 0 {
		parts = append(parts, StyleUpdate.Render(fmt.Sprintf("%d changed outside terraform", len(s.Changes))))
	}
	if s.ToImport > 0 {
		parts = append(parts, StyleKey.Render(fmt.Sprintf("%d to import", s.ToImport)))
	}
	if s.ToCreate > 0 {
		parts = append(parts, StyleCreate.Render(fmt.Sprintf("%d to add", s.ToCreate)))
	}
	if s.ToUpdate > 0 {
		parts = append(parts, StyleUpdate.Render(fmt.Sprintf("%d to change", s.ToUpdate)))
	}
	if s.ToDelete > 0 {
		parts = append(parts, StyleDelete.Render(fmt.Sprintf("%d to destroy", s.ToDelete)))
	}
	if s.ToMove > 0 {
		parts = append(parts, StyleKey.Render(fmt.Sprintf("%d to move", s.ToMove)))
	}
	if s.ToForget > 0 {
		parts = append(parts, StyleUpdate.Render(fmt.Sprintf("%d to forget", s.ToForget)))
	}
	switch outputs := len(s.Outputs); {
	case outputs == 1:
		parts = append(parts, StyleKey.Render("1 output to change"))
	case outputs > 1:
		parts = append(parts, StyleKey.Render(fmt.Sprintf("%d outputs to change", outputs)))
	}
	switch invocations := len(s.Invocations); {
	case invocations == 1:
		parts = append(parts, StyleKey.Render("1 action to invoke"))
	case invocations > 1:
		parts = append(parts, StyleKey.Render(fmt.Sprintf("%d actions to invoke", invocations)))
	}
	if len(parts) == 0 {
		return StyleFaint.Render("Plan: no changes")
	}
	return "Plan: " + strings.Join(parts, ", ")
}

// ModuleGroup represents a set of plan changes that belong to the same terraform
// module, along with an action summary for quick aggregate display.
type ModuleGroup struct {
	Module  string
	Summary ActionSummary
	Changes []PlanChange
}

// ActionSummary holds counts of changes grouped by action type within a module.
type ActionSummary struct {
	Add     int
	Change  int
	Destroy int
	Replace int
}

// Mutations is Changes without forget, move and import, which change which
// objects terraform manages and under which address, not the objects. A refresh-only
// plan has none.
func (s *PlanSummary) Mutations() []PlanChange {
	if s.RefreshOnly {
		return nil
	}
	var mutations []PlanChange
	for _, change := range s.Changes {
		switch change.Action {
		case ActionForget, ActionMove, ActionImport:
		default:
			mutations = append(mutations, change)
		}
	}
	return mutations
}

// Empty reports that applying the plan changes and invokes nothing.
func (s *PlanSummary) Empty() bool {
	return len(s.Changes) == 0 && len(s.Outputs) == 0 && len(s.Invocations) == 0
}

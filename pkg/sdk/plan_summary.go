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

// DriftChange is an object that changed outside terraform, as a refresh-only plan
// records it in the state. It carries no value: an attribute may be sensitive.
type DriftChange struct {
	Address string
	Action  Action
}

// ActionInvocation is a provider action that applying the plan invokes.
type ActionInvocation struct {
	Address string
	Trigger string // e.g. "AfterCreate of aws_instance.web"; empty for one asked for with -invoke
}

// PlanSummary holds the resource and output changes from a terraform plan
// along with aggregate counts by action type.
type PlanSummary struct {
	PolicyEvidence *PolicyEvidence
	Changes        []PlanChange
	ToCreate       int
	ToUpdate       int
	ToDelete       int
	ToReplace      int
	ToRead         int
	ToForget       int
	ToMove         int
	ToImport       int
	// Drift is what a refresh-only plan records. It stays apart from Changes because
	// applying it changes only the state.
	Drift       []DriftChange
	Outputs     []OutputChange
	Invocations []ActionInvocation
	// Preseeded marks a plan loaded with -plan instead of made by terraform for
	// the request, so the request's options, such as its targets, say nothing
	// about what it covers.
	Preseeded bool
	// Incomplete is terraform's "complete": false: changes are left out, as with -target.
	Incomplete bool
	// Errored is terraform's "errored": true: the plan failed, so it holds only part of the changes.
	Errored bool
}

// SummaryLine renders the action counts as a single styled line, e.g.
// "Plan: 1 to add, 2 to change", omitting any action with a zero count. It
// returns a faint "Plan: no changes" when nothing will change.
func (s *PlanSummary) SummaryLine() string {
	parts := []string{}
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
	if s.ToReplace > 0 {
		parts = append(parts, StyleReplace.Render(fmt.Sprintf("%d to replace", s.ToReplace)))
	}
	if s.ToMove > 0 {
		parts = append(parts, StyleKey.Render(fmt.Sprintf("%d to move", s.ToMove)))
	}
	if s.ToForget > 0 {
		parts = append(parts, StyleUpdate.Render(fmt.Sprintf("%d to forget", s.ToForget)))
	}
	if drift := len(s.Drift); drift > 0 {
		parts = append(parts, StyleKey.Render(fmt.Sprintf("%d changed outside Terraform", drift)))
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

// PhantomResult holds the outcome of phantom change detection, including counts
// and the addresses of resources identified as phantom (cosmetic-only) changes.
type PhantomResult struct {
	PhantomCount     int
	RealCount        int
	PhantomAddresses []string
}

// Mutations is Changes without forget, move and import, which change which
// objects terraform manages and under which address, not the objects.
func (s *PlanSummary) Mutations() []PlanChange {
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

// Empty reports that applying the plan changes, records and invokes nothing.
func (s *PlanSummary) Empty() bool {
	return len(s.Changes) == 0 && len(s.Drift) == 0 && len(s.Outputs) == 0 && len(s.Invocations) == 0
}

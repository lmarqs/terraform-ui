package sdk

import "strings"

// Action represents the type of change terraform will make to a resource
// (create, update, delete, replace variants, forget, move, or import).
type Action string

const (
	ActionCreate           Action = "create"
	ActionRead             Action = "read"
	ActionUpdate           Action = "update"
	ActionDelete           Action = "delete"
	ActionDeleteThenCreate Action = "delete-then-create"
	ActionCreateThenDelete Action = "create-then-delete"
	ActionNoOp             Action = "no-op"
	ActionForget           Action = "forget"
	// ActionMove is a pure address move, which terraform reports as a no-op with previous_address.
	ActionMove Action = "move"
	// ActionImport is a pure import, which terraform reports as a no-op with importing.
	ActionImport Action = "import"
)

// PlanChange represents a single resource change in a terraform plan, including
// the action to be taken, attribute-level diffs, computed risk, and phantom status.
type PlanChange struct {
	Resource       Resource
	Action         Action
	AttributeDiffs []AttributeDiff
	Risk           RiskLevel
	IsPhantom      bool
	// PreviousAddress is the address the resource moves from, empty unless it moves.
	PreviousAddress string
	// ImportID is what the resource is imported from, as text to show, empty unless it is imported.
	ImportID string
}

// Note says what the action symbol does not: that the resource is forgotten, and
// where it moves or is imported from. It is empty for any other change.
func (c PlanChange) Note() string {
	var notes []string
	if c.Action == ActionForget {
		notes = append(notes, "will no longer be managed by Terraform")
	}
	if c.PreviousAddress != "" {
		notes = append(notes, "moved from "+c.PreviousAddress)
	}
	if c.ImportID != "" {
		notes = append(notes, "imported from "+c.ImportID)
	}
	return strings.Join(notes, ", ")
}

// AttributeDiff represents a change to a single resource attribute,
// capturing the old and new values along with sensitivity and force-new flags.
type AttributeDiff struct {
	Key       string
	OldValue  string
	NewValue  string
	Sensitive bool
	ForcesNew bool
}

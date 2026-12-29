package sdk

import "io"

// ApplyOptions holds all options for a terraform apply operation.
type ApplyOptions struct {
	PlanFile    string
	AutoApprove bool
	ExtraArgs   []string // follow every flag, as typed after --; an apply of PlanFile gets none
	Writer      io.Writer
}

package sdk

import "io"

// ApplyOptions holds all options for a terraform apply operation.
type ApplyOptions struct {
	PlanFile    string
	AutoApprove bool
	ExtraArgs   []string // follow every flag, as typed after --, and come before PlanFile
	Writer      io.Writer
}

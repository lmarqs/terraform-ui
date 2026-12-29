package sdk

import "io"

// InitOptions holds all options for a terraform init operation.
type InitOptions struct {
	Writer io.Writer // receives streaming output; nil = discard
}

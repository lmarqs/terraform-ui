package sdk

import "io"

// InitOptions holds all options for a terraform init operation.
//
// Every field maps to a flag of terraform init; tfui never forwards arbitrary
// flag strings. A nil *bool means that nobody chose, so terraform decides. The lock flags come from the TerraformSettings of the Service.
type InitOptions struct {
	Upgrade       *bool
	Reconfigure   *bool
	Backend       BackendMode
	BackendConfig []string
	ForceCopy     bool
	Get           *bool
	FromModule    string
	PluginDir     []string
	Writer        io.Writer // receives streaming output; nil = discard
}

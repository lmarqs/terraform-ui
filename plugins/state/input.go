package state

// Input is the typed input port for the state plugin.
//
// Subcommand and Targets carry `tfui state taint` and `tfui state untaint`, which terraform
// does not have. When Subcommand is empty the plugin boots its interactive browser;
// otherwise it executes the subcommand against Targets and exits.
type Input struct {
	JSON       bool
	Subcommand string
	Targets    []string
}

package sdk

// TerraformSettings are the settings a Context resolves for the terraform commands it
// runs. Each command gets those it has a flag for; a zero field adds no flag.
type TerraformSettings struct {
	VarFiles    []string
	Vars        map[string]string
	Parallelism string
	Lock        LockMode
	LockTimeout LockTimeout
	// Typed follow the other settings, so that terraform lets them win.
	Typed TypedFlags
}

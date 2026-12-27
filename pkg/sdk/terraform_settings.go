package sdk

// TerraformSettings are the settings a Context resolves for the terraform commands it
// runs. Each command gets those it has a flag for; a zero field adds no flag.
type TerraformSettings struct {
	VarFiles    []string
	Vars        map[string]string
	Parallelism int // 0 = terraform's default
	Lock        LockMode
	LockTimeout LockTimeout
}

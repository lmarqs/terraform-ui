package sdk

// Context is the immutable snapshot of the complete terraform operating
// environment: project + chdir + workspace + resolved execution parameters
// (var-files, vars, parallelism, lock, lock-timeout, extra-args, pins,
// scoped Service). The app owns one Context at a time and replaces
// it atomically on chdir, workspace, or pin changes — never patches it.
//
// Plugins read Context fresh at the top of every terraform-affecting
// operation. Captured Context values are safe to share across goroutines
// because they are never mutated after construction.
//
// See ADR-0018 (atomic context replacement) and ADR-0019 (unidirectional data
// flow) for rationale.
type Context struct {
	// Chdir is the relative member path (e.g., "modules/vpc").
	Chdir Chdir
	// WorkingDir is the absolute path of the active chdir.
	WorkingDir string
	// Workspace is the active terraform workspace.
	Workspace Workspace
	// Service is the terraform service scoped to WorkingDir and bound to
	// TerraformSettings.
	Service Service

	// Pins are the user-selected resource addresses scoped to this Context.
	// They become terraform -target flags when PlanOptions is built.
	// Pins die on context switch — they are part of the snapshot, not a sidecar.
	Pins Pins
	// PrunedPins are the last pins, when the App unpinned them all because a completed
	// plan changed none of them. They are no pins: only a plan that would do more harm
	// without targets, such as a destroy plan, still covers them.
	PrunedPins Pins

	// ExtraArgs is the CLI passthrough (-- args) carried into terraform.
	ExtraArgs []string

	// TerraformSettings are the resolved settings of this Context. Set them with
	// WithSettings, which binds Service to them.
	TerraformSettings
}

// PlanOptions builds a PlanOptions from the Context's pins and extra arguments.
// Its settings reach terraform through Service. The caller may override individual
// fields (Writer, PlanFile, Replace, Destroy, Refresh) on the returned struct
// before passing to Service.
func (c *Context) PlanOptions() PlanOptions {
	if c == nil {
		return PlanOptions{}
	}
	return PlanOptions{
		Targets:   []string(c.Pins),
		ExtraArgs: c.ExtraArgs,
	}
}

// ApplyOptions builds an ApplyOptions from the Context's extra arguments. Its
// settings reach terraform through Service.
// Apply receives the plan file separately from the plan plugin — it is not
// a Context concern (ADR-0019). Targets do not appear here: apply runs
// `terraform apply <planfile>` and any targeting was already baked into
// the plan that produced the file.
func (c *Context) ApplyOptions() ApplyOptions {
	if c == nil {
		return ApplyOptions{}
	}
	return ApplyOptions{ExtraArgs: c.ExtraArgs}
}

// WithPins returns a fresh Context snapshot with the supplied pins and no
// PrunedPins, leaving every other field — and the receiver — untouched. Returns a new
// pointer; the receiver is never mutated.
func (c *Context) WithPins(pins Pins) *Context {
	next := *c
	next.Pins = pins.Clone()
	next.PrunedPins = nil
	return &next
}

// WithSettings returns a fresh Context with settings, whose Service is bound to them.
func (c *Context) WithSettings(settings TerraformSettings) *Context {
	next := *c
	next.TerraformSettings = settings
	if c.Service != nil {
		next.Service = c.Service.WithSettings(settings)
	}
	return &next
}

// TogglePins returns a fresh Context with the supplied addresses toggled as one
// group (see Pins.Toggle for the set semantics). The receiver is never mutated.
func (c *Context) TogglePins(addresses ...string) *Context {
	return c.WithPins(c.Pins.Toggle(addresses...))
}

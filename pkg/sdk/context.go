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
// See docs/decisions/context-replaced-whole.md for the reasons.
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

	// ExtraArgs is the CLI passthrough (-- args) carried into terraform.
	ExtraArgs []string

	// TerraformSettings are the resolved settings of this Context. Set them with
	// WithSettings, which binds Service to them.
	TerraformSettings
}

// PlanOptions builds a PlanOptions from the Context's pins and extra arguments, from the
// targets of its typed flags, and from the last plan file that either names. Its settings
// reach terraform through Service. The caller sets Writer, and PlanFile when it is empty.
func (c *Context) PlanOptions() PlanOptions {
	if c == nil {
		return PlanOptions{}
	}
	opts := PlanOptions{Targets: c.Pins, ExtraArgs: c.ExtraArgs}
	if targets := c.Typed.Values("target"); len(targets) > 0 {
		opts.Targets = append(c.Pins.Without(targets), targets...)
	}
	if files := append(c.Typed.Values("out"), TypedFlags(c.ExtraArgs).Values("out")...); len(files) > 0 {
		opts.PlanFile = files[len(files)-1]
	}
	return opts
}

// ApplyOptions builds an ApplyOptions from the Context's extra arguments. Its
// settings reach terraform through Service.
// Apply receives the plan file separately from the plan plugin — it is not
// a Context concern. Targets do not appear here: apply runs
// `terraform apply <planfile>` and any targeting was already baked into
// the plan that produced the file.
func (c *Context) ApplyOptions() ApplyOptions {
	if c == nil {
		return ApplyOptions{}
	}
	return ApplyOptions{ExtraArgs: c.ExtraArgs}
}

// WithPins returns a fresh Context snapshot with the supplied pins,
// leaving every other field — and the receiver — untouched. Returns a new
// pointer; the receiver is never mutated.
func (c *Context) WithPins(pins Pins) *Context {
	next := *c
	next.Pins = pins.Clone()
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

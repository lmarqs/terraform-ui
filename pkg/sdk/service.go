package sdk

import (
	"context"
)

// OutputValue represents a terraform output.
type OutputValue struct {
	Name      string
	Value     interface{}
	Type      string
	Sensitive bool
}

// VersionInfo holds terraform binary version and provider selections.
type VersionInfo struct {
	TerraformVersion string
	Providers        map[string]string
}

type stateListConfig struct{ skipCache bool }

// StateListOption configures the behavior of StateList.
type StateListOption func(*stateListConfig)

// SkipCache forces StateList to bypass cached data and re-read from the backend.
func SkipCache() StateListOption {
	return func(c *stateListConfig) { c.skipCache = true }
}

// ApplyStateListOptions resolves variadic options into a config struct.
func ApplyStateListOptions(opts []StateListOption) stateListConfig {
	var cfg stateListConfig
	for _, o := range opts {
		o(&cfg)
	}
	return cfg
}

// ShouldSkipCache returns true if the options request a cache bypass.
func (c stateListConfig) ShouldSkipCache() bool {
	return c.skipCache
}

// Service defines the interface for all terraform operations that tfui depends on.
// Implementations wrap terraform-exec or similar backends.
type Service interface {
	// Plan runs terraform plan with the given options and returns
	// the parsed plan summary including changes, risk levels, and phantom detection.
	Plan(ctx context.Context, opts PlanOptions) (*PlanSummary, error)

	// PlanJSON runs terraform plan once and returns the raw bytes of
	// `terraform show -json` for it, with the summary parsed from those bytes. The
	// schema of the bytes is terraform's, not tfui's. A plan given with -plan is
	// returned as it was read, without a terraform run.
	//
	// When terraform's bytes cannot be parsed, they come back with a nil summary and
	// the error. When terraform fails, or the file given with -plan cannot be read or
	// parsed, only the error comes back.
	PlanJSON(ctx context.Context, opts PlanOptions) (*PlanSummary, []byte, error)

	// Apply runs terraform apply with the given options.
	Apply(ctx context.Context, opts ApplyOptions) error

	// StateList returns all managed resources in the current terraform state.
	StateList(ctx context.Context, opts ...StateListOption) ([]Resource, error)

	// Show returns the details of the object that key names. They hide every sensitive
	// attribute but the top-level one that reveal names; "" reveals none.
	Show(ctx context.Context, key InstanceKey, reveal string) (ResourceDetail, error)

	// Workspace returns the name of the currently selected terraform workspace.
	Workspace(ctx context.Context) (string, error)

	// WorkspaceList returns the names of all available terraform workspaces.
	WorkspaceList(ctx context.Context) ([]string, error)

	// WorkspaceSelect switches to the specified terraform workspace.
	WorkspaceSelect(ctx context.Context, name string) error

	// WorkspaceNew creates a new terraform workspace and switches to it.
	WorkspaceNew(ctx context.Context, name string) error

	// WorkspaceDelete deletes the specified terraform workspace.
	WorkspaceDelete(ctx context.Context, name string, opts WorkspaceDeleteOptions) error

	// StateRm removes a resource from terraform state by address.
	StateRm(ctx context.Context, address string) error

	// StateMove moves a resource from one address to another in state.
	StateMove(ctx context.Context, source, dest string) error

	// Import imports an existing infrastructure resource into terraform state.
	Import(ctx context.Context, address, id string) error

	// Taint marks a resource as tainted, forcing recreation on next apply.
	Taint(ctx context.Context, address string) error

	// Untaint removes the taint from a resource.
	Untaint(ctx context.Context, address string) error

	// Validate runs terraform validate and returns diagnostics.
	Validate(ctx context.Context) ([]Diagnostic, error)

	// ValidateJSON runs terraform validate -json and returns the raw bytes
	// terraform produced. The schema is terraform's, not tfui's.
	ValidateJSON(ctx context.Context) ([]byte, error)

	// Output returns all terraform outputs.
	Output(ctx context.Context) (map[string]OutputValue, error)

	// OutputJSON runs terraform output -json and returns the raw bytes
	// terraform produced. The schema is terraform's, not tfui's.
	OutputJSON(ctx context.Context) ([]byte, error)

	// Passthrough runs a terraform command, such as "state", "rm", with args as the user
	// typed them. With onTerminal terraform gets the process's own stdin, stdout and
	// stderr, so a plugin, whose TUI holds them, leaves it out; without, what terraform
	// printed comes back. Either can hold a sensitive value.
	Passthrough(ctx context.Context, command, args []string, onTerminal bool) ([]byte, error)

	// Init runs terraform init in the working directory.
	Init(ctx context.Context, opts InitOptions) error

	// ForceUnlock removes a state lock by ID. Without opts.Force terraform asks first, on
	// the process's own stdin and stdout, so a plugin, whose TUI holds them, sets it.
	ForceUnlock(ctx context.Context, lockID string, opts ForceUnlockOptions) error

	// Console evaluates one expression with terraform console and returns what
	// terraform printed, or ErrNotRun.
	Console(ctx context.Context, expression string) (string, error)

	// Version returns the terraform binary version and provider selections.
	Version(ctx context.Context) (*VersionInfo, error)

	// VersionJSON runs terraform version -json and returns the raw bytes
	// terraform produced. The schema is terraform's, not tfui's.
	VersionJSON(ctx context.Context) ([]byte, error)

	// WithDir returns a new Service instance scoped to the given working directory. It
	// has no settings: they belong to a directory.
	WithDir(dir string) Service

	// WithSettings returns a copy whose commands get each of settings they have a flag
	// for, in place of the receiver's own. It shares the receiver's cache.
	WithSettings(settings TerraformSettings) Service
}

// CommandRecorder is an optional interface of a Service that records terraform
// commands instead of running them, as in a dry run or a macro.
type CommandRecorder interface {
	Commands() []Command
}

// PlanSnapshotter is implemented by a Service that can hold a plan which cannot
// be read again, such as one seeded from stdin with -plan -.
type PlanSnapshotter interface {
	// PlanSnapshot reports whether the plan the Service serves is such a snapshot.
	PlanSnapshot() bool
}

// ApplyRefuser is implemented by a Service whose plan may have no file that can
// be applied, such as one seeded with -plan.
type ApplyRefuser interface {
	// ApplyRefusal says why the plan the Service serves cannot be applied, and is
	// empty when it can.
	ApplyRefusal() string
}

// ApplyRefusal returns svc's ApplyRefusal, empty when svc is not an ApplyRefuser.
func ApplyRefusal(svc Service) string {
	if refuser, ok := svc.(ApplyRefuser); ok {
		return refuser.ApplyRefusal()
	}
	return ""
}

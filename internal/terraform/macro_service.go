package terraform

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

const defaultBinary = "terraform"

type commandStore struct {
	mu       sync.Mutex
	commands []sdk.Command
}

func (s *commandStore) append(cmd sdk.Command) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.commands = append(s.commands, cmd)
}

func (s *commandStore) all() []sdk.Command {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.commands
}

// MacroService records terraform operations as sdk.Command without executing them.
// Plan and state reads are served from a ServiceCache (pre-seeded or empty).
type MacroService struct {
	binary   string
	dir      string
	settings sdk.TerraformSettings
	cache    *ServiceCache
	store    *commandStore
	applyErr error
}

// SetApplyError configures an error to be returned by Apply.
func (r *MacroService) SetApplyError(err error) {
	r.applyErr = err
}

// NewMacroService creates a MacroService that records commands and reads from
// cache. A non-empty dir is recorded on every command as -chdir=<dir>.
func NewMacroService(binary string, cache *ServiceCache, dir string) *MacroService {
	if binary == "" {
		binary = defaultBinary
	}
	if cache == nil {
		cache = NewServiceCache()
	}
	return &MacroService{
		binary: binary,
		dir:    dir,
		cache:  cache,
		store:  &commandStore{},
	}
}

// Commands returns all recorded commands in order.
// Returns nil when nothing was recorded.
func (r *MacroService) Commands() []sdk.Command {
	return r.store.all()
}

func (r *MacroService) record(verb string, args, flags []string) {
	r.store.append(sdk.Command{
		Binary: r.binary,
		Dir:    r.dir,
		Verb:   verb,
		Args:   args,
		Flags:  flags,
	})
}

// PlanSnapshot reports whether the seeded plan is an immutable stdin snapshot.
func (r *MacroService) PlanSnapshot() bool { return r.cache.PlanSnapshot() }

func (r *MacroService) Plan(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
	r.record("plan", nil, buildPlanFlags(opts, r.settings))
	if plan, ok, err := r.cache.SeededPlan(opts.Reread); ok {
		return plan, err
	}
	return &sdk.PlanSummary{}, nil
}

// PlanJSON records `terraform plan ... -json` with the request's options.
// MacroService never executes terraform; an empty plan with placeholder JSON bytes
// is returned.
func (r *MacroService) PlanJSON(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
	flags := append(buildPlanFlags(opts, r.settings), "-json")
	r.record("plan", nil, flags)
	return &sdk.PlanSummary{}, []byte("{}"), nil
}

func (r *MacroService) Apply(_ context.Context, opts sdk.ApplyOptions) error {
	r.record("apply", nil, buildApplyFlags(opts, r.settings))
	return r.applyErr
}

func (r *MacroService) StateList(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
	if resources, ok := r.cache.GetResources(); ok {
		return resources, nil
	}
	return []sdk.Resource{}, nil
}

func (r *MacroService) Show(_ context.Context, address string) (string, error) {
	if state, ok := r.cache.GetState(); ok {
		return ShowResourceJSON(state, address)
	}
	return "{}", nil
}

func (r *MacroService) Workspace(_ context.Context) (string, error) {
	return "default", nil
}

func (r *MacroService) WorkspaceList(_ context.Context) ([]string, error) {
	return []string{"default"}, nil
}

func (r *MacroService) WorkspaceSelect(_ context.Context, name string) error {
	r.record("workspace select", []string{name}, nil)
	return nil
}

func (r *MacroService) WorkspaceNew(_ context.Context, name string) error {
	r.record("workspace new", []string{name}, nil)
	return nil
}

func (r *MacroService) WorkspaceDelete(_ context.Context, name string, _ sdk.WorkspaceDeleteOptions) error {
	r.record("workspace delete", []string{name}, nil)
	return nil
}

func (r *MacroService) StateRm(_ context.Context, address string) error {
	r.record("state rm", []string{address}, nil)
	return nil
}

func (r *MacroService) StateMove(_ context.Context, src, dst string) error {
	r.record("state mv", []string{src, dst}, nil)
	return nil
}

func (r *MacroService) Import(_ context.Context, address, id string) error {
	r.record("import", []string{address, id}, nil)
	return nil
}

func (r *MacroService) Taint(_ context.Context, address string) error {
	r.record("taint", []string{address}, nil)
	return nil
}

func (r *MacroService) Untaint(_ context.Context, address string) error {
	r.record("untaint", []string{address}, nil)
	return nil
}

func (r *MacroService) Validate(_ context.Context) ([]sdk.Diagnostic, error) {
	return []sdk.Diagnostic{}, nil
}

// ValidateJSON records `terraform validate -json`. Placeholder bytes are
// returned; pre-seeded raw JSON is not supported by ServiceCache today.
func (r *MacroService) ValidateJSON(_ context.Context) ([]byte, error) {
	r.record("validate", nil, []string{"-json"})
	return []byte("{}"), nil
}

func (r *MacroService) Output(_ context.Context) (map[string]sdk.OutputValue, error) {
	return map[string]sdk.OutputValue{}, nil
}

// OutputJSON records `terraform output -json` and returns placeholder bytes.
func (r *MacroService) OutputJSON(_ context.Context) ([]byte, error) {
	r.record("output", nil, []string{"-json"})
	return []byte("{}"), nil
}

func (r *MacroService) Refresh(_ context.Context) error {
	r.record("refresh", nil, nil)
	r.cache.InvalidateAll()
	return nil
}

func (r *MacroService) Init(_ context.Context, opts sdk.InitOptions) error {
	r.record("init", nil, buildInitFlags(opts))
	return nil
}

func buildInitFlags(opts sdk.InitOptions) []string {
	var flags []string
	if opts.Upgrade {
		flags = append(flags, "-upgrade")
	}
	if opts.Reconfigure {
		flags = append(flags, "-reconfigure")
	}
	if opts.Backend == sdk.BackendDisabled {
		flags = append(flags, "-backend=false")
	}
	for _, bc := range opts.BackendConfig {
		flags = append(flags, "-backend-config="+bc)
	}
	if opts.ForceCopy {
		flags = append(flags, "-force-copy")
	}
	if opts.Get != nil && !*opts.Get {
		flags = append(flags, "-get=false")
	}
	if opts.FromModule != "" {
		flags = append(flags, "-from-module="+opts.FromModule)
	}
	for _, dir := range opts.PluginDir {
		flags = append(flags, "-plugin-dir="+dir)
	}
	return flags
}

func (r *MacroService) Version(_ context.Context) (*sdk.VersionInfo, error) {
	return &sdk.VersionInfo{TerraformVersion: "0.0.0"}, nil
}

// VersionJSON records `terraform version -json` and returns placeholder bytes.
func (r *MacroService) VersionJSON(_ context.Context) ([]byte, error) {
	r.record("version", nil, []string{"-json"})
	return []byte("{}"), nil
}

func (r *MacroService) ForceUnlock(_ context.Context, lockID string) error {
	r.record("force-unlock", nil, []string{"-force", lockID})
	return nil
}

// Console records `terraform console` without the expression, which can hold a
// secret. Console reads stdin to its end, so in a script piped to a shell it
// would take the commands after it as expressions: it gets no stdin. There is no
// result to return, and an empty one would read as terraform's.
func (r *MacroService) Console(_ context.Context, _ string) (string, error) {
	r.store.append(sdk.Command{Binary: r.binary, Dir: r.dir, Verb: "console", NoStdin: true})
	return "", sdk.ErrNotRun
}

func (r *MacroService) WithDir(dir string) sdk.Service {
	return &MacroService{
		binary: r.binary,
		dir:    dir,
		cache:  NewServiceCache(),
		store:  r.store,
	}
}

// WithSettings returns a MacroService that records settings on its commands. It shares
// the cache and the recorded commands.
func (r *MacroService) WithSettings(settings sdk.TerraformSettings) sdk.Service {
	next := *r
	next.settings = settings
	return &next
}

func buildPlanFlags(opts sdk.PlanOptions, settings sdk.TerraformSettings) []string {
	var flags []string
	if opts.PlanFile != "" {
		flags = append(flags, "-out="+opts.PlanFile)
	}
	for _, t := range opts.Targets {
		flags = append(flags, "-target="+t)
	}
	for _, f := range settings.VarFiles {
		flags = append(flags, "-var-file="+f)
	}
	for _, name := range slices.Sorted(maps.Keys(settings.Vars)) {
		flags = append(flags, "-var", name+"="+settings.Vars[name])
	}
	for _, r := range opts.Replace {
		flags = append(flags, "-replace="+r)
	}
	if opts.Destroy {
		flags = append(flags, "-destroy")
	}
	switch opts.Refresh {
	case sdk.RefreshOnly:
		flags = append(flags, "-refresh-only")
	case sdk.RefreshDisabled:
		flags = append(flags, "-refresh=false")
	case sdk.RefreshEnabled:
		flags = append(flags, "-refresh=true")
	case sdk.RefreshDefault:
	}
	if settings.Parallelism > 0 {
		flags = append(flags, fmt.Sprintf("-parallelism=%d", settings.Parallelism))
	}
	switch settings.Lock {
	case sdk.LockDisabled:
		flags = append(flags, "-lock=false")
	case sdk.LockEnabled:
		flags = append(flags, "-lock=true")
	case sdk.LockDefault:
	}
	if settings.LockTimeout != "" {
		flags = append(flags, "-lock-timeout="+string(settings.LockTimeout))
	}
	flags = append(flags, opts.ExtraArgs...)
	return flags
}

func buildApplyFlags(opts sdk.ApplyOptions, settings sdk.TerraformSettings) []string {
	var flags []string
	if opts.PlanFile != "" {
		flags = append(flags, opts.PlanFile)
	}
	for _, t := range opts.Targets {
		flags = append(flags, "-target="+t)
	}
	if opts.AutoApprove {
		flags = append(flags, "-auto-approve")
	}
	for _, f := range settings.VarFiles {
		flags = append(flags, "-var-file="+f)
	}
	for _, name := range slices.Sorted(maps.Keys(settings.Vars)) {
		flags = append(flags, "-var", name+"="+settings.Vars[name])
	}
	if settings.Parallelism > 0 {
		flags = append(flags, fmt.Sprintf("-parallelism=%d", settings.Parallelism))
	}
	switch settings.Lock {
	case sdk.LockDisabled:
		flags = append(flags, "-lock=false")
	case sdk.LockEnabled:
		flags = append(flags, "-lock=true")
	case sdk.LockDefault:
	}
	if settings.LockTimeout != "" {
		flags = append(flags, "-lock-timeout="+string(settings.LockTimeout))
	}
	flags = append(flags, opts.ExtraArgs...)
	return flags
}

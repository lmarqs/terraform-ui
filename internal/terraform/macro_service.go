package terraform

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

// record adds a command with the settings it has a flag for, ahead of flags.
func (r *MacroService) record(verb string, args, flags []string) {
	r.store.append(sdk.Command{
		Binary: r.binary,
		Dir:    r.dir,
		Verb:   verb,
		Args:   args,
		Flags:  slices.Concat(SettingFlags(verb, r.settings), flags),
		// Console reads stdin to its end, so in a script piped to a shell it would take
		// the commands after it as expressions.
		NoStdin: verb == "console",
	})
}

// PlanSnapshot reports whether the seeded plan is an immutable stdin snapshot.
func (r *MacroService) PlanSnapshot() bool { return r.cache.PlanSnapshot() }

// SeededPlan returns the plan loaded with -plan, or nil.
func (r *MacroService) SeededPlan() *sdk.PlanSummary {
	plan, _ := r.cache.GetPlan()
	return plan
}

func (r *MacroService) Plan(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
	r.record("plan", nil, buildPlanFlags(opts))
	if plan, ok, err := r.cache.SeededPlan(opts.Reread); ok {
		return plan, err
	}
	return &sdk.PlanSummary{}, nil
}

// PlanJSON records `terraform plan ... -json` with the request's options.
// MacroService never executes terraform; an empty plan with placeholder JSON bytes
// is returned.
func (r *MacroService) PlanJSON(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
	flags := append(buildPlanFlags(opts), "-json")
	r.record("plan", nil, flags)
	return &sdk.PlanSummary{}, []byte("{}"), nil
}

func (r *MacroService) Apply(_ context.Context, opts sdk.ApplyOptions) error {
	var args []string
	if opts.PlanFile != "" {
		args = []string{recordedPlanFile(opts.PlanFile)}
	}
	r.record("apply", args, buildApplyFlags(opts))
	return r.applyErr
}

func (r *MacroService) StateList(_ context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
	if resources, ok := r.cache.GetResources(); ok {
		return resources, nil
	}
	return []sdk.Resource{}, nil
}

func (r *MacroService) Show(_ context.Context, key sdk.InstanceKey, reveal string) (sdk.ResourceDetail, error) {
	if state, ok := r.cache.GetState(); ok {
		return ShowResourceJSON(state, key, reveal)
	}
	return sdk.ResourceDetail{Text: "{}"}, nil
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

func (r *MacroService) WorkspaceDelete(_ context.Context, name string, opts sdk.WorkspaceDeleteOptions) error {
	var flags []string
	if opts.Force {
		flags = []string{"-force"}
	}
	r.record("workspace delete", []string{name}, flags)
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

func (r *MacroService) Init(_ context.Context, opts sdk.InitOptions) error {
	r.record("init", nil, BuildInitFlags(opts))
	return nil
}

// BuildInitFlags returns the flags of opts for terraform init.
func BuildInitFlags(opts sdk.InitOptions) []string {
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
// secret. There is no result to return, and an empty one would read as terraform's.
func (r *MacroService) Console(_ context.Context, _ string) (string, error) {
	r.record("console", nil, nil)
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

// recordedPlanFile moves a temporary plan file of tfui's own out of its folder,
// because a shell can run the recorded commands after tfui has removed that folder.
func recordedPlanFile(path string) string {
	folder := filepath.Dir(path)
	if filepath.Dir(folder) == filepath.Clean(os.TempDir()) && strings.HasPrefix(filepath.Base(folder), sdk.TempPlanFolderPrefix) {
		return folder + ".tfplan"
	}
	return path
}

func buildPlanFlags(opts sdk.PlanOptions) []string {
	var flags []string
	if opts.PlanFile != "" {
		flags = append(flags, "-out="+recordedPlanFile(opts.PlanFile))
	}
	for _, t := range opts.Targets {
		flags = append(flags, "-target="+t)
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
	flags = append(flags, opts.ExtraArgs...)
	return flags
}

func buildApplyFlags(opts sdk.ApplyOptions) []string {
	var flags []string
	for _, t := range opts.Targets {
		flags = append(flags, "-target="+t)
	}
	if opts.AutoApprove {
		flags = append(flags, "-auto-approve")
	}
	flags = append(flags, opts.ExtraArgs...)
	return flags
}

package exec

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/hashicorp/terraform-exec/tfexec"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/lmarqs/terraform-ui/internal/logging"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

const planFileName = "tfplan.out"

// ConsoleGrace is how long a cancelled console may take to stop before it is
// killed (ADR-0023). Tests shorten it.
var ConsoleGrace = 10 * time.Second

// ExecService implements the Service interface using hashicorp/terraform-exec
// to shell out to the terraform (or tofu) binary.
type ExecService struct {
	workingDir string
	binaryPath string
	statePath  string
	settings   sdk.TerraformSettings
	cache      *terraform.ServiceCache
	dirLock    *DirLock
	runs       *Runs
	refusal    *error // why this service and its WithSettings copies start no terraform; points to nil if they may
}

// NewExecService creates an ExecService with the given cache.
func NewExecService(workingDir, binaryPath string, cache *terraform.ServiceCache) *ExecService {
	if cache == nil {
		cache = terraform.NewServiceCache()
	}
	return &ExecService{
		workingDir: workingDir,
		binaryPath: binaryPath,
		cache:      cache,
		dirLock:    NewDirLock(),
		runs:       NewRuns(),
		refusal:    new(error),
	}
}

// WithDir returns a new ExecService scoped to the given working directory.
func (s *ExecService) WithDir(dir string) sdk.Service {
	return &ExecService{
		workingDir: dir,
		binaryPath: s.binaryPath,
		statePath:  s.statePath,
		cache:      terraform.NewServiceCache(),
		dirLock:    s.dirLock,
		runs:       s.runs,
		refusal:    new(error),
	}
}

// WithSettings returns an ExecService whose commands get settings. It shares
// everything else with s.
func (s *ExecService) WithSettings(settings sdk.TerraformSettings) sdk.Service {
	next := *s
	next.settings = settings
	return &next
}

// RefuseTerraform makes every call that would start terraform fail with err. What was
// read from a plan or state file is still served. A WithDir copy is not affected.
func (s *ExecService) RefuseTerraform(err error) { *s.refusal = err }

// binary returns the terraform to start. Every command gets it here.
func (s *ExecService) binary() (string, error) { return s.binaryPath, *s.refusal }

// PlanSnapshot reports whether the seeded plan is an immutable stdin snapshot.
func (s *ExecService) PlanSnapshot() bool { return s.cache.PlanSnapshot() }

// ApplyRefusal refuses a seeded plan: it is JSON, with no plan file to apply.
func (s *ExecService) ApplyRefusal() string {
	if s.cache.PlanSeeded() {
		return "a JSON plan cannot be applied"
	}
	return ""
}

// Runs returns the tracker shared by this service and every WithDir copy.
func (s *ExecService) Runs() *Runs { return s.runs }

func (s *ExecService) loadState(ctx context.Context) (*tfjson.State, error) {
	if state, ok := s.cache.GetState(); ok {
		return state, nil
	}
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	tf, err := s.newTerraform()
	if err != nil {
		return nil, err
	}
	var state *tfjson.State
	err = tf.run(ctx, func(ctx context.Context, tf *tfexec.Terraform) error {
		var err error
		state, err = tf.Show(ctx)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("reading terraform state: %w", err)
	}
	var resources []sdk.Resource
	if state != nil && state.Values != nil {
		resources = terraform.ParseStateResources(state.Values.RootModule)
	}
	s.cache.SetState(resources, state)
	return state, nil
}

func (s *ExecService) newTerraform() (*terraformCLI, error) {
	binary, err := s.binary()
	if err != nil {
		return nil, err
	}
	return newTerraformCLI(s.workingDir, binary)
}

// Plan runs terraform plan and returns the parsed changes.
func (s *ExecService) Plan(ctx context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
	// A plan seeded with -plan is the session's plan (ADR-0005), as seeded
	// state is in loadState.
	if plan, ok, err := s.cache.SeededPlan(opts.Reread); ok {
		return plan, err
	}
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	logging.Logger().Debug("terraform.exec", "cmd", "plan", "dir", s.workingDir)
	start := time.Now()

	tf, err := s.newTerraform()
	if err != nil {
		logging.Logger().Debug("terraform.result", "cmd", "plan", "error", err.Error(), "duration", time.Since(start).String())
		return nil, fmt.Errorf("planning: %w", err)
	}

	planFilePath := opts.PlanFile
	if planFilePath == "" {
		planFilePath = filepath.Join(s.workingDir, planFileName)
	}

	tf.streamTo(opts.Writer)
	planOpts := buildTfexecPlanOptions(opts, s.settings, planFilePath)

	err = tf.run(ctx, func(ctx context.Context, tf *tfexec.Terraform) error {
		_, err := tf.Plan(ctx, planOpts...)
		return err
	})
	if err != nil {
		logging.Logger().Debug("terraform.result", "cmd", "plan", "error", err.Error(), "duration", time.Since(start).String())
		return nil, fmt.Errorf("running terraform plan: %w", err)
	}

	data, err := s.runRawJSON(ctx, "show", "-json", planFilePath)
	if err != nil {
		logging.Logger().Debug("terraform.result", "cmd", "plan", "error", err.Error(), "duration", time.Since(start).String())
		return nil, fmt.Errorf("reading plan file: %w", err)
	}

	summary, err := terraform.LoadPlan(data)
	if err != nil {
		return nil, fmt.Errorf("reading plan file: %w", err)
	}

	logging.Logger().Debug("terraform.result", "cmd", "plan", "changes", len(summary.Changes), "duration", time.Since(start).String())
	return summary, nil
}

// Apply runs terraform apply. All options are passed through to terraform as-is.
func (s *ExecService) Apply(ctx context.Context, opts sdk.ApplyOptions) error {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	logging.Logger().Debug("terraform.exec", "cmd", "apply", "dir", s.workingDir, "plan", opts.PlanFile, "targets", opts.Targets)
	start := time.Now()

	tf, err := s.newTerraform()
	if err != nil {
		logging.Logger().Debug("terraform.result", "cmd", "apply", "error", err.Error(), "duration", time.Since(start).String())
		return fmt.Errorf("applying: %w", err)
	}

	tf.streamTo(opts.Writer)

	var applyOpts []tfexec.ApplyOption
	if opts.PlanFile != "" {
		applyOpts = append(applyOpts, tfexec.DirOrPlan(opts.PlanFile))
	}
	for _, t := range opts.Targets {
		applyOpts = append(applyOpts, tfexec.Target(t))
	}
	for _, f := range s.settings.VarFiles {
		applyOpts = append(applyOpts, tfexec.VarFile(f))
	}
	for _, name := range slices.Sorted(maps.Keys(s.settings.Vars)) {
		applyOpts = append(applyOpts, tfexec.Var(name+"="+s.settings.Vars[name]))
	}
	if s.settings.Parallelism > 0 {
		applyOpts = append(applyOpts, tfexec.Parallelism(s.settings.Parallelism))
	}
	for _, o := range lockOptions(s.settings) {
		applyOpts = append(applyOpts, o)
	}

	err = tf.run(ctx, func(ctx context.Context, tf *tfexec.Terraform) error {
		return tf.Apply(ctx, applyOpts...)
	})
	if err != nil {
		logging.Logger().Debug("terraform.result", "cmd", "apply", "error", err.Error(), "duration", time.Since(start).String())
		return fmt.Errorf("running terraform apply: %w", err)
	}

	logging.Logger().Debug("terraform.result", "cmd", "apply", "duration", time.Since(start).String())
	return nil
}

// Validate runs terraform validate.
func (s *ExecService) Validate(ctx context.Context) ([]sdk.Diagnostic, error) {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	logging.Logger().Debug("terraform.exec", "cmd", "validate", "dir", s.workingDir)
	start := time.Now()

	tf, err := s.newTerraform()
	if err != nil {
		return nil, fmt.Errorf("validating: %w", err)
	}

	var validateOutput *tfjson.ValidateOutput
	err = tf.run(ctx, func(ctx context.Context, tf *tfexec.Terraform) error {
		var err error
		validateOutput, err = tf.Validate(ctx)
		return err
	})
	if err != nil {
		logging.Logger().Debug("terraform.result", "cmd", "validate", "error", err.Error(), "duration", time.Since(start).String())
		return nil, fmt.Errorf("running terraform validate: %w", err)
	}

	result := make([]sdk.Diagnostic, 0)
	if validateOutput != nil {
		for _, d := range validateOutput.Diagnostics {
			diag := sdk.Diagnostic{
				Severity: sdk.DiagnosticSeverity(d.Severity),
				Summary:  d.Summary,
				Detail:   d.Detail,
			}
			if d.Range != nil {
				diag.File = d.Range.Filename
				diag.Line = d.Range.Start.Line
			}
			result = append(result, diag)
		}
	}

	logging.Logger().Debug("terraform.result", "cmd", "validate", "diagnostics", len(result), "duration", time.Since(start).String())
	return result, nil
}

// Output returns all terraform outputs.
func (s *ExecService) Output(ctx context.Context) (map[string]sdk.OutputValue, error) {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	logging.Logger().Debug("terraform.exec", "cmd", "output", "dir", s.workingDir)
	start := time.Now()

	tf, err := s.newTerraform()
	if err != nil {
		return nil, fmt.Errorf("getting output: %w", err)
	}

	var outputs map[string]tfexec.OutputMeta
	err = tf.run(ctx, func(ctx context.Context, tf *tfexec.Terraform) error {
		var err error
		outputs, err = tf.Output(ctx)
		return err
	})
	if err != nil {
		logging.Logger().Debug("terraform.result", "cmd", "output", "error", err.Error(), "duration", time.Since(start).String())
		return nil, fmt.Errorf("getting outputs: %w", err)
	}

	result := make(map[string]sdk.OutputValue)
	for name, meta := range outputs {
		var value interface{}
		if len(meta.Value) > 0 {
			dec := json.NewDecoder(bytes.NewReader(meta.Value))
			// float64 would round large numbers and print them with exponents.
			dec.UseNumber()
			_ = dec.Decode(&value)
		}
		result[name] = sdk.OutputValue{
			Name:      name,
			Value:     value,
			Type:      string(meta.Type),
			Sensitive: meta.Sensitive,
		}
	}

	logging.Logger().Debug("terraform.result", "cmd", "output", "count", len(result), "duration", time.Since(start).String())
	return result, nil
}

// Refresh refreshes terraform state.
func (s *ExecService) Refresh(ctx context.Context) error {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	logging.Logger().Debug("terraform.exec", "cmd", "refresh", "dir", s.workingDir)
	start := time.Now()

	tf, err := s.newTerraform()
	if err != nil {
		return fmt.Errorf("refreshing state: %w", err)
	}

	err = tf.run(ctx, func(ctx context.Context, tf *tfexec.Terraform) error {
		return tf.Refresh(ctx)
	})
	if err != nil {
		logging.Logger().Debug("terraform.result", "cmd", "refresh", "error", err.Error(), "duration", time.Since(start).String())
		return fmt.Errorf("refreshing state: %w", err)
	}

	s.cache.InvalidateAll()
	logging.Logger().Debug("terraform.result", "cmd", "refresh", "duration", time.Since(start).String())
	return nil
}

// Init runs terraform init.
func (s *ExecService) Init(ctx context.Context, opts sdk.InitOptions) error {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	logging.Logger().Debug("terraform.exec", "cmd", "init", "dir", s.workingDir)
	start := time.Now()

	tf, err := s.newTerraform()
	if err != nil {
		return fmt.Errorf("initializing: %w", err)
	}

	tf.streamTo(opts.Writer)

	var initOpts []tfexec.InitOption
	if opts.Upgrade {
		initOpts = append(initOpts, tfexec.Upgrade(true))
	}
	if opts.Reconfigure {
		initOpts = append(initOpts, tfexec.Reconfigure(true))
	}
	switch opts.Backend {
	case sdk.BackendEnabled:
		initOpts = append(initOpts, tfexec.Backend(true))
	case sdk.BackendDisabled:
		initOpts = append(initOpts, tfexec.Backend(false))
	}
	for _, bc := range opts.BackendConfig {
		initOpts = append(initOpts, tfexec.BackendConfig(bc))
	}
	if opts.ForceCopy {
		initOpts = append(initOpts, tfexec.ForceCopy(true))
	}
	if opts.Get != nil {
		initOpts = append(initOpts, tfexec.Get(*opts.Get))
	}
	if opts.FromModule != "" {
		initOpts = append(initOpts, tfexec.FromModule(opts.FromModule))
	}
	for _, dir := range opts.PluginDir {
		initOpts = append(initOpts, tfexec.PluginDir(dir))
	}

	err = tf.run(ctx, func(ctx context.Context, tf *tfexec.Terraform) error {
		return tf.Init(ctx, initOpts...)
	})
	if err != nil {
		logging.Logger().Debug("terraform.result", "cmd", "init", "error", failureWithoutOutput(err), "duration", time.Since(start).String())
		return fmt.Errorf("running terraform init: %w", err)
	}

	s.cache.InvalidateAll()
	logging.Logger().Debug("terraform.result", "cmd", "init", "duration", time.Since(start).String())
	return nil
}

// Version returns the terraform binary version and provider selections.
func (s *ExecService) Version(ctx context.Context) (*sdk.VersionInfo, error) {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	tf, err := s.newTerraform()
	if err != nil {
		return nil, fmt.Errorf("getting version: %w", err)
	}

	info := &sdk.VersionInfo{}
	err = tf.run(ctx, func(ctx context.Context, tf *tfexec.Terraform) error {
		terraformVersion, providers, err := tf.Version(ctx, false)
		if err != nil {
			return err
		}
		info.TerraformVersion = terraformVersion.String()
		if len(providers) > 0 {
			info.Providers = make(map[string]string, len(providers))
		}
		for name, version := range providers {
			info.Providers[name] = version.String()
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("getting version: %w", err)
	}
	return info, nil
}

// ForceUnlock removes a state lock by ID.
func (s *ExecService) ForceUnlock(ctx context.Context, lockID string) error {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	logging.Logger().Debug("terraform.exec", "cmd", "force-unlock", "dir", s.workingDir)
	start := time.Now()

	tf, err := s.newTerraform()
	if err != nil {
		return fmt.Errorf("force-unlocking: %w", err)
	}

	err = tf.run(ctx, func(ctx context.Context, tf *tfexec.Terraform) error {
		return tf.ForceUnlock(ctx, lockID)
	})
	if err != nil {
		logging.Logger().Debug("terraform.result", "cmd", "force-unlock", "error", failureWithoutOutput(err), "duration", time.Since(start).String())
		return fmt.Errorf("force-unlocking state (ID %s): %w", lockID, err)
	}

	logging.Logger().Debug("terraform.result", "cmd", "force-unlock", "duration", time.Since(start).String())
	return nil
}

// Console evaluates one expression with terraform console. Cancelling ctx
// interrupts terraform, and kills it after the grace period.
func (s *ExecService) Console(ctx context.Context, expression string) (string, error) {
	binary, err := s.binary()
	if err != nil {
		return "", fmt.Errorf("terraform console: %w", err)
	}
	ctx, startKillable, done := s.runs.TrackKillable(ctx)
	defer done()
	if err := s.dirLock.AcquireContext(ctx, s.workingDir); err != nil {
		return "", fmt.Errorf("terraform console: %w", err)
	}
	defer s.dirLock.Release(s.workingDir)
	// Neither the expression nor terraform's stderr, which quotes it, is logged:
	// an expression can hold a secret.
	logging.Logger().Debug("terraform.exec", "cmd", "console", "dir", s.workingDir)
	start := time.Now()

	// tfexec has no console command.
	cmd := exec.CommandContext(ctx, binary, "console", "-no-color")
	cmd.Dir = s.workingDir
	cmd.Stdin = strings.NewReader(expression + "\n")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// Console takes the state lock, which a kill can leave behind, so it is
	// interrupted first. Piped console ignores the interrupt and stops only when
	// the evaluation ends, which may be never; it writes no state, so unlike
	// newTerraform's commands it is killed after WaitDelay.
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = ConsoleGrace
	setOwnProcessGroup(cmd)

	err = startKillable(cmd)
	if err == nil {
		err = cmd.Wait()
	}
	if err != nil {
		logging.Logger().Debug("terraform.result", "cmd", "console", "error", err.Error(), "duration", time.Since(start).String())
		if detail := strings.TrimSpace(stderr.String()); detail != "" {
			return "", fmt.Errorf("terraform console:\n%s", detail)
		}
		return "", fmt.Errorf("terraform console: %w", err)
	}

	logging.Logger().Debug("terraform.result", "cmd", "console", "duration", time.Since(start).String())
	return stdout.String(), nil
}

// runRawJSON invokes the terraform binary directly to capture raw `-json` byte
// output. tfexec's typed wrappers parse responses; we want the bytes verbatim.
// A cancel kills terraform at once instead of interrupting it: these commands
// only read, and take no state lock.
// Callers must pass a context from Runs.Track.
func (s *ExecService) runRawJSON(ctx context.Context, args ...string) ([]byte, error) {
	binary, err := s.binary()
	if err != nil {
		return nil, fmt.Errorf("terraform %s: %w", args[0], err)
	}
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir = s.workingDir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("terraform %s: %w: %s", args[0], err, stderr.String())
	}
	if stderr.Len() > 0 {
		logging.Logger().Debug("terraform.stderr", "cmd", args[0], "stderr", stderr.String())
	}
	if len(bytes.TrimSpace(stdout.Bytes())) == 0 {
		return nil, fmt.Errorf("terraform %s printed no JSON", args[0])
	}
	return stdout.Bytes(), nil
}

func buildTfexecPlanOptions(opts sdk.PlanOptions, settings sdk.TerraformSettings, planFilePath string) []tfexec.PlanOption {
	planOpts := []tfexec.PlanOption{tfexec.Out(planFilePath)}
	for _, t := range opts.Targets {
		planOpts = append(planOpts, tfexec.Target(t))
	}
	for _, f := range settings.VarFiles {
		planOpts = append(planOpts, tfexec.VarFile(f))
	}
	for _, name := range slices.Sorted(maps.Keys(settings.Vars)) {
		planOpts = append(planOpts, tfexec.Var(name+"="+settings.Vars[name]))
	}
	for _, r := range opts.Replace {
		planOpts = append(planOpts, tfexec.Replace(r))
	}
	if opts.Destroy {
		planOpts = append(planOpts, tfexec.Destroy(true))
	}
	switch opts.Refresh {
	case sdk.RefreshOnly:
		planOpts = append(planOpts, tfexec.RefreshOnly(true))
	case sdk.RefreshEnabled:
		planOpts = append(planOpts, tfexec.Refresh(true))
	case sdk.RefreshDisabled:
		planOpts = append(planOpts, tfexec.Refresh(false))
	case sdk.RefreshDefault:
	}
	if settings.Parallelism > 0 {
		planOpts = append(planOpts, tfexec.Parallelism(settings.Parallelism))
	}
	for _, o := range lockOptions(settings) {
		planOpts = append(planOpts, o)
	}
	return planOpts
}

type lockOption interface {
	tfexec.PlanOption
	tfexec.ApplyOption
	tfexec.WorkspaceNewCmdOption
	tfexec.WorkspaceDeleteCmdOption
}

func lockOptions(settings sdk.TerraformSettings) []lockOption {
	var opts []lockOption
	switch settings.Lock {
	case sdk.LockEnabled:
		opts = append(opts, tfexec.Lock(true))
	case sdk.LockDisabled:
		opts = append(opts, tfexec.Lock(false))
	case sdk.LockDefault:
	}
	if settings.LockTimeout != "" {
		opts = append(opts, tfexec.LockTimeout(string(settings.LockTimeout)))
	}
	return opts
}

// PlanJSON returns the plan seeded with -plan and its bytes. Without one it runs
// terraform plan, then `terraform show -json <planfile>`, and returns the raw
// bytes terraform produced with the plan parsed from them.
func (s *ExecService) PlanJSON(ctx context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
	if summary, data, ok, err := s.cache.SeededPlanJSON(opts.Reread); ok {
		return summary, data, err
	}
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	logging.Logger().Debug("terraform.exec", "cmd", "plan-json", "dir", s.workingDir)
	start := time.Now()

	tf, err := s.newTerraform()
	if err != nil {
		return nil, nil, fmt.Errorf("planning: %w", err)
	}

	planFilePath := opts.PlanFile
	if planFilePath == "" {
		planFilePath = filepath.Join(s.workingDir, planFileName)
	}

	planOpts := buildTfexecPlanOptions(opts, s.settings, planFilePath)

	err = tf.run(ctx, func(ctx context.Context, tf *tfexec.Terraform) error {
		_, err := tf.Plan(ctx, planOpts...)
		return err
	})
	if err != nil {
		return nil, nil, fmt.Errorf("running terraform plan: %w", err)
	}

	data, err := s.runRawJSON(ctx, "show", "-json", planFilePath)
	if err != nil {
		return nil, nil, err
	}
	summary, err := terraform.LoadPlan(data)
	if err != nil {
		return nil, data, fmt.Errorf("reading plan file: %w", err)
	}
	logging.Logger().Debug("terraform.result", "cmd", "plan-json", "bytes", len(data), "duration", time.Since(start).String())
	return summary, data, nil
}

// ValidateJSON runs `terraform validate -json` and returns the raw bytes.
func (s *ExecService) ValidateJSON(ctx context.Context) ([]byte, error) {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	return s.runRawJSON(ctx, "validate", "-json")
}

// OutputJSON runs `terraform output -json` and returns the raw bytes.
func (s *ExecService) OutputJSON(ctx context.Context) ([]byte, error) {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	return s.runRawJSON(ctx, "output", "-json")
}

// VersionJSON runs `terraform version -json` and returns the raw bytes.
func (s *ExecService) VersionJSON(ctx context.Context) ([]byte, error) {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	return s.runRawJSON(ctx, "version", "-json")
}

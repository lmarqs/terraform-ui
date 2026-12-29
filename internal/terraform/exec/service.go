package exec

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/lmarqs/terraform-ui/internal/logging"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

const planFileName = "tfplan.out"

// ConsoleGrace is how long a cancelled console may take to stop before it is
// killed. Tests shorten it.
var ConsoleGrace = 10 * time.Second

// ExecService implements the Service interface by running the terraform (or tofu) binary.
type ExecService struct {
	workingDir string
	binaryPath string
	settings   sdk.TerraformSettings
	cache      *terraform.ServiceCache
	dirLock    *DirLock
	runs       *Runs
	refusal    *error // why this service and its WithSettings copies start no terraform; points to nil if they may
}

// NewExecService creates an ExecService with the given cache.
func NewExecService(workingDir, binaryPath string, cache *terraform.ServiceCache) *ExecService {
	warnOfLogLevelWithoutPath()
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

func warnOfLogLevelWithoutPath() {
	if name := firstSetLogLevelVariable(); name != "" && os.Getenv("TF_LOG_PATH") == "" {
		fmt.Fprintf(os.Stderr, "Warning: %s is set without TF_LOG_PATH, so terraform writes no log file. "+
			"Set TF_LOG_PATH to a file to get one.\n", name)
	}
}

// WithDir returns a new ExecService scoped to the given working directory.
func (s *ExecService) WithDir(dir string) sdk.Service {
	return &ExecService{
		workingDir: dir,
		binaryPath: s.binaryPath,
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
func (s *ExecService) binary() (string, error) {
	return s.binaryPath, *s.refusal
}

// PlanSnapshot reports whether the seeded plan is an immutable stdin snapshot.
func (s *ExecService) PlanSnapshot() bool { return s.cache.PlanSnapshot() }

// SeededPlan returns the plan loaded with -plan, or nil.
func (s *ExecService) SeededPlan() *sdk.PlanSummary {
	plan, _ := s.cache.GetPlan()
	return plan
}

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
	if _, state, ok, err := s.cache.State(); ok {
		return state, err
	}
	_, state, err := s.fetchState(ctx)
	return state, err
}

// fetchState asks terraform for the state, whatever the cache holds, and caches it with
// the list of its resources.
func (s *ExecService) fetchState(ctx context.Context) ([]sdk.Resource, *tfjson.State, error) {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	asked := s.cache.StateVersion()
	data, err := s.runJSON(ctx, "show", "-json", "-no-color")
	if err != nil {
		return nil, nil, err
	}
	state := &tfjson.State{}
	state.UseJSONNumber(true)
	if err := json.Unmarshal(data, state); err != nil {
		return nil, nil, fmt.Errorf("reading terraform state: %w", err)
	}
	resources := []sdk.Resource{}
	if state.Values != nil {
		resources = terraform.ParseStateResources(state.Values.RootModule)
	}
	s.cache.SetState(asked, resources, state)
	return resources, state, nil
}

// Plan runs terraform plan and returns the parsed changes.
func (s *ExecService) Plan(ctx context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
	// A plan seeded with -plan is the session's plan, as seeded
	// state is in loadState.
	if plan, ok, err := s.cache.SeededPlan(opts.Reread); ok {
		return plan, err
	}
	summary, _, err := s.plan(ctx, opts)
	return summary, err
}

// PlanJSON returns the plan seeded with -plan and its bytes. Without one it runs
// terraform plan, then `terraform show -json <planfile>`, and returns the raw
// bytes terraform produced with the plan parsed from them.
func (s *ExecService) PlanJSON(ctx context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, []byte, error) {
	if summary, data, ok, err := s.cache.SeededPlanJSON(opts.Reread); ok {
		return summary, data, err
	}
	return s.plan(ctx, opts)
}

func (s *ExecService) plan(ctx context.Context, opts sdk.PlanOptions) (summary *sdk.PlanSummary, data []byte, err error) {
	if opts.PlanFile == "" {
		opts.PlanFile = filepath.Join(s.workingDir, planFileName)
	}
	err = s.exclusively(ctx, "plan", func(ctx context.Context) (err error) {
		_, err = s.runArgs(ctx, opts.Writer, arguments(terraform.PlanCommand(s.settings, opts), "-input=false")...)
		if err != nil && !hasChanges(err) {
			return fmt.Errorf("running terraform plan: %w", err)
		}
		if data, err = s.runJSON(ctx, "show", "-json", "-no-color", opts.PlanFile); err != nil {
			data = nil
			return fmt.Errorf("reading plan file: %w", err)
		}
		if summary, err = terraform.LoadPlan(data); err != nil {
			return fmt.Errorf("reading plan file: %w", err)
		}
		return nil
	})
	return summary, data, err
}

// hasChanges reports whether err is the exit status 2 of a plan that worked, which
// terraform gives when TF_CLI_ARGS_plan holds -detailed-exitcode.
func hasChanges(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 2 && !errors.Is(err, context.Canceled)
}

// Apply runs terraform apply.
func (s *ExecService) Apply(ctx context.Context, opts sdk.ApplyOptions) error {
	err := s.exclusively(ctx, "apply", func(ctx context.Context) error {
		settings := s.settings
		if opts.PlanFile != "" && terraform.HasVariables(settings) {
			refused, err := s.knownToRefuseVariablesWithPlan(ctx)
			if err != nil {
				return err
			}
			if refused {
				settings = terraform.WithoutVariables(settings)
			}
		}
		_, err := s.runArgs(ctx, opts.Writer, arguments(terraform.ApplyCommand(settings, opts), "-input=false")...)
		return err
	})
	s.cache.InvalidateState() // a failed apply changes it too
	if err != nil {
		return fmt.Errorf("running terraform apply: %w", err)
	}
	return nil
}

// Validate runs terraform validate.
func (s *ExecService) Validate(ctx context.Context) ([]sdk.Diagnostic, error) {
	logging.Logger().Debug("terraform.exec", "cmd", "validate", "dir", s.workingDir)
	start := time.Now()

	data, err := s.ValidateJSON(ctx)
	if err != nil {
		logging.Logger().Debug("terraform.result", "cmd", "validate", "error", err.Error(), "duration", time.Since(start).String())
		return nil, err
	}
	var output tfjson.ValidateOutput
	if err := json.Unmarshal(data, &output); err != nil {
		return nil, fmt.Errorf("reading terraform validate: %w", err)
	}

	result := make([]sdk.Diagnostic, 0)
	for _, d := range output.Diagnostics {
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

	logging.Logger().Debug("terraform.result", "cmd", "validate", "diagnostics", len(result), "duration", time.Since(start).String())
	return result, nil
}

// Output returns all terraform outputs.
func (s *ExecService) Output(ctx context.Context) (map[string]sdk.OutputValue, error) {
	logging.Logger().Debug("terraform.exec", "cmd", "output", "dir", s.workingDir)
	start := time.Now()

	data, err := s.OutputJSON(ctx)
	if err != nil {
		logging.Logger().Debug("terraform.result", "cmd", "output", "error", err.Error(), "duration", time.Since(start).String())
		return nil, err
	}
	var outputs map[string]struct {
		Sensitive bool
		Type      json.RawMessage
		Value     any
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	// float64 would round large numbers and print them with exponents.
	dec.UseNumber()
	if err := dec.Decode(&outputs); err != nil {
		return nil, fmt.Errorf("reading terraform output: %w", err)
	}

	result := make(map[string]sdk.OutputValue)
	for name, output := range outputs {
		result[name] = sdk.OutputValue{
			Name:      name,
			Value:     output.Value,
			Type:      string(output.Type),
			Sensitive: output.Sensitive,
		}
	}

	logging.Logger().Debug("terraform.result", "cmd", "output", "count", len(result), "duration", time.Since(start).String())
	return result, nil
}

// Init runs terraform init.
func (s *ExecService) Init(ctx context.Context, opts sdk.InitOptions) error {
	err := s.exclusively(ctx, "init", func(ctx context.Context) error {
		_, err := s.runArgs(ctx, opts.Writer, arguments(terraform.InitCommand(s.settings, opts), "-input=false")...)
		return err
	})
	if err != nil {
		return fmt.Errorf("running terraform init: %w", err)
	}
	s.cache.InvalidateAll()
	return nil
}

// Version returns the terraform binary version and provider selections.
func (s *ExecService) Version(ctx context.Context) (*sdk.VersionInfo, error) {
	data, err := s.VersionJSON(ctx)
	if err != nil {
		return nil, err
	}
	var output tfjson.VersionOutput
	if err := json.Unmarshal(data, &output); err != nil {
		return nil, fmt.Errorf("reading terraform version: %w", err)
	}
	return &sdk.VersionInfo{TerraformVersion: output.Version, Providers: output.ProviderSelections}, nil
}

// ForceUnlock removes a state lock by ID.
func (s *ExecService) ForceUnlock(ctx context.Context, lockID string, opts sdk.ForceUnlockOptions) error {
	command := terraform.ForceUnlockCommand(s.settings, lockID, opts)
	var err error
	if opts.Force {
		err = s.change(ctx, command)
	} else {
		err = s.exclusively(ctx, command.Verb, func(ctx context.Context) error {
			return s.runOnTerminal(ctx, command)
		})
	}
	if err != nil {
		return fmt.Errorf("force-unlocking state (ID %s): %w", lockID, err)
	}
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

	args := []string{"console", "-no-color"}
	cmd := exec.CommandContext(ctx, binary, append(args, terraform.SettingFlags("console", s.settings)...)...)
	cmd.Dir = s.workingDir
	cmd.Stdin = strings.NewReader(expression + "\n")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// Console takes the state lock, which a kill can leave behind, so it is
	// interrupted first. Piped console ignores the interrupt and stops only when
	// the evaluation ends, which may be never; it writes no state, so unlike
	// the other commands it is killed after WaitDelay.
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

// ValidateJSON runs `terraform validate -json` and returns the raw bytes. Terraform exits 1
// for an invalid configuration too: with JSON, and not cancelled, that is its answer and no error.
func (s *ExecService) ValidateJSON(ctx context.Context) ([]byte, error) {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	data, err := s.runJSON(ctx, "validate", "-json", "-no-color")
	var exit *exec.ExitError
	invalidConfiguration := errors.As(err, &exit) && exit.ExitCode() == 1 && !errors.Is(err, context.Canceled) && json.Valid(data)
	if err != nil && !invalidConfiguration {
		return nil, err
	}
	return data, nil
}

// OutputJSON runs `terraform output -json` and returns the raw bytes.
func (s *ExecService) OutputJSON(ctx context.Context) ([]byte, error) {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	return s.runJSON(ctx, "output", "-json", "-no-color")
}

// Passthrough runs command with args, on the terminal or for its stdout.
func (s *ExecService) Passthrough(ctx context.Context, command, args []string, onTerminal bool) (printed []byte, err error) {
	err = s.exclusively(ctx, strings.Join(command, " "), func(ctx context.Context) (err error) {
		if onTerminal {
			return s.runOnTerminal(ctx, terraform.PassthroughCommand(s.settings, command, args))
		}
		args = append([]string{"-no-color"}, args...)
		passed := terraform.PassthroughCommand(s.settings, command, args)
		printed, err = s.runArgs(ctx, nil, append([]string{passed.Verb}, passed.Args...)...)
		return err
	})
	return printed, err
}

// VersionJSON runs `terraform version -json` and returns the raw bytes.
func (s *ExecService) VersionJSON(ctx context.Context) ([]byte, error) {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	return s.runJSON(ctx, "version", "-json", "-no-color")
}

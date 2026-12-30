package exec

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/logging"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// These values come from input prompts and from the variables of tfui.hcl, and terraform's errors quote them.
func TestExecService_WhenDebugLogging_ShouldNeverLogWhatTheUserTyped(t *testing.T) {
	const typed = "s3cr3t"
	for name, call := range map[string]func(context.Context, *ExecService) error{
		"import":   func(ctx context.Context, s *ExecService) error { return s.Import(ctx, "a."+typed, typed) },
		"state mv": func(ctx context.Context, s *ExecService) error { return s.StateMove(ctx, "a.b", typed) },
		"state rm": func(ctx context.Context, s *ExecService) error { return errorOf(s.StateRm(ctx, "a."+typed)) },
		"taint":    func(ctx context.Context, s *ExecService) error { return s.Taint(ctx, "a."+typed) },
		"untaint":  func(ctx context.Context, s *ExecService) error { return s.Untaint(ctx, "a."+typed) },
		"workspace select": func(ctx context.Context, s *ExecService) error {
			return s.WorkspaceSelect(ctx, typed)
		},
		"force-unlock": func(ctx context.Context, s *ExecService) error {
			return s.ForceUnlock(ctx, typed, sdk.ForceUnlockOptions{Force: true})
		},
		"init": func(ctx context.Context, s *ExecService) error {
			return s.WithSettings(sdk.TerraformSettings{Typed: sdk.TypedFlags{"-backend-config=password=" + typed}}).Init(ctx, sdk.InitOptions{})
		},
		"console": func(ctx context.Context, s *ExecService) error {
			_, err := s.WithSettings(sdk.TerraformSettings{Vars: map[string]string{"password": typed}}).Console(ctx, "1")
			return err
		},
		"plan": func(ctx context.Context, s *ExecService) error {
			_, err := s.WithSettings(sdk.TerraformSettings{Vars: map[string]string{"password": typed}}).Plan(ctx, sdk.PlanOptions{})
			return err
		},
		"apply": func(ctx context.Context, s *ExecService) error {
			return s.WithSettings(sdk.TerraformSettings{Vars: map[string]string{"password": typed}}).Apply(ctx, sdk.ApplyOptions{})
		},
		"plan show": func(ctx context.Context, s *ExecService) error {
			_, err := s.Plan(ctx, sdk.PlanOptions{})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			logDir := startDebugLog(t)
			script := `[ "$1" = version ] && { echo '{"terraform_version":"1.14.0"}'; exit 0; }
echo "Error: cannot use $*" >&2
exit 1`
			showGetsNoValueToQuote := name == "plan show"
			if showGetsNoValueToQuote {
				script = `[ "$1" = plan ] && exit 0
echo "Error: cannot use ` + typed + `" >&2
exit 1`
			}
			svc, _ := newConsoleService(t, script)

			err := call(context.Background(), svc)

			if err == nil || !strings.Contains(err.Error(), typed) {
				t.Fatalf("error = %v, want terraform's own for the user", err)
			}
			if strings.HasPrefix(name, "plan") || name == "apply" {
				logAsThePlanPluginDoes(err)
			}
			requireLoggedFailureWithout(t, logDir, typed)
		})
	}
}

func TestExecService_GivenDebugLogging_WhenCancelled_ShouldNeverLogWhatTheUserTyped(t *testing.T) {
	const typed = "s3cr3t"
	settings := sdk.TerraformSettings{Vars: map[string]string{"password": typed}}
	for name, call := range map[string]func(context.Context, *ExecService) error{
		"plan": func(ctx context.Context, s *ExecService) error {
			_, err := s.WithSettings(settings).Plan(ctx, sdk.PlanOptions{})
			return err
		},
		"apply": func(ctx context.Context, s *ExecService) error {
			return s.WithSettings(settings).Apply(ctx, sdk.ApplyOptions{})
		},
		"init": func(ctx context.Context, s *ExecService) error {
			return s.WithSettings(sdk.TerraformSettings{Typed: sdk.TypedFlags{"-backend-config=password=" + typed}}).Init(ctx, sdk.InitOptions{})
		},
	} {
		t.Run(name, func(t *testing.T) {
			logDir := startDebugLog(t)
			svc, dir := newConsoleService(t, `trap 'echo "Error: cannot use $*" >&2; exit 1' INT
: > started
while :; do sleep 0.01; done`)

			err := cancelOnceStarted(t, svc, dir, call)

			if err == nil || !strings.Contains(err.Error(), typed) {
				t.Fatalf("error = %v, want terraform's own for the user", err)
			}
			logAsThePlanPluginDoes(err)
			requireLoggedFailureWithout(t, logDir, typed)
		})
	}
}

func TestExecService_GivenDebugLogging_WhenAJSONCommandWarns_ShouldNotLogTheWarning(t *testing.T) {
	const typed = "s3cr3t"
	for name, call := range map[string]func(context.Context, *ExecService) ([]byte, error){
		"plan": func(ctx context.Context, s *ExecService) ([]byte, error) {
			_, err := s.Plan(ctx, sdk.PlanOptions{})
			return nil, err
		},
		"plan json": func(ctx context.Context, s *ExecService) ([]byte, error) {
			_, data, err := s.PlanJSON(ctx, sdk.PlanOptions{})
			return data, err
		},
		"validate": func(ctx context.Context, s *ExecService) ([]byte, error) { return s.ValidateJSON(ctx) },
		"output":   func(ctx context.Context, s *ExecService) ([]byte, error) { return s.OutputJSON(ctx) },
		"version":  func(ctx context.Context, s *ExecService) ([]byte, error) { return s.VersionJSON(ctx) },
	} {
		t.Run(name, func(t *testing.T) {
			logDir := startDebugLog(t)
			svc, _ := newConsoleService(t, `[ "$1" = plan ] && exit 0
echo "Warning: value `+typed+` is deprecated" >&2
echo '{"format_version":"1.2"}'`)

			data, err := call(context.Background(), svc)

			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), typed) {
				t.Errorf("JSON holds terraform's stderr: %s", data)
			}
			if log := string(readFile(t, filepath.Join(logDir, "session.log"))); strings.Contains(log, typed) {
				t.Errorf("log holds terraform's stderr: %s", log)
			}
		})
	}
}

func startDebugLog(t *testing.T) (logDir string) {
	t.Helper()
	logDir = t.TempDir()
	logging.Init(true, "test", "", "", logDir)
	t.Cleanup(func() { logging.Init(false, "", "", "", "") })
	return logDir
}

func requireLoggedFailureWithout(t *testing.T, logDir, typed string) {
	t.Helper()
	log, err := os.ReadFile(filepath.Join(logDir, "session.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), `"error":"exit status 1"`) {
		t.Errorf("log misses the failure: %s", log)
	}
	if strings.Contains(string(log), typed) {
		t.Errorf("log holds what the user typed: %s", log)
	}
}

func logAsThePlanPluginDoes(err error) {
	logging.Logger().Debug("plan.error", "error", err.Error())
}

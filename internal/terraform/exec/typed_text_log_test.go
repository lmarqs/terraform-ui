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
		"import":       func(ctx context.Context, s *ExecService) error { return s.Import(ctx, "a."+typed, typed) },
		"state mv":     func(ctx context.Context, s *ExecService) error { return s.StateMove(ctx, "a.b", typed) },
		"force-unlock": func(ctx context.Context, s *ExecService) error { return s.ForceUnlock(ctx, typed) },
		"init": func(ctx context.Context, s *ExecService) error {
			return s.Init(ctx, sdk.InitOptions{BackendConfig: []string{"password=" + typed}})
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
			logDir := t.TempDir()
			logging.Init(true, "test", "", "", logDir)
			t.Cleanup(func() { logging.Init(false, "", "", "", "") })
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
		})
	}
}

func logAsThePlanPluginDoes(err error) {
	logging.Logger().Debug("plan.error", "error", err.Error())
}

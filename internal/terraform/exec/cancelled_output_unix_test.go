//go:build unix

package exec

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// interruptibleTerraform waits in the subcommand blocked for an interrupt, and then
// runs onInterrupt. Its version command warns and succeeds.
func interruptibleTerraform(blocked, onInterrupt string) string {
	return `if [ "$1" = ` + blocked + ` ]; then
  trap '` + onInterrupt + `' INT
  : > started
  while :; do sleep 0.01; done
fi
[ "$1" = version ] && { echo '{"terraform_version":"1.14.0"}'; echo 'version warning' >&2; exit 0; }
exit 1`
}

func planReplacing(ctx context.Context, s *ExecService) error {
	_, err := s.Plan(ctx, sdk.PlanOptions{Replace: []string{"a.b"}})
	return err
}

func applySavedPlanWithVariables(ctx context.Context, s *ExecService) error {
	settings := sdk.TerraformSettings{Vars: map[string]string{"password": "s3cr3t"}}
	return s.WithSettings(settings).Apply(ctx, sdk.ApplyOptions{PlanFile: "saved.tfplan"})
}

func TestExecService_GivenTerraformFails_WhenCancelled_ShouldKeepItsErrorText(t *testing.T) {
	const failure = "exit status 1\nError: operation canceled\n"
	for logName, vars := range logEnvsThatChangeWhatStarts {
		for name, tt := range map[string]struct {
			call    func(context.Context, *ExecService) error
			blocked string
			want    string
		}{
			"plan":                         {callsThatWait["plan"], "plan", "running terraform plan: " + failure},
			"plan json":                    {callsThatWait["plan json"], "plan", "running terraform plan: " + failure},
			"plan after a version check":   {planReplacing, "plan", "running terraform plan: " + failure},
			"plan during a version check":  {planReplacing, "version", "running terraform plan: " + failure},
			"apply":                        {callsThatWait["apply"], "apply", "running terraform apply: " + failure},
			"apply during a version probe": {applySavedPlanWithVariables, "version", "running terraform apply: " + failure},
			"init":                         {callsThatWait["init"], "init", "running terraform init: " + failure},
		} {
			t.Run(name+" "+logName, func(t *testing.T) {
				setOnlyLogVariables(t, vars)
				svc, dir := newConsoleService(t, interruptibleTerraform(tt.blocked, `echo "Error: operation canceled" >&2; exit 1`))

				err := cancelOnceStarted(t, svc, dir, tt.call)

				if !errors.Is(err, context.Canceled) {
					t.Errorf("error = %v, want a cancellation", err)
				}
				if err == nil || err.Error() != tt.want {
					t.Errorf("error = %q, want %q", err, tt.want)
				}
			})
		}
	}
}

func TestExecService_GivenTerraformSucceeds_WhenCancelled_ShouldReportOnlyTheCancellation(t *testing.T) {
	for _, command := range []string{"plan", "apply", "init"} {
		t.Run(command, func(t *testing.T) {
			svc, dir := newConsoleService(t, interruptibleTerraform(command, `echo "Warning: stopping" >&2; exit 0`))

			err := cancelOnceStarted(t, svc, dir, callsThatWait[command])

			if !errors.Is(err, context.Canceled) {
				t.Errorf("error = %v, want a cancellation", err)
			}
			if want := "running terraform " + command + ": context canceled"; err == nil || err.Error() != want {
				t.Errorf("error = %q, want %q", err, want)
			}
		})
	}
}

func TestExecService_GivenAChangeThatSucceeds_WhenCancelled_ShouldReportTheCancellation(t *testing.T) {
	for method, args := range changes {
		t.Run(method, func(t *testing.T) {
			command, _, _ := strings.Cut(args, " ")
			svc, dir := newConsoleService(t, interruptibleTerraform(command, "exit 0"))

			err := cancelOnceStarted(t, svc, dir, func(ctx context.Context, s *ExecService) error {
				return serviceCalls[method].run(ctx, s)
			})

			if !errors.Is(err, context.Canceled) {
				t.Errorf("error = %v, want a cancellation", err)
			}
		})
	}
}

func TestExecServiceApply_GivenDebugLogging_WhenCancelledDuringTheVersionProbe_ShouldLogNoTerraformOutput(t *testing.T) {
	const typed = "s3cr3t"
	logDir := startDebugLog(t)
	svc, dir := newConsoleService(t, interruptibleTerraform("version", `echo "Error: cannot use `+typed+`" >&2; exit 1`))

	err := cancelOnceStarted(t, svc, dir, applySavedPlanWithVariables)

	if err == nil || !strings.Contains(err.Error(), typed) {
		t.Fatalf("error = %v, want terraform's own for the user", err)
	}
	requireLoggedFailureWithout(t, logDir, typed)
}

func TestExecServiceApply_WhenTheVersionProbeFails_ShouldStillApplyWithTheVariables(t *testing.T) {
	svc, dir := newConsoleService(t, `[ "$1" = version ] && { echo "Error: no version" >&2; exit 1; }
echo "$*" > applied`)

	if err := applySavedPlanWithVariables(context.Background(), svc); err != nil {
		t.Fatal(err)
	}

	if got := string(readFile(t, filepath.Join(dir, "applied"))); !strings.HasPrefix(got, "apply ") || !strings.Contains(got, "-var password=s3cr3t") {
		t.Errorf("terraform ran %q, want the apply with its variables", got)
	}
}

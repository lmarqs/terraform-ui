package exec

import (
	"context"
	"errors"
	osexec "os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestValidateJSON_GivenAnInvalidConfiguration_ShouldReturnWhatTerraformPrints(t *testing.T) {
	const printed = `{"valid":false,"diagnostics":[{"severity":"error","summary":"Reference to undeclared input variable"}]}` + "\n"
	svc, _ := newConsoleService(t, `echo '`+strings.TrimSpace(printed)+`'
exit 1`)

	data, err := svc.ValidateJSON(context.Background())
	diagnostics, parsedErr := svc.Validate(context.Background())

	if err != nil || string(data) != printed {
		t.Errorf("ValidateJSON() = %q, %v, want %q", data, err, printed)
	}
	want := []sdk.Diagnostic{{Severity: "error", Summary: "Reference to undeclared input variable"}}
	if parsedErr != nil || !slices.Equal(diagnostics, want) {
		t.Errorf("Validate() = %v, %v, want %v", diagnostics, parsedErr, want)
	}
}

func TestValidateJSON_GivenAFailureWithoutJSON_ShouldReturnTerraformsError(t *testing.T) {
	for name, stdout := range map[string]string{"empty": "", "text": "echo 'some text'\n", "cut short": "echo '{\"valid\":'\n"} {
		t.Run(name, func(t *testing.T) {
			svc, _ := newConsoleService(t, stdout+`echo 'Error: no such command' >&2
exit 1`)

			data, err := svc.ValidateJSON(context.Background())
			_, parsedErr := svc.Validate(context.Background())

			if parsedErr == nil || !strings.Contains(parsedErr.Error(), "Error: no such command") {
				t.Errorf("Validate() error = %v, want terraform's", parsedErr)
			}
			if data != nil || err == nil || !strings.Contains(err.Error(), "Error: no such command") {
				t.Errorf("ValidateJSON() = %q, %v, want terraform's error alone", data, err)
			}
		})
	}
}

var validations = map[string]func(context.Context, *ExecService) error{
	"Validate":     func(ctx context.Context, s *ExecService) error { _, err := s.Validate(ctx); return err },
	"ValidateJSON": func(ctx context.Context, s *ExecService) error { _, err := s.ValidateJSON(ctx); return err },
}

func TestValidate_GivenJSONAndAnotherExitStatusThan1_ShouldFail(t *testing.T) {
	for name, validate := range validations {
		t.Run(name, func(t *testing.T) {
			svc, _ := newConsoleService(t, `echo '{"valid":true,"diagnostics":[]}'
exit 2`)

			err := validate(context.Background(), svc)

			var exit *osexec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 2 {
				t.Errorf("error = %v, want exit status 2", err)
			}
		})
	}
}

func TestValidate_GivenJSON_WhenCancelled_ShouldReturnTheCancellation(t *testing.T) {
	for name, validate := range validations {
		t.Run(name, func(t *testing.T) {
			svc, dir := newConsoleService(t, `trap 'exit 1' INT
echo '{"valid":true,"diagnostics":[]}'
: > started
while :; do sleep 0.01; done`)

			if err := cancelOnceStarted(t, svc, dir, validate); !errors.Is(err, context.Canceled) {
				t.Errorf("error = %v, want a cancellation", err)
			}
		})
	}
}

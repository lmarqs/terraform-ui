package exec

import (
	"context"
	"strings"
	"testing"
)

func TestValidateJSON_GivenAnInvalidConfiguration_ShouldReturnWhatTerraformPrints(t *testing.T) {
	const printed = `{"valid":false,"diagnostics":[{"severity":"error","summary":"Reference to undeclared input variable"}]}` + "\n"
	svc, _ := newConsoleService(t, `echo '`+strings.TrimSpace(printed)+`'
exit 1`)

	data, err := svc.ValidateJSON(context.Background())

	if err != nil || string(data) != printed {
		t.Errorf("ValidateJSON() = %q, %v, want %q", data, err, printed)
	}
}

func TestValidateJSON_GivenAFailureWithoutJSON_ShouldReturnTerraformsError(t *testing.T) {
	for name, stdout := range map[string]string{"empty": "", "text": "echo 'some text'\n", "cut short": "echo '{\"valid\":'\n"} {
		t.Run(name, func(t *testing.T) {
			svc, _ := newConsoleService(t, stdout+`echo 'Error: no such command' >&2
exit 1`)

			data, err := svc.ValidateJSON(context.Background())

			if data != nil || err == nil || !strings.Contains(err.Error(), "Error: no such command") {
				t.Errorf("ValidateJSON() = %q, %v, want terraform's error alone", data, err)
			}
		})
	}
}

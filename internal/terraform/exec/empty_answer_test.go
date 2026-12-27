package exec

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/terraform"
)

// answering returns a service whose terraform answers every command but version with stdout.
func answering(t *testing.T, stdout string) *ExecService {
	t.Helper()
	dir := t.TempDir()
	binary := filepath.Join(dir, "terraform")
	script := "#!/bin/sh\nif [ \"$1 $2\" = 'version -json' ] && [ ! -e '" + dir + "/no-version' ]; then echo '{\"terraform_version\":\"1.14.0\"}'; exit; fi\nprintf '" + stdout + "'\n"
	if err := os.WriteFile(binary, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return NewExecService(dir, binary, terraform.NewServiceCache())
}

func TestWorkspace_GivenABlankAnswer_ShouldFail(t *testing.T) {
	for _, stdout := range []string{"", `\n`, `  \n`} {
		if name, err := answering(t, stdout).Workspace(context.Background()); err == nil {
			t.Errorf("Workspace() of %q = %q, want an error", stdout, name)
		}
	}
	if name, err := answering(t, `prod\n`).Workspace(context.Background()); name != "prod" || err != nil {
		t.Errorf("Workspace() = %q, %v, want prod", name, err)
	}
}

func TestWorkspaceList_ShouldHoldOnlyWhatTerraformLists(t *testing.T) {
	for stdout, want := range map[string][]string{
		"":                       {},
		`  default\n* prod\n`:    {"default", "prod"},
		`  default\n  staging\n`: {"default", "staging"}, // the selected one was deleted elsewhere
	} {
		if got, err := answering(t, stdout).WorkspaceList(context.Background()); err != nil || !slices.Equal(got, want) {
			t.Errorf("WorkspaceList() of %q = %q, %v, want %q", stdout, got, err, want)
		}
	}
}

func TestJSON_GivenABlankAnswer_ShouldFail(t *testing.T) {
	for name, call := range map[string]func(*ExecService) ([]byte, error){
		"validate": func(s *ExecService) ([]byte, error) { return s.ValidateJSON(context.Background()) },
		"output":   func(s *ExecService) ([]byte, error) { return s.OutputJSON(context.Background()) },
		"version":  func(s *ExecService) ([]byte, error) { return s.VersionJSON(context.Background()) },
	} {
		t.Run(name, func(t *testing.T) {
			svc := answering(t, `\n`)
			if err := os.WriteFile(filepath.Join(svc.workingDir, "no-version"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			if data, err := call(svc); err == nil || !strings.Contains(err.Error(), "terraform "+name) {
				t.Errorf("= %q, %v, want an error that names terraform %s", data, err, name)
			}
		})
	}
}

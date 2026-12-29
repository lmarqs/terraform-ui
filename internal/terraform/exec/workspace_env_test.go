package exec

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// newEnvLogService returns a service on a fake terraform that appends each
// call's arguments and TF_WORKSPACE to the returned log.
func newEnvLogService(t *testing.T) (*ExecService, string) {
	t.Helper()
	dir := t.TempDir()
	binary := filepath.Join(dir, "terraform")
	log := filepath.Join(dir, "calls.log")
	script := "#!/bin/sh\necho \"$* TF_WORKSPACE=$TF_WORKSPACE\" >> '" + log + "'\n" +
		`if [ "$1" = version ]; then echo '{"terraform_version":"1.14.0","platform":"linux_amd64","provider_selections":{}}'; fi` + "\n"
	if err := os.WriteFile(binary, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return NewExecService(dir, binary, nil), log
}

func readEnvLog(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

func TestService_GivenTFWorkspace_ShouldStartNoCommand(t *testing.T) {
	calls := map[string]func(context.Context, sdk.Service) error{
		"Plan": func(ctx context.Context, s sdk.Service) error {
			_, err := s.Plan(ctx, sdk.PlanOptions{})
			return err
		},
		"PlanJSON": func(ctx context.Context, s sdk.Service) error {
			_, _, err := s.PlanJSON(ctx, sdk.PlanOptions{})
			return err
		},
		"Apply": func(ctx context.Context, s sdk.Service) error { return s.Apply(ctx, sdk.ApplyOptions{}) },
		"StateList": func(ctx context.Context, s sdk.Service) error {
			_, err := s.StateList(ctx)
			return err
		},
		"Show": func(ctx context.Context, s sdk.Service) error {
			_, err := s.Show(ctx, sdk.InstanceKey{Address: "terraform_data.a"}, "")
			return err
		},
		"Workspace": func(ctx context.Context, s sdk.Service) error {
			_, err := s.Workspace(ctx)
			return err
		},
		"WorkspaceList": func(ctx context.Context, s sdk.Service) error {
			_, err := s.WorkspaceList(ctx)
			return err
		},
		"WorkspaceSelect": func(ctx context.Context, s sdk.Service) error { return s.WorkspaceSelect(ctx, "dev") },
		"WorkspaceNew": func(ctx context.Context, s sdk.Service) error {
			return s.WorkspaceNew(ctx, "dev")
		},
		"WorkspaceDelete": func(ctx context.Context, s sdk.Service) error {
			return s.WorkspaceDelete(ctx, "dev", sdk.WorkspaceDeleteOptions{})
		},
		"StateRm": func(ctx context.Context, s sdk.Service) error { return s.StateRm(ctx, "terraform_data.a") },
		"StateMove": func(ctx context.Context, s sdk.Service) error {
			return s.StateMove(ctx, "terraform_data.a", "terraform_data.b")
		},
		"Import":  func(ctx context.Context, s sdk.Service) error { return s.Import(ctx, "terraform_data.a", "id") },
		"Taint":   func(ctx context.Context, s sdk.Service) error { return s.Taint(ctx, "terraform_data.a") },
		"Untaint": func(ctx context.Context, s sdk.Service) error { return s.Untaint(ctx, "terraform_data.a") },
		"Validate": func(ctx context.Context, s sdk.Service) error {
			_, err := s.Validate(ctx)
			return err
		},
		"ValidateJSON": func(ctx context.Context, s sdk.Service) error {
			_, err := s.ValidateJSON(ctx)
			return err
		},
		"Output": func(ctx context.Context, s sdk.Service) error {
			_, err := s.Output(ctx)
			return err
		},
		"OutputJSON": func(ctx context.Context, s sdk.Service) error {
			_, err := s.OutputJSON(ctx)
			return err
		},
		"Passthrough": func(ctx context.Context, s sdk.Service) error {
			_, err := s.Passthrough(ctx, []string{"output"}, []string{"-raw", "url"}, false)
			return err
		},
		"Init": func(ctx context.Context, s sdk.Service) error { return s.Init(ctx, sdk.InitOptions{}) },
		"ForceUnlock": func(ctx context.Context, s sdk.Service) error {
			return s.ForceUnlock(ctx, "lock-id", sdk.ForceUnlockOptions{Force: true})
		},
		"Console": func(ctx context.Context, s sdk.Service) error {
			_, err := s.Console(ctx, "1 + 1")
			return err
		},
		"Version": func(ctx context.Context, s sdk.Service) error {
			_, err := s.Version(ctx)
			return err
		},
		"VersionJSON": func(ctx context.Context, s sdk.Service) error {
			_, err := s.VersionJSON(ctx)
			return err
		},
	}
	startsNothing := map[string]string{
		"WithDir":      "only builds another Service",
		"WithSettings": "only builds another Service",
	}

	service := reflect.TypeOf((*sdk.Service)(nil)).Elem()
	for i := range service.NumMethod() {
		name := service.Method(i).Name
		if _, ok := calls[name]; !ok && startsNothing[name] == "" {
			t.Errorf("sdk.Service.%s has no row: add its call, or the reason it never starts terraform", name)
		}
	}

	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			t.Run("set", func(t *testing.T) {
				t.Setenv("TF_WORKSPACE", "prod")
				svc, log := newEnvLogService(t)

				err := call(t.Context(), svc)

				for _, want := range []string{`TF_WORKSPACE is set to "prod"`, "terraform workspace select"} {
					if err == nil || !strings.Contains(err.Error(), want) {
						t.Errorf("error = %v, want it to contain %q", err, want)
					}
				}
				if got := readEnvLog(t, log); got != "" {
					t.Errorf("terraform ran: %q", got)
				}
			})
			for _, state := range []string{"empty", "unset"} {
				t.Run(state, func(t *testing.T) {
					t.Setenv("TF_WORKSPACE", "")
					if state == "unset" {
						if err := os.Unsetenv("TF_WORKSPACE"); err != nil {
							t.Fatal(err)
						}
					}
					svc, log := newEnvLogService(t)

					// The fake answers too little for every call to succeed.
					_ = call(t.Context(), svc)

					got := readEnvLog(t, log)
					if got == "" {
						t.Fatal("terraform did not run")
					}
					for _, line := range strings.Split(strings.TrimSuffix(got, "\n"), "\n") {
						if !strings.HasSuffix(line, " TF_WORKSPACE=") {
							t.Errorf("a command saw a workspace: %q", line)
						}
					}
				})
			}
		})
	}
}

package exec

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

var logVariables = []string{"TF_LOG", "TF_LOG_CORE", "TF_LOG_PROVIDER", "TF_LOG_PATH"}

func TestMain(m *testing.M) {
	unsetDeveloperLogVariables()
	os.Exit(m.Run())
}

func unsetDeveloperLogVariables() {
	for _, name := range logVariables {
		_ = os.Unsetenv(name)
	}
}

func setOnlyLogVariables(t *testing.T, vars map[string]string) {
	t.Helper()
	for _, name := range logVariables {
		t.Setenv(name, vars[name])
	}
}

const terraformRecordingLogVariables = `case $1 in
version) echo '{"terraform_version":"1.14.0"}' ;;
show) echo '{"format_version":"1.2"}' ;;
plan | init)
	printf '%s\n' "TF_LOG=$TF_LOG" "TF_LOG_CORE=$TF_LOG_CORE" "TF_LOG_PROVIDER=$TF_LOG_PROVIDER" > "levels-$1"
	printf '%s\n' "$TF_LOG_PATH" > "path-$1"
	;;
esac`

var callsThroughTerraformExecAndRunArgs = map[string]func(*ExecService) error{
	"plan": func(s *ExecService) error {
		_, err := s.Plan(context.Background(), sdk.PlanOptions{})
		return err
	},
	"init": func(s *ExecService) error { return s.Init(context.Background(), sdk.InitOptions{}) },
}

func TestExecService_GivenLogPath_ShouldGiveTerraformTheLogVariables(t *testing.T) {
	tests := map[string]struct {
		vars     map[string]string
		wantPath bool
	}{
		"every level": {
			vars:     map[string]string{"TF_LOG": "DEBUG", "TF_LOG_CORE": "INFO", "TF_LOG_PROVIDER": "TRACE", "TF_LOG_PATH": "/x/tf.log"},
			wantPath: true,
		},
		"core level only":                     {vars: map[string]string{"TF_LOG_CORE": "INFO", "TF_LOG_PATH": "/x/tf.log"}, wantPath: true},
		"no level, so terraform logs nothing": {vars: map[string]string{"TF_LOG_PATH": "/x/tf.log"}},
	}
	for name, tt := range tests {
		for command, call := range callsThroughTerraformExecAndRunArgs {
			t.Run(name+"/"+command, func(t *testing.T) {
				setOnlyLogVariables(t, tt.vars)
				svc, dir := newConsoleService(t, terraformRecordingLogVariables)

				if err := call(svc); err != nil {
					t.Fatal(err)
				}

				want := "TF_LOG=" + tt.vars["TF_LOG"] + "\nTF_LOG_CORE=" + tt.vars["TF_LOG_CORE"] +
					"\nTF_LOG_PROVIDER=" + tt.vars["TF_LOG_PROVIDER"] + "\n"
				if got := string(readFile(t, filepath.Join(dir, "levels-"+command))); got != want {
					t.Errorf("terraform got\n%swant\n%s", got, want)
				}
				got := string(readFile(t, filepath.Join(dir, "path-"+command)))
				if tt.wantPath && got != "/x/tf.log\n" {
					t.Errorf("terraform got TF_LOG_PATH=%q, want /x/tf.log", got)
				}
			})
		}
	}
}

func TestExecService_GivenLogPath_ShouldStreamOnlyWhatPlanAndApplyPrint(t *testing.T) {
	calls := map[string]func(*ExecService, io.Writer) error{
		"plan": func(s *ExecService, w io.Writer) error {
			_, err := s.Plan(context.Background(), sdk.PlanOptions{Writer: w})
			return err
		},
		"apply": func(s *ExecService, w io.Writer) error {
			return s.Apply(context.Background(), sdk.ApplyOptions{Writer: w})
		},
	}
	for command, call := range calls {
		t.Run(command, func(t *testing.T) {
			setOnlyLogVariables(t, map[string]string{"TF_LOG": "DEBUG", "TF_LOG_PATH": os.DevNull})
			svc, _ := newConsoleService(t, `case $1 in
version) echo '{"terraform_version":"1.14.0"}'; echo "version warning" >&2 ;;
show) echo '{"format_version":"1.2"}' ;;
*) echo "$1 output"; echo "$1 warning" >&2 ;;
esac`)
			var out strings.Builder

			if err := call(svc, &out); err != nil {
				t.Fatal(err)
			}

			got := slices.Sorted(strings.Lines(out.String()))
			if want := []string{command + " output\n", command + " warning\n"}; !slices.Equal(got, want) {
				t.Errorf("the writer got %q, want %q", got, want)
			}
		})
	}
}

func captureStderr(t *testing.T, run func()) string {
	t.Helper()
	file, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stderr
	os.Stderr = file
	defer func() { os.Stderr = previous }()
	run()
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	written, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(written)
}

func TestNewExecService_ShouldWarnOnceOfALogLevelWithoutALogPath(t *testing.T) {
	warning := func(name string) string {
		return "Warning: " + name + " is set without TF_LOG_PATH, so terraform writes no log file. " +
			"Set TF_LOG_PATH to a file to get one.\n"
	}
	tests := map[string]struct {
		vars map[string]string
		want string
	}{
		"TF_LOG":           {vars: map[string]string{"TF_LOG": "DEBUG"}, want: warning("TF_LOG")},
		"TF_LOG_CORE":      {vars: map[string]string{"TF_LOG_CORE": "DEBUG"}, want: warning("TF_LOG_CORE")},
		"TF_LOG_PROVIDER":  {vars: map[string]string{"TF_LOG_PROVIDER": "DEBUG"}, want: warning("TF_LOG_PROVIDER")},
		"with TF_LOG_PATH": {vars: map[string]string{"TF_LOG": "DEBUG", "TF_LOG_PATH": "/x/tf.log"}},
		"none":             {},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			setOnlyLogVariables(t, tt.vars)

			var dir string
			got := captureStderr(t, func() {
				var svc *ExecService
				svc, dir = newConsoleService(t, terraformRecordingLogVariables)
				commands := svc.WithDir(dir).(*ExecService).WithSettings(sdk.TerraformSettings{}).(*ExecService)
				for _, call := range callsThroughTerraformExecAndRunArgs {
					if err := call(commands); err != nil {
						t.Fatal(err)
					}
				}
			})

			if got != tt.want {
				t.Errorf("stderr = %q, want %q", got, tt.want)
			}
			if tt.vars["TF_LOG_PATH"] == "" {
				for command := range callsThroughTerraformExecAndRunArgs {
					const blank = "TF_LOG=\nTF_LOG_CORE=\nTF_LOG_PROVIDER=\n"
					if got := string(readFile(t, filepath.Join(dir, "levels-"+command))); got != blank {
						t.Errorf("%s got\n%swant no level", command, got)
					}
				}
			}
		})
	}
}

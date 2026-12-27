package exec

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

var logVariables = []string{"TF_LOG", "TF_LOG_CORE", "TF_LOG_PROVIDER", "TF_LOG_PATH"}

// TestMain unsets the developer's log variables, which change the commands that
// terraform gets and what is written to stderr.
func TestMain(m *testing.M) {
	for _, name := range logVariables {
		_ = os.Unsetenv(name)
	}
	os.Exit(m.Run())
}

// setLogEnv sets the four log variables of terraform, to empty when vars does not hold one.
func setLogEnv(t *testing.T, vars map[string]string) {
	t.Helper()
	for _, name := range logVariables {
		t.Setenv(name, vars[name])
	}
}

// logEnvTerraform writes the log variables that plan and init get to a file named after
// the command.
const logEnvTerraform = `case $1 in
version) echo '{"terraform_version":"1.14.0"}' ;;
show) echo '{"format_version":"1.2"}' ;;
plan | init)
	printf '%s\n' "TF_LOG=$TF_LOG" "TF_LOG_CORE=$TF_LOG_CORE" "TF_LOG_PROVIDER=$TF_LOG_PROVIDER" > "levels-$1"
	printf '%s\n' "$TF_LOG_PATH" > "path-$1"
	;;
esac`

// logEnvCalls starts terraform through terraform-exec and with runArgs.
var logEnvCalls = map[string]func(*ExecService) error{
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
		"core level only": {vars: map[string]string{"TF_LOG_CORE": "INFO", "TF_LOG_PATH": "/x/tf.log"}, wantPath: true},
		// terraform logs nothing without a level, so it needs no path either.
		"no level": {vars: map[string]string{"TF_LOG_PATH": "/x/tf.log"}},
	}
	for name, tt := range tests {
		for command, call := range logEnvCalls {
			t.Run(name+"/"+command, func(t *testing.T) {
				setLogEnv(t, tt.vars)
				svc, dir := newConsoleService(t, logEnvTerraform)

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

// captureStderr returns what is written to os.Stderr while run runs.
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
			setLogEnv(t, tt.vars)

			var dir string
			got := captureStderr(t, func() {
				var svc *ExecService
				svc, dir = newConsoleService(t, logEnvTerraform)
				commands := svc.WithDir(dir).(*ExecService).WithSettings(sdk.TerraformSettings{}).(*ExecService)
				for _, call := range logEnvCalls {
					if err := call(commands); err != nil {
						t.Fatal(err)
					}
				}
			})

			if got != tt.want {
				t.Errorf("stderr = %q, want %q", got, tt.want)
			}
			if tt.vars["TF_LOG_PATH"] == "" {
				for command := range logEnvCalls {
					const blank = "TF_LOG=\nTF_LOG_CORE=\nTF_LOG_PROVIDER=\n"
					if got := string(readFile(t, filepath.Join(dir, "levels-"+command))); got != blank {
						t.Errorf("%s got\n%swant no level", command, got)
					}
				}
			}
		})
	}
}

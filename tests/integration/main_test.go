//go:build integration

package integration

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

var binaryPath string

func TestMain(m *testing.M) {
	unsetDeveloperLogVariables()
	os.Exit(run(m))
}

func run(m *testing.M) int {
	if _, err := exec.LookPath("terraform"); err != nil {
		fmt.Println("skipping integration tests: terraform not found")
		return 0
	}

	runDir, err := os.MkdirTemp("", "tfui-integration-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to create the run directory: %v\n", err)
		return 1
	}
	defer os.RemoveAll(runDir)

	pluginCache := filepath.Join(runDir, "plugin-cache")
	if err := errors.Join(
		os.Mkdir(pluginCache, 0o755),
		os.Unsetenv("TF_DATA_DIR"),
		os.Setenv("TF_PLUGIN_CACHE_DIR", pluginCache),
		// Without this, an init with no lock file downloads the provider again despite the cache.
		os.Setenv("TF_PLUGIN_CACHE_MAY_BREAK_DEPENDENCY_LOCK_FILE", "1"),
	); err != nil {
		fmt.Fprintf(os.Stderr, "failed to set up the plugin cache: %v\n", err)
		return 1
	}

	binaryPath = filepath.Join(runDir, "tfui-integration-test")
	if runtime.GOOS == "windows" {
		binaryPath += ".exe"
	}

	buildCmd := exec.Command("go", "build", "-ldflags", "-X main.version=0.0.0-test", "-o", binaryPath, "./cmd/tfui")
	buildCmd.Dir = findProjectRoot()
	buildCmd.Stdout = os.Stdout
	buildCmd.Stderr = os.Stderr
	if err := buildCmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "failed to build binary: %v\n", err)
		return 1
	}

	return m.Run()
}

func unsetDeveloperLogVariables() {
	for _, name := range []string{"TF_LOG", "TF_LOG_CORE", "TF_LOG_PROVIDER", "TF_LOG_PATH"} {
		_ = os.Unsetenv(name)
	}
}

func findProjectRoot() string {
	_, filename, _, _ := runtime.Caller(0)
	dir := filepath.Dir(filename)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			panic("could not find project root (go.mod)")
		}
		dir = parent
	}
}

func fixtureDir(name string) string {
	return filepath.Join(findProjectRoot(), "tests", "fixtures", name)
}

// recorded is the recorded command tfui prints for terraform run in dir: every
// recorded command carries -chdir=<dir> after the binary, quoted as tfui quotes it.
// An empty dir is the test process's working directory, which runTfui's child inherits.
func recorded(t *testing.T, dir, command string) string {
	t.Helper()
	if dir == "" {
		var err error
		if dir, err = os.Getwd(); err != nil {
			t.Fatal(err)
		}
	}
	return sdk.Command{Binary: "terraform", Dir: dir, Verb: command}.String()
}

func runTfui(args ...string) (string, string, error) {
	return runTfuiIn("", args...)
}

// runTfuiIn runs the tfui binary with the given working directory.
// An empty dir leaves cmd.Dir unset (process inherits the test process cwd).
// Stderr is captured on success as well as failure — plugins report
// outcomes (e.g. "Apply complete.") on the status channel.
func runTfuiIn(dir string, args ...string) (string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binaryPath, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

// runTfuiEnv runs the tfui binary with extra environment variables appended
// to the inherited environment.
func runTfuiEnv(env []string, args ...string) (string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binaryPath, args...)
	cmd.Env = append(os.Environ(), env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func isExitCode(err error, code int) bool {
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode() == code
	}
	return false
}

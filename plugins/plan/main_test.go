package plan

import (
	"os"
	"testing"
)

// TestMain gives the package its own temp folder: many tests start a plan and
// never shut the plugin down, which would leave the plan's folder behind.
func TestMain(m *testing.M) {
	temp, err := os.MkdirTemp("", "tfui-test-*")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("TMPDIR", temp)
	code := m.Run()
	_ = os.RemoveAll(temp)
	os.Exit(code)
}

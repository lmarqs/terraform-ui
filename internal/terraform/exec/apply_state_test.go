package exec

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

const (
	emptyState = `{"format_version":"1.0"}`
	oneInState = `{"format_version":"1.0","terraform_version":"1.14.0","values":{"root_module":{"resources":[{"address":"a.b","mode":"managed","type":"a","name":"b"}]}}}`
)

func writeIn(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// errorOf drops the answer of a call.
func errorOf(_ string, err error) error { return err }

func listed(t *testing.T, svc *ExecService) int {
	t.Helper()
	resources, err := svc.StateList(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return len(resources)
}

func TestExecServiceApply_GivenAListedState_WhenTheApplyEnds_ShouldListTheNewState(t *testing.T) {
	for name, exit := range map[string]string{"applied": "0", "failed partway": "1"} {
		t.Run(name, func(t *testing.T) {
			svc, dir := newConsoleService(t, `case "$1" in show) cat state ;; apply) mv applied state; exit `+exit+` ;; esac`)
			writeIn(t, dir, "state", emptyState)
			writeIn(t, dir, "applied", oneInState)
			before := listed(t, svc)

			if err := svc.Apply(context.Background(), sdk.ApplyOptions{}); (err != nil) != (exit == "1") {
				t.Fatalf("Apply() error = %v", err)
			}

			if after := listed(t, svc); before != 0 || after != 1 {
				t.Errorf("listed %d resources before the apply and %d after it, want 0 and 1", before, after)
			}
		})
	}
}

func TestExecServiceStateRm_GivenAListedState_WhenTheRemovalFails_ShouldListTheStateAgain(t *testing.T) {
	svc, dir := newConsoleService(t, `case "$1" in show) cat state ;; state) mv left state; exit 1 ;; esac`)
	writeIn(t, dir, "state", emptyState)
	writeIn(t, dir, "left", oneInState)
	before := listed(t, svc)

	if _, err := svc.StateRm(context.Background(), "a.c"); err == nil {
		t.Fatal("setup: the removal did not fail")
	}

	if after := listed(t, svc); before != 0 || after != 1 {
		t.Errorf("listed %d resources before the removal and %d after it, want 0 and 1", before, after)
	}
}

func TestExecServiceStateRm_ShouldReturnTheLastLineOfTerraformsAnswer(t *testing.T) {
	svc, _ := newConsoleService(t, `echo "Removed a.b"; echo "Successfully removed 1 resource instance(s)."`)

	answer, err := svc.StateRm(context.Background(), "a.b", "a.c")

	if want := "Successfully removed 1 resource instance(s)."; err != nil || answer != want {
		t.Errorf("StateRm() = %q, %v, want %q", answer, err, want)
	}
}

package exec

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// heldApply applies until the file release exists, and shows what the file state holds.
const heldApply = `case "$1" in
apply)
	: > started
	until [ -e release ]; do sleep 0.01; done
	[ ! -e fail ] || exit 1 ;;
show)
	cat state
	if [ -e hold-show ]; then : > showing; until [ -e release ]; do sleep 0.01; done; fi ;;
esac`

func TestExecService_GivenAnApplyRunning_WhenTheStateIsListed_ShouldAnswerAtOnceAndAskAgainAfterTheApply(t *testing.T) {
	for name, fails := range map[string]bool{"applied": false, "failed partway": true} {
		t.Run(name, func(t *testing.T) {
			svc, dir := newConsoleService(t, heldApply)
			writeIn(t, dir, "state", emptyState)
			if fails {
				writeIn(t, dir, "fail", "")
			}
			applied := make(chan error, 1)
			go func() { applied <- svc.Apply(context.Background(), sdk.ApplyOptions{}) }()
			awaitFile(t, filepath.Join(dir, "started"))

			during := listed(t, svc)
			writeIn(t, dir, "state", oneInState)
			writeIn(t, dir, "release", "")
			if err := <-applied; (err != nil) != fails {
				t.Fatalf("Apply() error = %v", err)
			}

			if after := listed(t, svc); during != 0 || after != 1 {
				t.Errorf("listed %d resources during the apply and %d after it, want 0 and 1", during, after)
			}
		})
	}
}

func TestExecService_GivenAStateReadThatAChangeOvertakes_WhenListedAgain_ShouldNotShowTheOldState(t *testing.T) {
	svc, dir := newConsoleService(t, heldApply)
	writeIn(t, dir, "state", emptyState)
	writeIn(t, dir, "hold-show", "")
	read := make(chan struct{})
	go func() {
		defer close(read)
		_, _ = svc.StateList(context.Background())
	}()
	awaitFile(t, filepath.Join(dir, "showing"))

	writeIn(t, dir, "state", oneInState)
	if _, err := svc.StateRm(context.Background(), "x.y"); err != nil {
		t.Fatal(err)
	}
	writeIn(t, dir, "release", "")
	<-read

	if got := listed(t, svc); got != 1 {
		t.Errorf("listed %d resources, want the one that the change left", got)
	}
}

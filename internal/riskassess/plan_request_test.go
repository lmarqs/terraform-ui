package riskassess

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func TestRequestPlan_GivenBrokenPolicy_ShouldPlanThePinsAndPublishTheSummary(t *testing.T) {
	tests := []struct {
		name string
		pins sdk.Pins
		want []string
	}{
		{name: "no pins plans without targets"},
		{name: "pins are the targets", pins: sdk.Pins{"aws_instance.web"}, want: []string{"aws_instance.web"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			writePolicyFile(t, root, "tfui.hcl", `defaults { risk_policy = "missing.rego" }`)
			planned := &sdk.PlanSummary{}
			var artifact string
			svc := &sdktest.MockService{}
			svc.PlanFn = func(_ context.Context, opts sdk.PlanOptions) (*sdk.PlanSummary, error) {
				artifact = opts.PlanFile
				if err := os.WriteFile(artifact, []byte("saved plan"), 0600); err != nil {
					t.Fatal(err)
				}
				return planned, nil
			}
			h := newHarness(t, root, svc)
			h.current = h.current.WithPins(tt.pins)

			id, cmd := h.coord.RequestPlan(requester, h.current)
			result := cmd().(PlanResult)

			if result.Stale() {
				t.Fatal("a result with no invalidation since its request was reported stale")
			}
			if ev := result.Event; id == 0 || ev.Request != id || ev.Summary != planned || ev.Err != nil {
				t.Fatalf("event = %+v, want the plan's summary under the nonzero ID %d RequestPlan returned", ev, id)
			}
			if len(svc.PlanCalls) != 1 {
				t.Fatalf("Service.Plan called %d times, want 1", len(svc.PlanCalls))
			}
			if got := svc.PlanCalls[0].Targets; !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("plan targets = %q, want %q", got, tt.want)
			}
			if _, err := os.Stat(artifact); artifact == "" || !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("temporary artifact %q: %v; want one supplied and removed", artifact, err)
			}
		})
	}
}

func TestRequestPlan_GivenPlanFailure_ShouldPublishTerraformsError(t *testing.T) {
	failure := errors.New("terraform plan: no configuration files")
	svc := &sdktest.MockService{}
	svc.PlanFn = func(context.Context, sdk.PlanOptions) (*sdk.PlanSummary, error) {
		return &sdk.PlanSummary{JSON: []byte("{")}, failure // the document of a plan that could not be read
	}
	h := newHarness(t, t.TempDir(), svc)

	_, cmd := h.coord.RequestPlan(requester, h.current)

	if ev := cmd().(PlanResult).Event; ev.Summary != nil || !errors.Is(ev.Err, failure) {
		t.Fatalf("event = %+v, want no summary and terraform's error as is", ev)
	}
}

func TestRequestPlan_GivenCancelOrInvalidationAfterRequest_ShouldCancelThePlanAndOnlyInvalidationMakesItStale(t *testing.T) {
	tests := []struct {
		name      string
		end       func(*harness)
		wantStale bool
	}{
		{name: "cancel", end: func(h *harness) { h.coord.Cancel(requester) }},
		{name: "a second request", end: func(h *harness) { h.coord.RequestPlan(requester, &sdk.Context{}) }},
		{name: "invalidation", end: func(h *harness) { h.review.Invalidate() }, wantStale: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &sdktest.MockService{}
			h := newHarness(t, t.TempDir(), svc)
			_, cmd := h.coord.RequestPlan(requester, h.current)

			tt.end(h)
			result := cmd().(PlanResult)

			if !errors.Is(result.Event.Err, context.Canceled) || len(svc.PlanCalls) != 0 {
				t.Fatalf("err=%v Service.Plan=%d; want the plan cancelled before Terraform runs", result.Event.Err, len(svc.PlanCalls))
			}
			if stale := result.Stale(); stale != tt.wantStale {
				t.Fatalf("stale = %v, want %v", stale, tt.wantStale)
			}
		})
	}
}

func TestCancelPlans_GivenPlanAndAssessmentRequests_ShouldCancelOnlyThePlanRequest(t *testing.T) {
	svc := &sdktest.MockService{}
	h := newHarness(t, t.TempDir(), svc)
	_, plan := h.coord.RequestPlan("planner", h.current)
	_, assessment := h.coord.Request("assessor", h.current, nil)

	h.coord.CancelPlans()

	result := plan().(PlanResult)
	if !errors.Is(result.Event.Err, context.Canceled) || len(svc.PlanCalls) != 0 {
		t.Fatalf("err=%v Service.Plan=%d; want the plan request cancelled before Terraform runs", result.Event.Err, len(svc.PlanCalls))
	}
	assessment()
	if len(svc.PlanCalls) != 1 {
		t.Fatalf("Service.Plan=%d; want the assessment request to keep planning", len(svc.PlanCalls))
	}
}

// sharedPlans holds every plan until release is closed or nobody wants it.
type sharedPlans struct {
	*harness
	started chan context.Context
	release chan struct{}
}

func newSharedPlans(t *testing.T) *sharedPlans {
	t.Helper()
	s := &sharedPlans{started: make(chan context.Context, 8), release: make(chan struct{})}
	s.harness = newHarness(t, t.TempDir(), &sdktest.MockService{
		PlanFn: func(ctx context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			s.started <- ctx
			select {
			case <-s.release:
				return &sdk.PlanSummary{ToCreate: 1}, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
	})
	return s
}

// ask requests a plan for view and returns what its Cmd ends with.
func (s *sharedPlans) ask(view string) <-chan sdk.PlanFetchedEvent {
	_, cmd := s.coord.RequestPlan(view, s.current)
	result := make(chan sdk.PlanFetchedEvent, 1)
	go func() { result <- cmd().(PlanResult).Event }()
	return result
}

func (s *sharedPlans) join(t *testing.T, view string) <-chan sdk.PlanFetchedEvent {
	t.Helper()
	waiting := func() int {
		s.coord.shared.mu.Lock()
		defer s.coord.shared.mu.Unlock()
		return len(s.coord.shared.run.waiting)
	}
	before := waiting()
	result := s.ask(view)
	for deadline := time.Now().Add(2 * time.Second); waiting() == before; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%s did not join the running plan", view)
		}
	}
	return result
}

func TestRequestPlan_GivenAPlanThatRunsForAnotherView_ShouldShareIt(t *testing.T) {
	s := newSharedPlans(t)
	first := s.ask("risk")
	<-s.started
	second := s.join(t, "phantom")

	s.coord.Cancel("risk")
	close(s.release)

	if got := <-first; !errors.Is(got.Err, context.Canceled) {
		t.Errorf("the view that left got %+v", got)
	}
	if got := <-second; got.Err != nil || got.Summary.ToCreate != 1 {
		t.Errorf("the view that stayed got %+v, want the plan", got)
	}
	if len(s.started) != 0 {
		t.Error("terraform planned twice")
	}
}

func TestRequestPlan_GivenAPlanThatNobodyWaitsFor_ShouldStopItAndStartItsOwn(t *testing.T) {
	for name, end := range map[string]func(*sharedPlans){
		"its last view gave it up": func(s *sharedPlans) { s.coord.Cancel("risk") },
		"an invalidation":          func(s *sharedPlans) { s.review.Invalidate() },
		"another directory":        func(s *sharedPlans) { s.current = s.contextFor("next", "default") },
	} {
		t.Run(name, func(t *testing.T) {
			s := newSharedPlans(t)
			first := s.ask("risk")
			running := <-s.started

			end(s)
			second := s.ask("phantom")
			own := <-s.started

			if name != "another directory" {
				<-running.Done()
				<-first
			}
			close(s.release)
			if got := <-second; got.Err != nil || own.Err() != nil && got.Summary == nil {
				t.Errorf("the next view got %+v, want its own plan", got)
			}
		})
	}
}

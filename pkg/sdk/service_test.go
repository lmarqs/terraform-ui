package sdk

import "testing"

func TestSkipCache(t *testing.T) {
	opt := SkipCache()
	var cfg stateListConfig
	opt(&cfg)
	if !cfg.skipCache {
		t.Error("SkipCache() should set skipCache to true")
	}
}

func TestApplyStateListOptions_NoOpts(t *testing.T) {
	cfg := ApplyStateListOptions(nil)
	if cfg.ShouldSkipCache() {
		t.Error("empty opts should not skip cache")
	}
}

func TestApplyStateListOptions_WithSkipCache(t *testing.T) {
	cfg := ApplyStateListOptions([]StateListOption{SkipCache()})
	if !cfg.ShouldSkipCache() {
		t.Error("SkipCache option should make ShouldSkipCache() true")
	}
}

type applyService struct{ Service }

type refusingApplyService struct{ Service }

func (refusingApplyService) ApplyRefusal() string { return "no plan file" }

type loadedPlanService struct {
	Service
	loaded bool
}

func (s loadedPlanService) HoldsLoadedPlan() bool { return s.loaded }

func TestHoldsLoadedPlan(t *testing.T) {
	for _, tc := range []struct {
		name string
		svc  Service
		want bool
	}{
		{"without the interface", applyService{}, false},
		{"without a loaded plan", loadedPlanService{}, false},
		{"with a loaded plan", loadedPlanService{loaded: true}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := HoldsLoadedPlan(tc.svc); got != tc.want {
				t.Errorf("HoldsLoadedPlan() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestApplyRefusal(t *testing.T) {
	tests := []struct {
		name string
		svc  Service
		want string
	}{
		{"without the interface", applyService{}, ""},
		{"with a reason", refusingApplyService{}, "no plan file"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ApplyRefusal(tc.svc); got != tc.want {
				t.Errorf("ApplyRefusal() = %q, want %q", got, tc.want)
			}
		})
	}
}

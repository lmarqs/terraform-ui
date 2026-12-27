package sdktest

import "testing"

func TestNewDeps_GivenInvalidatePlan_ShouldAnswerCurrentOnlyForLaterRuns(t *testing.T) {
	h := NewDeps(&MockService{})
	before, _ := h.Deps.RequestAssessment(nil)
	if !h.Deps.PlanCurrent(before) {
		t.Fatal("PlanCurrent = false before InvalidatePlan, want true")
	}

	h.InvalidatePlan()
	after, _ := h.Deps.RequestAssessment(nil)

	if h.Deps.PlanCurrent(before) {
		t.Error("PlanCurrent = true for a run before InvalidatePlan, want false")
	}
	if !h.Deps.PlanCurrent(after) {
		t.Error("PlanCurrent = false for a run after InvalidatePlan, want true")
	}
}

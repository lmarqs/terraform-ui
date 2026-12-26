package sdk

import "testing"

func TestPlanChange_Note_GivenEffects_ShouldDescribeThem(t *testing.T) {
	tests := []struct {
		name   string
		change PlanChange
		want   string
	}{
		{"nothing", PlanChange{Action: ActionUpdate}, ""},
		{"forget", PlanChange{Action: ActionForget}, "will no longer be managed by Terraform"},
		{"move", PlanChange{Action: ActionMove, PreviousAddress: "a.old"}, "moved from a.old"},
		{"import", PlanChange{Action: ActionImport, ImportID: "abc-123"}, "imported from abc-123"},
		{"update that moves and imports", PlanChange{Action: ActionUpdate, PreviousAddress: "a.old", ImportID: "abc-123"}, "moved from a.old, imported from abc-123"},
		{"forget that moves", PlanChange{Action: ActionForget, PreviousAddress: "a.old"}, "will no longer be managed by Terraform, moved from a.old"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.change.Note(); got != tt.want {
				t.Errorf("Note() = %q, want %q", got, tt.want)
			}
		})
	}
}

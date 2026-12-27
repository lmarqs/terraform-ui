package sdk

import "testing"

func TestActionFromStrings_GivenTerraformActions_ShouldMapToAction(t *testing.T) {
	tests := []struct {
		name    string
		actions []string
		want    Action
	}{
		{"create", []string{"create"}, ActionCreate},
		{"read", []string{"read"}, ActionRead},
		{"update", []string{"update"}, ActionUpdate},
		{"delete", []string{"delete"}, ActionDelete},
		{"no-op", []string{"no-op"}, ActionNoOp},
		{"delete before create", []string{"delete", "create"}, ActionDeleteThenCreate},
		{"create before destroy", []string{"create", "delete"}, ActionCreateThenDelete},
		{"forget", []string{"forget"}, ActionForget},
		{"unrecognized action", []string{"remove"}, ActionNoOp},
		{"unrecognized pair", []string{"create", "update"}, ActionNoOp},
		{"empty", nil, ActionNoOp},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ActionFromStrings(tt.actions); got != tt.want {
				t.Errorf("ActionFromStrings(%v) = %q, want %q", tt.actions, got, tt.want)
			}
		})
	}
}

package sdk

import "testing"

func TestActionSymbol_WhenCalled_ShouldReturnStyledSymbol(t *testing.T) {
	tests := []struct {
		name   string
		action Action
		want   string
	}{
		{"ShouldReturnPlusForCreate", ActionCreate, "+"},
		{"ShouldReturnTildeForUpdate", ActionUpdate, "~"},
		{"ShouldReturnMinusForDelete", ActionDelete, "-"},
		{"ShouldReturnReplaceSymForDeleteThenCreate", ActionDeleteThenCreate, "-/+"},
		{"ShouldReturnReplaceSymForCreateThenDelete", ActionCreateThenDelete, "+/-"},
		{"ShouldReturnArrowForRead", ActionRead, "<="},
		{"ShouldReturnDotForForget", ActionForget, "."},
		{"ShouldReturnTildeDotForMove", ActionMove, "~."},
		{"ShouldReturnPlusDotForImport", ActionImport, "+."},
		{"ShouldReturnSpaceForNoOp", ActionNoOp, " "},
		{"ShouldReturnSpaceForUnknown", Action("unknown"), " "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ActionSymbol(tt.action)
			if got == "" {
				t.Fatal("ActionSymbol returned empty string")
			}
			if !contains(got, tt.want) {
				t.Errorf("ActionSymbol(%q) = %q, want to contain %q", tt.action, got, tt.want)
			}
		})
	}
}

func TestRiskBadge_WhenCalled_ShouldReturnStyledBadge(t *testing.T) {
	tests := []struct {
		name string
		risk RiskLevel
		want string
	}{
		{"ShouldReturnLowBadge", RiskLow, "[low]"},
		{"ShouldReturnMediumBadge", RiskMedium, "[medium]"},
		{"ShouldReturnHighBadge", RiskHigh, "[HIGH]"},
		{"ShouldReturnCriticalBadge", RiskCritical, "[CRITICAL]"},
		{"ShouldReturnEmptyForNone", RiskNone, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := RiskBadge(tt.risk)
			if tt.want == "" {
				if got != "" {
					t.Errorf("RiskBadge(%d) = %q, want empty", tt.risk, got)
				}
				return
			}
			if !contains(got, tt.want) {
				t.Errorf("RiskBadge(%d) = %q, want to contain %q", tt.risk, got, tt.want)
			}
		})
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 || indexOfSubstring(s, substr) >= 0)
}

func indexOfSubstring(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}

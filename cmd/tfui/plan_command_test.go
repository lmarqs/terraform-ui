package main

import (
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	tfuiplan "github.com/lmarqs/terraform-ui/plugins/plan"
	"github.com/spf13/cobra"
)

// TestBuildPlanCommand_WhenTargetCarriesQuotesAndCommas_ShouldBindVerbatim
// pins the flag binding to StringArrayVar: terraform addresses are not CSV
// records, so an indexed address must reach the plugin exactly as typed
// (lmarqs/terraform-ui#59).
func TestBuildPlanCommand_WhenTargetCarriesQuotesAndCommas_ShouldBindVerbatim(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{
			name: "indexed address with a space",
			args: []string{`--target=module.a["x y"]`},
			want: []string{`module.a["x y"]`},
		},
		{
			name: "index key containing a comma stays one address",
			args: []string{`--target=module.a["x,y"]`},
			want: []string{`module.a["x,y"]`},
		},
		{
			name: "repeated flags accumulate in order",
			args: []string{"--target=aws_instance.web", "--target=module.db"},
			want: []string{"aws_instance.web", "module.db"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			session := &Session{cfg: config.Config{}}
			var captured tfuiplan.Input
			c := buildPlanCommand(session)
			c.RunE = func(_ *cobra.Command, _ []string) error {
				captured = tfuiplan.Input{Targets: mustStringArray(c, "target")}
				return nil
			}

			c.SetArgs(tt.args)
			if err := c.Execute(); err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			assertStrings(t, "Input.Targets", captured.Targets, tt.want)
		})
	}
}

func assertStrings(t *testing.T, label string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s = %q, want %q", label, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s = %q, want %q", label, got, want)
		}
	}
}

func TestPlanCommand_GivenRefreshFalse_ShouldTellItFromNotGiven(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want sdk.RefreshMode
	}{
		{nil, sdk.RefreshDefault},
		{[]string{"--refresh=false"}, sdk.RefreshDisabled},
		{[]string{"--refresh=true"}, sdk.RefreshEnabled},
		{[]string{"--refresh"}, sdk.RefreshEnabled},
		{[]string{"--refresh-only"}, sdk.RefreshOnly},
		{[]string{"--refresh-only=false"}, sdk.RefreshDefault},
		{[]string{"--refresh-only=false", "--refresh=false"}, sdk.RefreshDisabled},
		{[]string{"--refresh=true", "--refresh-only"}, sdk.RefreshOnly},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			var refresh, refreshOnly bool
			c := &cobra.Command{Use: "x", RunE: func(*cobra.Command, []string) error { return nil }}
			bindRefreshFlags(c, &refresh, &refreshOnly)
			c.SetArgs(tc.args)
			if err := c.Execute(); err != nil {
				t.Fatal(err)
			}

			got, err := refreshModeFrom(c, refresh, refreshOnly)

			if err != nil || got != tc.want {
				t.Errorf("refreshModeFrom() = %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}

func TestPlanCommand_GivenAReplaceWithQuotesAndCommas_ShouldBindVerbatim(t *testing.T) {
	c := buildPlanCommand(&Session{})
	if err := c.ParseFlags([]string{`--replace=module.a["x,y"].b.c`, "--replace=d.e"}); err != nil {
		t.Fatal(err)
	}

	assertStrings(t, "--replace", mustStringArray(c, "replace"), []string{`module.a["x,y"].b.c`, "d.e"})
}

func TestApplyCommand_ShouldTakeNoModeFlags(t *testing.T) {
	c := buildApplyCommand(&Session{})
	for _, name := range []string{"destroy", "refresh-only", "refresh", "replace"} {
		if c.Flags().Lookup(name) != nil {
			t.Errorf("tfui apply has --%s", name)
		}
	}
}

package main

import (
	"io"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/spf13/cobra"
)

func TestVariableFlags_ShouldSplitAtTheFirstEquals(t *testing.T) {
	for _, tc := range []struct {
		typed   string
		want    map[string]string
		wantErr string
	}{
		{typed: "x=a=b", want: map[string]string{"x": "a=b"}},
		{typed: `x=["a"]`, want: map[string]string{"x": `["a"]`}},
		{typed: "x=a,b", want: map[string]string{"x": "a,b"}},
		{typed: "x=", want: map[string]string{"x": ""}},
		{typed: "x", wantErr: `-var "x" must be name=value`},
		{typed: "=s3cr3t", wantErr: `-var "" must be name=value`},
		{typed: "", wantErr: `-var "" must be name=value`},
	} {
		t.Run(tc.typed, func(t *testing.T) {
			var variables variableFlags
			c := &cobra.Command{Use: "x", RunE: func(*cobra.Command, []string) error { return nil }}
			bindVariableFlags(c, &variables)
			c.SetArgs([]string{"--var", tc.typed})
			if err := c.Execute(); err != nil {
				t.Fatal(err)
			}

			var flags config.CommandFlags
			err := variables.addTo(&flags)

			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Errorf("addTo() error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(flags.Vars, tc.want) {
				t.Errorf("addTo() = %v, error %v; want %v", flags.Vars, err, tc.want)
			}
		})
	}
}

func TestVariableFlags_WhenParsed_ShouldReachTheConfig(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want config.CommandFlags
	}{
		{name: "none"},
		{
			name: "all, the last value of a name winning",
			args: []string{"--var=a=1", "--var", "b=2", "--var=a=3", "--var-file=x,y.tfvars", "--var-file", "../z.tfvars", "--parallelism=9"},
			want: config.CommandFlags{VarFiles: []string{"x,y.tfvars", "../z.tfvars"}, Vars: map[string]string{"a": "3", "b": "2"}, Parallelism: 9},
		},
	} {
		for verb, build := range map[string]func(*Session) *cobra.Command{"plan": buildPlanCommand, "apply": buildApplyCommand} {
			t.Run(verb+": "+tc.name, func(t *testing.T) {
				// The missing tape ends the run before it starts terraform.
				tape := filepath.Join(t.TempDir(), "missing.tape")
				session := &Session{cfg: config.Config{Dir: t.TempDir()}, macro: MacroSpec{TapeURI: tape}}
				c := build(session)
				c.SetArgs(tc.args)
				c.SilenceErrors, c.SilenceUsage = true, true
				if err := c.Execute(); err == nil || !strings.Contains(err.Error(), "missing.tape") {
					t.Fatalf("Execute() error = %v, want the missing tape", err)
				}
				if got := session.cfg.CommandFlags; !reflect.DeepEqual(got, tc.want) {
					t.Errorf("CommandFlags = %+v, want %+v", got, tc.want)
				}
			})
		}
	}
}

func TestPlanApplyCommands_GivenAVarWithoutAValue_ShouldFail(t *testing.T) {
	for verb, build := range map[string]func(*Session) *cobra.Command{"plan": buildPlanCommand, "apply": buildApplyCommand} {
		t.Run(verb, func(t *testing.T) {
			c := build(&Session{cfg: config.Config{Dir: t.TempDir()}})
			c.SetArgs([]string{"--var", "x"})
			c.SetOut(io.Discard)
			c.SetErr(io.Discard)
			if err := c.Execute(); err == nil || err.Error() != `-var "x" must be name=value` {
				t.Errorf("Execute() error = %v", err)
			}
		})
	}
}

func TestNormalizeArgs_GivenVariableFlagsWithOneDash_ShouldKeepTheirValues(t *testing.T) {
	got := normalizeArgs([]string{"plan", "-var", "x=a=b", "-var=y=-z", "-var-file", "p.tfvars", "-parallelism=2"})

	want := []string{"plan", "--var", "x=a=b", "--var=y=-z", "--var-file", "p.tfvars", "--parallelism=2"}
	if !slices.Equal(got, want) {
		t.Errorf("normalizeArgs() = %q, want %q", got, want)
	}
}

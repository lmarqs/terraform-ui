package main

import (
	"bytes"
	"slices"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/spf13/cobra"
)

func TestRootTarget_ShouldBeATypedFlagOfTheSession(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want sdk.TypedFlags
	}{
		{name: "no target", want: nil},
		{name: "single dash with a space", args: []string{"-target", "aws_instance.web"}, want: sdk.TypedFlags{"-target=aws_instance.web"}},
		{name: "a module", args: []string{"-target", `module.app["blue"]`}, want: sdk.TypedFlags{`-target=module.app["blue"]`}},
		{
			name: "repeated, with equals, taken verbatim",
			args: []string{"-target=aws_instance.web", "--target", `module.a["x,y"].aws_s3_bucket.old`, "-dry-run"},
			want: sdk.TypedFlags{"-target=aws_instance.web", `-target=module.a["x,y"].aws_s3_bucket.old`},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, session, _ := buildRoot()
			session.effects = Effects{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}
			root.RunE = func(*cobra.Command, []string) error { return nil }
			root.SetArgs(normalizeArgs(append([]string{"--project", t.TempDir()}, tc.args...)))
			if err := root.Execute(); err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if got := session.cfg.CommandFlags; !slices.Equal(got, tc.want) {
				t.Errorf("CommandFlags = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRootTarget_GivenPlanAndApply_ShouldStayLocalToEachCommand(t *testing.T) {
	root, session, _ := buildRoot()
	plan := buildPlanCommand(session)
	root.AddCommand(plan)
	if root.LocalNonPersistentFlags().Lookup("target") == nil {
		t.Error("target must be a local flag of the root command")
	}
	if root.PersistentFlags().Lookup("target") != nil {
		t.Error("root must not carry a persistent target flag")
	}
	if plan.InheritedFlags().Lookup("target") != nil {
		t.Error("plan must keep its own target flag, not inherit root's")
	}
}

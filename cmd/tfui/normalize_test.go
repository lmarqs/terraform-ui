package main

import (
	"slices"
	"strings"
	"testing"
)

func TestNormalizeArgs_ShouldGiveLongFlagsTheirSecondDash(t *testing.T) {
	for name, tc := range map[string]struct{ args, want []string }{
		"nothing":                     {nil, nil},
		"no flags":                    {[]string{"tfui", "state", "mv", "a.b", "c.d"}, []string{"tfui", "state", "mv", "a.b", "c.d"}},
		"value after =":               {[]string{"tfui", "plan", "-target=a.b"}, []string{"tfui", "plan", "--target=a.b"}},
		"value after a space":         {[]string{"tfui", "plan", "-target", "a.b"}, []string{"tfui", "plan", "--target", "a.b"}},
		"flag of tfui's own":          {[]string{"tfui", "-chdir=/tmp/x", "plan"}, []string{"tfui", "--chdir=/tmp/x", "plan"}},
		"flag repeated":               {[]string{"tfui", "plan", "-var=a=1", "-var", "b=2"}, []string{"tfui", "plan", "--var=a=1", "--var", "b=2"}},
		"value of any text":           {[]string{"tfui", "plan", `-var=tags={"env":"a b"}`}, []string{"tfui", "plan", `--var=tags={"env":"a b"}`}},
		"value like a flag, =":        {[]string{"tfui", "plan", "-var=-x"}, []string{"tfui", "plan", "--var=-x"}},
		"value like a flag, space":    {[]string{"tfui", "plan", "-var", "-something"}, []string{"tfui", "plan", "--var", "-something"}},
		"switch before a flag":        {[]string{"tfui", "plan", "-destroy", "-target=a.b"}, []string{"tfui", "plan", "--destroy", "--target=a.b"}},
		"lock before a flag":          {[]string{"tfui", "plan", "-lock", "-json"}, []string{"tfui", "plan", "--lock", "--json"}},
		"backend before a switch":     {[]string{"tfui", "init", "-backend", "-upgrade"}, []string{"tfui", "init", "--backend", "--upgrade"}},
		"refresh-only before a flag":  {[]string{"tfui", "plan", "-refresh-only", "-target=a.b"}, []string{"tfui", "plan", "--refresh-only", "--target=a.b"}},
		"compact-warnings, then -var": {[]string{"tfui", "plan", "-compact-warnings", "-var=x=y"}, []string{"tfui", "plan", "--compact-warnings", "--var=x=y"}},
		"switch before an argument":   {[]string{"tfui", "plan", "-destroy", "somedir"}, []string{"tfui", "plan", "--destroy", "somedir"}},
		"switch with a value":         {[]string{"tfui", "init", "-backend=false"}, []string{"tfui", "init", "--backend=false"}},
		"two dashes":                  {[]string{"tfui", "plan", "--var", "a=1", "--destroy"}, []string{"tfui", "plan", "--var", "a=1", "--destroy"}},
		"two dashes, value like a flag": {
			[]string{"tfui", "plan", "--var-file", "-example.tfvars", "--chdir", "-dir", "-lock"},
			[]string{"tfui", "plan", "--var-file", "-example.tfvars", "--chdir", "-dir", "--lock"},
		},
		"after --":                     {[]string{"tfui", "plan", "-destroy", "--", "-unknown", "-target=a.b"}, []string{"tfui", "plan", "--destroy", "--", "-unknown", "-target=a.b"}},
		"- for standard input":         {[]string{"tfui", "--plan", "-", "-target=a.b"}, []string{"tfui", "--plan", "-", "--target=a.b"}},
		"flag that tfui does not know": {[]string{"tfui", "plan", "-foo", "-bar=baz"}, []string{"tfui", "plan", "--foo", "--bar=baz"}},
		"one letter":                   {[]string{"tfui", "-v"}, []string{"tfui", "-v"}},
	} {
		t.Run(name, func(t *testing.T) {
			args := slices.Clone(tc.args)

			got := normalizeArgs(args)

			if !slices.Equal(got, tc.want) {
				t.Errorf("normalizeArgs(%q) = %q, want %q", tc.args, got, tc.want)
			}
			if !slices.Equal(args, tc.args) {
				t.Errorf("normalizeArgs changed its input to %q", args)
			}
		})
	}
}

func TestCommandLine_ShouldLeaveWhatFollowsAStateVerbToTerraform(t *testing.T) {
	for args, want := range map[string]struct{ args, extra string }{
		"-chdir d state rm -dry-run -lock-timeout 5s a -record r": {"state --chdir d --record r -- rm -dry-run -lock-timeout 5s a", ""},
		"-project state state show -id=x a":                       {"state --project state -- show -id=x a", ""},
		"state -ci=true pull --macro=t":                           {"state --ci=true --macro=t -- pull", ""},
		"state rm -state=f a -ci":                                 {"state --ci -- rm -state=f a", ""},
		"state rm --state f a":                                    {"state -- rm --state f a", ""},
		"-state g state -state=h rm -state f a":                   {"state --state g --state=h -- rm -state f a", ""},
		"state rm -- -ci":                                         {"state -- rm -- -ci", ""},
		"state rm -dry-run a -macro":                              {"state --macro", ""},
		"state rm a -record -- b":                                 {"state --record", ""},
		"state -ci":                                               {"state --ci", ""},
		"state -foo rm a":                                         {"state --foo rm a", ""},
		"state -- rm":                                             {"state", "rm"},
		"state taint -state f a -ci":                              {"state --ci -- taint -state f a", ""},
		"-dry-run state rm a":                                     {"--dry-run state rm a", ""},
		"output -raw state rm":                                    {"output --raw state rm", ""},
		"plan -ci -- -compact-warnings":                           {"plan --ci", "-compact-warnings"},
	} {
		t.Run(args, func(t *testing.T) {
			root, _, _ := buildRoot()

			got, extra := commandLine(root, strings.Fields(args))

			if strings.Join(got, " ") != want.args || strings.Join(extra, " ") != want.extra {
				t.Errorf("commandLine() = %q, %q, want %q, %q", got, extra, want.args, want.extra)
			}
		})
	}
}

func TestNormalizeArgs_GivenTerraformFlagsWithOneDash_ShouldKeepTheirValues(t *testing.T) {
	got := normalizeArgs([]string{"plan", "-var", "x=a=b", "-var=y=-z", "-var-file", "p.tfvars", "-parallelism=2", "-state-out", "-x"})

	want := []string{"plan", "--var", "x=a=b", "--var=y=-z", "--var-file", "p.tfvars", "--parallelism=2", "--state-out", "-x"}
	if !slices.Equal(got, want) {
		t.Errorf("normalizeArgs() = %q, want %q", got, want)
	}
}

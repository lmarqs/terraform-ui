//go:build linux

package main

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// typedFlags are flags of both plan and apply, with values that only terraform can judge.
var typedFlags = []string{
	"-var", "size=a=b", "-var-file", "x,y.tfvars", "-var=size=", `-target=module.a["x,y"].b.c`, "-replace", "d.e", "-lock=false",
	"-refresh=maybe", "-lock-timeout=nonsense", "-parallelism=0", "-lock", "--compact-warnings", "-var=novalue",
}

const typedText = `-var=size=a=b -var-file=x,y.tfvars -var=size= -target=module.a["x,y"].b.c -replace=d.e -lock=false ` +
	`-refresh=maybe -lock-timeout=nonsense -parallelism=0 -lock=true -compact-warnings=true -var=novalue`

const tempPlanFile = `-out=\S+/plan\.tfplan`

// newTypedFlagsProject has a value in tfui.hcl for every setting that plan and apply take.
func newTypedFlagsProject(t *testing.T) seededApply {
	t.Helper()
	return newWorkspaceProject(t, "member \"m\" {}\ndefaults {\n  parallelism = 3\n  lock = true\n  lock_timeout = \"1s\"\n  var_file \"base.tfvars\" {}\n}\n",
		map[string]string{"m": "var \"size\" {\n  value = \"small\"\n}\n"}, nil)
}

const fileText = "-var-file=base.tfvars -var size=small -parallelism=3 -lock=true -lock-timeout=1s"

// assertRan checks the only call of verb against want, a pattern for its arguments.
func assertRan(t *testing.T, s seededApply, verb, want string) {
	t.Helper()
	ran := callsOf(t, s, verb)
	if len(ran) != 1 {
		t.Fatalf("ran %q, want one %s", ran, verb)
	}
	got := strings.TrimPrefix(ran[0], filepath.Join(s.dir, "m")+" ")
	if !regexp.MustCompile("^" + want + "$").MatchString(got) {
		t.Errorf("terraform ran\n%s\nwant\n%s", got, want)
	}
}

func TestTypedFlags_ShouldReachTerraformAsTypedAfterTheSettings(t *testing.T) {
	flags, file := regexp.QuoteMeta(typedText), regexp.QuoteMeta(fileText)
	for _, tc := range []struct {
		args       []string
		verb, want string
	}{
		{[]string{"plan"}, "plan", file + " " + tempPlanFile + " " + flags},
		{[]string{"plan", "-out=x.tfplan"}, "plan", file + " -out=x.tfplan " + flags},
		{[]string{"apply", "-auto-approve"}, "apply", file + " -auto-approve=true " + flags},
		{[]string{"apply", "-auto-approve=true|false"}, "apply", file + ` -auto-approve=true\|false ` + flags},
		{[]string{"plan", "--var-file", "-example.tfvars"}, "plan", file + " " + tempPlanFile + " -var-file=-example.tfvars " + flags},
		{[]string{"apply", "-auto-approve=maybe", "-backup=-"}, "apply", file + " -auto-approve=maybe -backup=- " + flags},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			s := newTypedFlagsProject(t)

			_, message, _, _ := runRoot(t, s, false, slices.Concat(tc.args, typedFlags, []string{"-ci", "-chdir", "m", "--", "-new", "x"})...)

			assertRan(t, s, tc.verb, tc.verb+" -no-color -input=false "+tc.want+" -new x")
			if strings.Contains(message, "warning:") {
				t.Errorf("stderr = %q, want no warning", message)
			}
		})
	}
}

func TestApplyCommand_GivenTypedFlagsAndAReview_ShouldGiveEachCommandItsOwn(t *testing.T) {
	s := newTypedFlagsProject(t)
	r := startTUI(t, s, "apply", "-chdir", "m", "-target=a.b", "-var", "size=big", "-backup=b", "-auto-approve=false", "-lock=false", "--", "-new")
	waitFor(t, r.screen, "aws_instance.web")
	r.press("a", "sure")
	r.press("y", "Apply complete")
	r.quit()

	assertRan(t, s, "plan", "plan -no-color -input=false "+fileText+" "+tempPlanFile+" -target=a.b -var=size=big -lock=false -new")
	assertRan(t, s, "apply", "apply -no-color -input=false "+fileText+` -var=size=big -backup=b -auto-approve=false -lock=false \S+/plan\.tfplan`)
}

func TestExtraArgs_GivenAnotherCommand_ShouldWarnAndNotReachTerraform(t *testing.T) {
	s := newTypedFlagsProject(t)

	_, message, _, _ := runRoot(t, s, false, "risk", "-ci", "-chdir", "m", "--", "-new")

	assertRan(t, s, "plan", "plan -no-color -input=false "+fileText+` -out=\S+`)
	if want := "warning: ignoring arguments after --: -new; only a -macro or -dry-run run records them\n"; strings.Count(message, want) != 1 {
		t.Errorf("stderr = %q, want one %q", message, want)
	}
}

func TestExtraArgs_GivenNoCommand_ShouldReachItsPlans(t *testing.T) {
	s := newTypedFlagsProject(t)
	r := startTUI(t, s, "-chdir", "m", "--", "-new")
	waitFor(t, r.screen, "Press a key")
	r.press("p", "aws_instance.web")
	r.quit()

	assertRan(t, s, "plan", "plan -no-color -input=false "+fileText+" "+tempPlanFile+" -new")
}

func TestPlanApplyCommands_GivenAFlagThatTfuiDoesNotHave_ShouldReportItWithoutTerraform(t *testing.T) {
	for _, args := range []string{
		"plan -destroy", "plan -refresh-only", "plan -detailed-exitcode", "plan -no-color", "plan -input=false", "plan -auto-approve",
		"apply -auto-approve -destroy", "apply -auto-approve -refresh-only", "apply -auto-approve -out=x",
	} {
		t.Run(args, func(t *testing.T) {
			s := newTypedFlagsProject(t)

			code, message, _, _ := runRoot(t, s, false, append(strings.Fields(args), "-ci", "-chdir", "m")...)

			if code != 1 || !strings.Contains(message, "unknown flag: --") || s.calls(t) != "" {
				t.Errorf("exit %d message %q, terraform ran %q; want an unknown flag and no terraform", code, message, s.calls(t))
			}
		})
	}
}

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
	"-refresh=maybe", "-destroy", "-refresh-only=false", "-lock-timeout=nonsense", "-parallelism=0", "-lock", "--compact-warnings", "-var=novalue",
}

const typedText = `-var=size=a=b -var-file=x,y.tfvars -var=size= -target=module.a["x,y"].b.c -replace=d.e -lock=false ` +
	`-refresh=maybe -destroy=true -refresh-only=false -lock-timeout=nonsense -parallelism=0 -lock=true -compact-warnings=true -var=novalue`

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
	r := startTUI(t, s, "apply", "-chdir", "m", "-target=a.b", "-destroy", "-var", "size=big", "-backup=b", "-auto-approve=false", "-lock=false", "--", "-new")
	waitFor(t, r.screen, "[targeted] [destroy]")
	r.press("a", "sure")
	waitFor(t, r.screen, "[targeted] [destroy]")
	r.press("y", "Apply complete")
	r.quit()

	assertRan(t, s, "plan", "plan -no-color -input=false "+fileText+" "+tempPlanFile+" -target=a.b -destroy=true -var=size=big -lock=false -new")
	assertRan(t, s, "apply", "apply -no-color -input=false "+fileText+` -var=size=big -backup=b -auto-approve=false -lock=false \S+/plan\.tfplan`)
}

// otherCommands are the commands beside plan and apply that pass their flags on, each with
// what terraform gets for them.
var otherCommands = []struct{ args, verb, want string }{
	{"import -var size=big -ignore-remote-version -lock=false a.b id -- -new", "import",
		"-var-file=base.tfvars -var size=small " + lockText + " -var=size=big -ignore-remote-version=true -lock=false -new a.b id"},
	{"taint -allow-missing -lock=maybe -state-out x a.b -- -new x", "taint", lockText + " -allow-missing=true -lock=maybe -state-out=x -new x a.b"},
	{"untaint -backup=- -allow-missing a.b -- -new", "untaint", lockText + " -backup=- -allow-missing=true -new a.b"},
	{"import -state=f a.b id", "import", "-var-file=base.tfvars -var size=small " + lockText + " -state=f a.b id"},
	{"taint -state f a.b", "taint", lockText + " -state=f a.b"},
	{"untaint --state=f a.b", "untaint", lockText + " -state=f a.b"},
	{"workspace new -state f qa", "workspace new", lockText + " -state=f qa"},
	{"state taint a.b -- -new", "taint", lockText + " -new a.b"},
	{"validate -json -no-tests -test-directory t -- -new", "validate", "-json -no-tests=true -test-directory=t -new"},
	{"output -json -- -new", "output", "-json -new"},
	{"output -json -- url", "output", "-json url"},
	{"output -raw url -- -new", "output", "-raw=true url -new"},
	{"workspace show -- -new", "workspace show", "-new"},
	{"workspace list -- -new", "workspace list", "-new"},
	{"workspace select -or-create qa -- -new", "workspace select", "-or-create=true -new qa"},
	{"workspace new -lock-timeout 9s qa -- -state=f", "workspace new", lockText + " -lock-timeout=9s -state=f qa"},
	{"workspace delete -force -lock=false qa -- -new", "workspace delete", lockText + " -force=true -lock=false -new qa"},
	{"init -upgrade=false -get -migrate-state -backend-config a=b -lock=false -- -new", "init",
		lockText + " -upgrade=false -get=true -migrate-state=true -backend-config=a=b -lock=false -new"},
	{"init -- -new", "init", lockText + " -new"},
	{"force-unlock -force id -- -new", "force-unlock", "-force=true -new id"},
}

const lockText = "-lock=true -lock-timeout=1s"

func TestOtherCommands_ShouldPassTheirFlagsAndTheArgumentsAfterTheDashesOn(t *testing.T) {
	for _, tc := range otherCommands {
		t.Run(tc.args, func(t *testing.T) {
			s := newTypedFlagsProject(t)

			_, message, _, _ := runRoot(t, s, false, append([]string{"-ci", "-chdir", "m"}, strings.Fields(tc.args)...)...)

			ran := callsOf(t, s, tc.verb)
			if len(ran) == 0 {
				t.Fatalf("terraform %s did not run: %s", tc.verb, message)
			}
			got := strings.NewReplacer(" -no-color", "", " -input=false", "").Replace(ran[len(ran)-1])
			if want := filepath.Join(s.dir, "m") + " " + tc.verb + " " + tc.want; got != want {
				t.Errorf("terraform ran\n%s\nwant\n%s", got, want)
			}
			if strings.Contains(message, "warning:") {
				t.Errorf("stderr = %q, want no warning", message)
			}
		})
		t.Run("recorded: "+tc.args, func(t *testing.T) {
			s := newTypedFlagsProject(t)

			code, message, stdout, _ := runRoot(t, s, false, append([]string{"-chdir", "m", "-macro", writeTempTape(t, "sleep 50ms\n")}, strings.Fields(tc.args)...)...)

			if want := tc.verb + " " + tc.want; code != 0 || !strings.Contains(stdout, want) {
				t.Errorf("exit %d stderr %q, recorded %q, want %q", code, message, stdout, want)
			}
		})
	}
}

func TestInit_GivenAnyOfItsFlagsOnATerminal_ShouldStartAtOnce(t *testing.T) {
	for _, args := range []string{"-upgrade=false", "-migrate-state", "-lock=true", "-- -new"} {
		t.Run(args, func(t *testing.T) {
			s := newTypedFlagsProject(t)
			r := startTUI(t, s, append([]string{"init", "-chdir", "m"}, strings.Fields(args)...)...)

			waitFor(t, r.screen, "Terraform initialized successfully")
			r.quit()
		})
	}
}

func TestForceUnlock_GivenForceTurnedOff_ShouldLetTerraformAsk(t *testing.T) {
	s := newSeededApply(t, sessionPlanJSON)
	answerForceUnlock(t, s, "3")

	code, message, stdout, _ := runRoot(t, s, false, "force-unlock", "-force=false", "id")

	if code != 3 || message != "" || stdout != "sure? " {
		t.Errorf("exit %d message %q stdout %q, want terraform's question and exit code", code, message, stdout)
	}
}

func TestExtraArgs_GivenRisk_ShouldReachItsPlan(t *testing.T) {
	s := newTypedFlagsProject(t)

	_, message, _, _ := runRoot(t, s, false, "risk", "-ci", "-chdir", "m", "--", "-new")

	assertRan(t, s, "plan", "plan -no-color -input=false "+fileText+` -out=\S+ -new`)
	if message != "" {
		t.Errorf("stderr = %q, want nothing", message)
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

func TestRootTarget_GivenAModule_ShouldReachThePlan(t *testing.T) {
	s := newTypedFlagsProject(t)
	r := startTUI(t, s, "-chdir", "m", "-target", "module.net")
	waitFor(t, r.screen, "Press a key")
	r.press("p", "[targeted]")
	r.quit()

	assertRan(t, s, "plan", "plan -no-color -input=false "+fileText+" "+tempPlanFile+" -target=module.net")
}

func TestPlanCommand_GivenDetailedExitcode_ShouldKeepItFromTerraform(t *testing.T) {
	for _, tc := range []struct {
		flags string
		code  int
	}{
		{"", 0},
		{"-detailed-exitcode", 2},
		{"-detailed-exitcode=true", 2},
		{"-detailed-exitcode=false", 0},
		{"-detailed-exitcode -plan plan.json", 2},
		{"-plan plan.json", 0},
	} {
		t.Run(tc.flags, func(t *testing.T) {
			s := newTypedFlagsProject(t)
			args := strings.Fields(strings.ReplaceAll(tc.flags, "plan.json", s.plan))

			code, message, _, _ := runRoot(t, s, false, slices.Concat([]string{"plan", "-ci", "-chdir", "m"}, args)...)

			if code != tc.code || message != "" {
				t.Errorf("exit %d message %q, want %d and none", code, message, tc.code)
			}
			if !strings.Contains(tc.flags, "-plan") {
				assertRan(t, s, "plan", "plan -no-color -input=false "+fileText+" "+tempPlanFile)
			}
		})
	}
	t.Run("recorded", func(t *testing.T) {
		s := newTypedFlagsProject(t)

		code, message, stdout, _ := runRoot(t, s, false, "plan", "-detailed-exitcode", "-chdir", "m", "-macro", writeTempTape(t, "wait ready\n"))

		if code != 0 || !strings.Contains(stdout, " plan ") || strings.Contains(stdout, "exitcode") {
			t.Errorf("exit %d message %q, recorded %q; want the plan without the flag", code, message, stdout)
		}
	})
}

func TestCommands_GivenAFlagThatTfuiDoesNotHave_ShouldReportItWithoutTerraform(t *testing.T) {
	for _, args := range []string{
		"apply -detailed-exitcode", "risk -detailed-exitcode", "plan -no-color", "plan -input=false", "plan -auto-approve",
		"init -no-color", "init -input=false", "import -input=false a.b id", "validate -no-color", "output -no-color",
		"workspace select -lock=false qa", "taint -force a.b",
		"apply -auto-approve -out=x",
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

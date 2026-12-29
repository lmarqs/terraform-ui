package exec

import (
	"context"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// everySetting has a value for each setting that differs from terraform's default.
var everySetting = sdk.TerraformSettings{
	VarFiles:    []string{"a.tfvars", "b.tfvars"},
	Vars:        map[string]string{"v": "x", "a": "y"},
	Parallelism: "3",
	Lock:        sdk.LockDisabled,
	LockTimeout: "7s",
	Typed:       sdk.TypedFlags{"-lock-timeout=8s"},
}

var (
	variableFlags = []string{"-var a=y", "-var v=x", "-var-file=a.tfvars", "-var-file=b.tfvars"}
	lockFlags     = []string{"-lock=false", "-lock-timeout=7s", "-lock-timeout=8s"}
	allFlags      = slices.Concat(lockFlags, []string{"-parallelism=3"}, variableFlags)
)

type serviceCall struct {
	command string                                   // the terraform command it runs, empty when it starts none
	run     func(context.Context, sdk.Service) error // nil only for the methods in startsNothing
	want    []string                                 // setting flags, sorted by name
}

// serviceCalls has a row for every method of sdk.Service.
var serviceCalls = map[string]serviceCall{
	"Plan": {"plan", func(ctx context.Context, s sdk.Service) error {
		_, err := s.Plan(ctx, sdk.PlanOptions{})
		return err
	}, allFlags},
	"PlanJSON": {"plan", func(ctx context.Context, s sdk.Service) error {
		_, _, err := s.PlanJSON(ctx, sdk.PlanOptions{})
		return err
	}, allFlags},
	"Apply":     {"apply", func(ctx context.Context, s sdk.Service) error { return s.Apply(ctx, sdk.ApplyOptions{}) }, allFlags},
	"Import":    {"import", func(ctx context.Context, s sdk.Service) error { return s.Import(ctx, "a.b", "id") }, slices.Concat(lockFlags, variableFlags)},
	"Console":   {"console", func(ctx context.Context, s sdk.Service) error { _, err := s.Console(ctx, "1"); return err }, variableFlags},
	"Init":      {"init", func(ctx context.Context, s sdk.Service) error { return s.Init(ctx, sdk.InitOptions{}) }, lockFlags},
	"Taint":     {"taint", func(ctx context.Context, s sdk.Service) error { return s.Taint(ctx, "a.b") }, lockFlags},
	"Untaint":   {"untaint", func(ctx context.Context, s sdk.Service) error { return s.Untaint(ctx, "a.b") }, lockFlags},
	"StateRm":   {"state rm", func(ctx context.Context, s sdk.Service) error { return s.StateRm(ctx, "a.b") }, lockFlags},
	"StateMove": {"state mv", func(ctx context.Context, s sdk.Service) error { return s.StateMove(ctx, "a.b", "a.c") }, lockFlags},
	"WorkspaceNew": {"workspace new", func(ctx context.Context, s sdk.Service) error {
		return s.WorkspaceNew(ctx, "dev")
	}, lockFlags},
	"WorkspaceDelete": {"workspace delete", func(ctx context.Context, s sdk.Service) error {
		return s.WorkspaceDelete(ctx, "dev", sdk.WorkspaceDeleteOptions{Force: true})
	}, lockFlags},
	"Workspace":       {"workspace show", func(ctx context.Context, s sdk.Service) error { _, err := s.Workspace(ctx); return err }, nil},
	"WorkspaceList":   {"workspace list", func(ctx context.Context, s sdk.Service) error { _, err := s.WorkspaceList(ctx); return err }, nil},
	"WorkspaceSelect": {"workspace select", func(ctx context.Context, s sdk.Service) error { return s.WorkspaceSelect(ctx, "dev") }, nil},
	"StateList":       {"show", func(ctx context.Context, s sdk.Service) error { _, err := s.StateList(ctx); return err }, nil},
	"Show": {"show", func(ctx context.Context, s sdk.Service) error {
		_, err := s.Show(ctx, sdk.InstanceKey{Address: "a.b"})
		return err
	}, nil},
	"Output":     {"output", func(ctx context.Context, s sdk.Service) error { _, err := s.Output(ctx); return err }, nil},
	"OutputJSON": {"output", func(ctx context.Context, s sdk.Service) error { _, err := s.OutputJSON(ctx); return err }, nil},
	"Passthrough": {"output", func(ctx context.Context, s sdk.Service) error {
		_, err := s.Passthrough(ctx, []string{"output"}, []string{"-raw", "url"}, false)
		return err
	}, nil},
	"Validate":     {"validate", func(ctx context.Context, s sdk.Service) error { _, err := s.Validate(ctx); return err }, nil},
	"ValidateJSON": {"validate", func(ctx context.Context, s sdk.Service) error { _, err := s.ValidateJSON(ctx); return err }, nil},
	"Version":      {"version", func(ctx context.Context, s sdk.Service) error { _, err := s.Version(ctx); return err }, nil},
	"VersionJSON":  {"version", func(ctx context.Context, s sdk.Service) error { _, err := s.VersionJSON(ctx); return err }, nil},
	"ForceUnlock": {"force-unlock", func(ctx context.Context, s sdk.Service) error {
		return s.ForceUnlock(ctx, "id", sdk.ForceUnlockOptions{Force: true})
	}, nil},
	"WithDir":      {},
	"WithSettings": {},
}

// startsNothing are the methods that only return another Service.
var startsNothing = []string{"WithDir", "WithSettings"}

// answeringTerraform returns a service whose terraform answers every command, and a
// function that returns the arguments of each call.
func answeringTerraform(t *testing.T) (*ExecService, func() []string) {
	t.Helper()
	svc, dir := newConsoleService(t, `echo "$*" >> "$(dirname "$0")/calls"
case "$1 $2" in
"version "*) echo '{"terraform_version":"1.14.0"}' ;;
"plan "*) exit 2 ;;
"show "*) echo '{"format_version":"1.2","resource_changes":[],"values":{"root_module":{"resources":[{"address":"a.b","mode":"managed","type":"a","name":"b","values":{}}]}}}' ;;
"workspace show") echo default ;;
"output "*|"validate "*) echo '{}' ;;
esac`)
	return svc, func() []string {
		return strings.Split(strings.TrimSpace(string(readFile(t, filepath.Join(dir, "calls")))), "\n")
	}
}

// settingFlagsOf returns the setting flags of a command, sorted by name.
func settingFlagsOf(args []string) []string {
	var flags []string
	for i, arg := range args {
		switch name, _, _ := strings.Cut(arg, "="); name {
		case "-var":
			flags = append(flags, arg+" "+args[i+1])
		case "-var-file", "-parallelism", "-lock", "-lock-timeout":
			flags = append(flags, arg)
		}
	}
	name := func(flag string) string {
		return strings.FieldsFunc(flag, func(r rune) bool { return r == '=' || r == ' ' })[0]
	}
	slices.SortStableFunc(flags, func(a, b string) int { return strings.Compare(name(a), name(b)) })
	return flags
}

func TestService_WithSettings_ShouldGiveEachCommandTheSettingsItHasAFlagFor(t *testing.T) {
	for method, call := range serviceCalls {
		if call.run == nil {
			continue
		}
		t.Run(method+"/exec", func(t *testing.T) {
			svc, calls := answeringTerraform(t)

			if err := call.run(context.Background(), svc.WithSettings(everySetting)); err != nil {
				t.Fatal(err)
			}

			ran := 0
			for _, line := range calls() {
				var want []string
				if strings.HasPrefix(line+" ", call.command+" ") {
					ran++
					want = call.want
				}
				if got := settingFlagsOf(strings.Fields(line)); !slices.Equal(got, want) {
					t.Errorf("terraform %s: setting flags %q, want %q", line, got, want)
				}
			}
			if ran == 0 {
				t.Errorf("terraform ran %q, want %s", calls(), call.command)
			}
		})
		t.Run(method+"/recorder", func(t *testing.T) {
			svc := terraform.NewMacroService("", nil, "")

			if err := call.run(context.Background(), svc.WithSettings(everySetting)); err != nil && !errors.Is(err, sdk.ErrNotRun) {
				t.Fatal(err)
			}

			commands := svc.Commands()
			if len(commands) == 0 && call.want != nil {
				t.Fatalf("recorded nothing, want %s", call.command)
			}
			for _, command := range commands {
				if got := settingFlagsOf(command.Flags); command.Verb != call.command || !slices.Equal(got, call.want) {
					t.Errorf("recorded %q: setting flags %q, want those of %s: %q", command, got, call.command, call.want)
				}
			}
		})
	}
}

func TestService_GivenNoSettings_ShouldPassNoneToTerraform(t *testing.T) {
	for method, call := range serviceCalls {
		if call.run == nil {
			continue
		}
		t.Run(method, func(t *testing.T) {
			svc, calls := answeringTerraform(t)
			recorder := terraform.NewMacroService("", nil, "")
			if err := call.run(context.Background(), svc); err != nil {
				t.Fatal(err)
			}
			if err := call.run(context.Background(), recorder); err != nil && !errors.Is(err, sdk.ErrNotRun) {
				t.Fatal(err)
			}

			for _, line := range calls() {
				for _, flag := range settingFlagsOf(strings.Fields(line)) {
					if slices.Contains(allFlags, flag) || strings.HasPrefix(flag, "-var") {
						t.Errorf("terraform %s: has %s", line, flag)
					}
				}
			}
			for _, command := range recorder.Commands() {
				if got := settingFlagsOf(command.Flags); got != nil {
					t.Errorf("recorded %q: has %q", command, got)
				}
			}
		})
	}
}

func TestServiceCalls_ShouldListEveryMethodOfTheService(t *testing.T) {
	service := reflect.TypeFor[sdk.Service]()
	for i := range service.NumMethod() {
		name := service.Method(i).Name
		if call, ok := serviceCalls[name]; !ok || (call.run == nil) != slices.Contains(startsNothing, name) {
			t.Errorf("serviceCalls has no row that runs %s: say which settings its command has a flag for", name)
		}
	}
	for name := range serviceCalls {
		if _, ok := service.MethodByName(name); !ok {
			t.Errorf("sdk.Service has no method %s", name)
		}
	}
}

func TestEverySetting_ShouldSetEveryFieldOfTheSettings(t *testing.T) {
	settings := reflect.ValueOf(everySetting)
	for i := range settings.NumField() {
		if settings.Field(i).IsZero() {
			t.Errorf("everySetting has no %s, so no test shows which commands get it", settings.Type().Field(i).Name)
		}
	}
}

// A variable of a later flag wins in terraform, so a variable must follow the var-files.
func TestExecService_WithSettings_ShouldPassTheVarFilesThenTheVariablesByName(t *testing.T) {
	want := []string{"-var-file=a.tfvars", "-var-file=b.tfvars", "-var a=y", "-var v=x"}
	for method, call := range serviceCalls {
		if !slices.Contains(call.want, variableFlags[0]) {
			continue
		}
		t.Run(method, func(t *testing.T) {
			svc, calls := answeringTerraform(t)
			if err := call.run(context.Background(), svc.WithSettings(everySetting)); err != nil {
				t.Fatal(err)
			}
			for _, line := range calls() {
				if !strings.HasPrefix(line, call.command+" ") {
					continue
				}
				last := -1
				for _, flag := range want {
					at := strings.Index(line, " "+flag)
					if at <= last {
						t.Fatalf("terraform %s: want %q in this order", line, want)
					}
					last = at
				}
			}
		})
	}
}

const settingsAtTheirDefaults = "-parallelism=10 -lock=true -lock-timeout=0s"

// A flag that nobody chose would win over TF_CLI_ARGS_<command>, and one that somebody
// chose must win, also when it equals terraform's default.
func TestExecService_WhenItPlansAppliesOrInits_ShouldPassOnlyWhatWasChosen(t *testing.T) {
	atDefaults := sdk.TerraformSettings{Parallelism: "10", Lock: sdk.LockEnabled, LockTimeout: "0s"}
	yes, no := true, false
	plan := func(opts sdk.PlanOptions) func(sdk.Service) error {
		return func(s sdk.Service) error { _, err := s.Plan(context.Background(), opts); return err }
	}
	planJSON := func(opts sdk.PlanOptions) func(sdk.Service) error {
		return func(s sdk.Service) error { _, _, err := s.PlanJSON(context.Background(), opts); return err }
	}
	apply := func(opts sdk.ApplyOptions) func(sdk.Service) error {
		return func(s sdk.Service) error { return s.Apply(context.Background(), opts) }
	}
	init := func(opts sdk.InitOptions) func(sdk.Service) error {
		return func(s sdk.Service) error { return s.Init(context.Background(), opts) }
	}
	typed := sdk.TerraformSettings{Lock: sdk.LockEnabled, Typed: sdk.TypedFlags{
		"-lock=false", "-var=a=1", "-replace=c.d", "-var-file=f", "-var=a=", "-target=a.b", "-refresh=maybe", "-compact-warnings", "-parallelism=0",
	}}
	const typedText = "-lock=false -var=a=1 -replace=c.d -var-file=f -var=a= -target=a.b -refresh=maybe -compact-warnings -parallelism=0"
	forApply := sdk.TerraformSettings{Typed: sdk.TypedFlags{"-backup=b", "-auto-approve", "-state-out=s", "-target=a.b", "-lock"}}
	options := sdk.PlanOptions{PlanFile: "p", Targets: []string{"p.in", "a.b"}, ExtraArgs: []string{"-new", "x"}}
	for name, tc := range map[string]struct {
		settings sdk.TerraformSettings
		run      func(sdk.Service) error
		want     string
	}{
		"plan":                       {run: plan(sdk.PlanOptions{PlanFile: "p"}), want: "plan -no-color -input=false -out=p"},
		"plan json":                  {run: planJSON(sdk.PlanOptions{PlanFile: "p"}), want: "plan -no-color -input=false -out=p"},
		"plan with typed flags":      {typed, plan(options), "plan -no-color -input=false -lock=true -out=p -target=p.in " + typedText + " -new x"},
		"plan json with typed flags": {typed, planJSON(options), "plan -no-color -input=false -lock=true -out=p -target=p.in " + typedText + " -new x"},
		"plan with a typed file": {
			sdk.TerraformSettings{Typed: sdk.TypedFlags{"-out=mine", "-lock"}}, plan(sdk.PlanOptions{PlanFile: "mine"}), "plan -no-color -input=false -out=mine -lock",
		},
		"plan with default settings": {atDefaults, plan(sdk.PlanOptions{PlanFile: "p"}), "plan -no-color -input=false " + settingsAtTheirDefaults + " -out=p"},
		"apply of a plan file":       {run: apply(sdk.ApplyOptions{PlanFile: "p", ExtraArgs: []string{"-new"}}), want: "apply -no-color -input=false p"},
		"apply that is approved": {
			run: apply(sdk.ApplyOptions{AutoApprove: true, ExtraArgs: []string{"-new"}}), want: "apply -no-color -input=false -auto-approve -new",
		},
		"apply with typed flags": {forApply, apply(sdk.ApplyOptions{AutoApprove: true}), "apply -no-color -input=false -backup=b -auto-approve -state-out=s -target=a.b -lock"},
		"apply of a plan file with the typed flags of its plan": {
			sdk.TerraformSettings{Typed: sdk.TypedFlags{"-out=p", "-lock=false", "-replace=c.d", "-target=a.b", "-refresh", "-parallelism=2", "-backup=b"}},
			apply(sdk.ApplyOptions{PlanFile: "p", AutoApprove: true}),
			"apply -no-color -input=false -auto-approve -lock=false -parallelism=2 -backup=b p",
		},
		"apply with default settings": {atDefaults, apply(sdk.ApplyOptions{PlanFile: "p"}), "apply -no-color -input=false " + settingsAtTheirDefaults + " p"},
		"init":                        {run: init(sdk.InitOptions{}), want: "init -no-color -input=false"},
		"init with defaults typed": {
			run:  init(sdk.InitOptions{Upgrade: &no, Reconfigure: &no, Backend: sdk.BackendEnabled, Get: &yes}),
			want: "init -no-color -input=false -upgrade=false -reconfigure=false -backend=true -get",
		},
		"init with others": {
			run:  init(sdk.InitOptions{Upgrade: &yes, Reconfigure: &yes, Backend: sdk.BackendDisabled, Get: &no}),
			want: "init -no-color -input=false -upgrade -reconfigure -backend=false -get=false",
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc, calls := answeringTerraform(t)

			if err := tc.run(svc.WithSettings(tc.settings)); err != nil {
				t.Fatal(err)
			}

			if got := calls()[0]; got != tc.want {
				t.Errorf("terraform ran %q, want %q", got, tc.want)
			}
		})
	}
}

// reads are the methods whose command only reads, with the arguments it gets.
var reads = map[string]string{
	"StateList":     "show -json -no-color",
	"Show":          "show -json -no-color",
	"Output":        "output -json -no-color",
	"OutputJSON":    "output -json -no-color",
	"Passthrough":   "output -no-color -raw url",
	"Validate":      "validate -json -no-color",
	"ValidateJSON":  "validate -json -no-color",
	"Version":       "version -json -no-color",
	"VersionJSON":   "version -json -no-color",
	"Workspace":     "workspace show -no-color",
	"WorkspaceList": "workspace list -no-color",
}

func TestExecService_WhenItOnlyReads_ShouldStartOneCommandWithNoFlagNobodyChose(t *testing.T) {
	for method, want := range reads {
		t.Run(method, func(t *testing.T) {
			svc, calls := answeringTerraform(t)

			if err := serviceCalls[method].run(context.Background(), svc.WithSettings(everySetting)); err != nil {
				t.Fatal(err)
			}

			if got := calls(); !slices.Equal(got, []string{want}) {
				t.Errorf("terraform ran %q, want %q", got, want)
			}
		})
	}
}

// changes are the methods whose command changes the state or the workspace, with the
// arguments it gets. SETTINGS stands for the flags of the settings.
var changes = map[string]string{
	"Import":          "import -no-color -input=false SETTINGS a.b id",
	"Taint":           "taint -no-color SETTINGS a.b",
	"Untaint":         "untaint -no-color SETTINGS a.b",
	"StateRm":         "state rm -no-color SETTINGS a.b",
	"StateMove":       "state mv -no-color SETTINGS a.b a.c",
	"WorkspaceSelect": "workspace select -no-color dev",
	"WorkspaceNew":    "workspace new -no-color SETTINGS dev",
	"WorkspaceDelete": "workspace delete -no-color SETTINGS -force dev",
	"ForceUnlock":     "force-unlock -no-color -force id",
}

func TestExecService_WhenItChangesTheState_ShouldPassOnlyTheSettingsThatWereChosen(t *testing.T) {
	for name, tc := range map[string]struct {
		settings sdk.TerraformSettings
		flags    string
	}{
		"none":                            {sdk.TerraformSettings{}, ""},
		"equal to the terraform defaults": {sdk.TerraformSettings{Lock: sdk.LockEnabled, LockTimeout: "0s"}, "-lock=true -lock-timeout=0s "},
	} {
		for method, args := range changes {
			t.Run(name+"/"+method, func(t *testing.T) {
				svc, calls := answeringTerraform(t)

				if err := serviceCalls[method].run(context.Background(), svc.WithSettings(tc.settings)); err != nil {
					t.Fatal(err)
				}

				if got, want := calls(), strings.Replace(args, "SETTINGS ", tc.flags, 1); !slices.Equal(got, []string{want}) {
					t.Errorf("terraform ran %q, want only %q", got, want)
				}
			})
		}
	}
}

func TestService_WhenItChangesSomething_ShouldRunWhatItRecords(t *testing.T) {
	for _, method := range slices.AppendSeq([]string{"Apply", "Init"}, maps.Keys(changes)) {
		t.Run(method, func(t *testing.T) {
			svc, calls := answeringTerraform(t)
			recorder := terraform.NewMacroService("terraform", nil, "")
			for _, s := range []sdk.Service{svc, recorder} {
				if err := serviceCalls[method].run(context.Background(), s.WithSettings(everySetting)); err != nil {
					t.Fatal(err)
				}
			}

			ran := strings.NewReplacer(" -no-color", "", " -input=false", "").Replace(calls()[0])
			if recorded := recorder.Commands()[0].String(); recorded != "terraform "+ran {
				t.Errorf("recorded %q, ran %q", recorded, ran)
			}
		})
	}
}

func TestExecServiceImport_GivenADashQuotesAndSpaces_ShouldPassThemAsTheyAre(t *testing.T) {
	svc, dir := newConsoleService(t, `printf '%s\n' "$@" > arguments`)

	if err := svc.Import(context.Background(), `a.b["c 'd'"]`, "-i d"); err != nil {
		t.Fatal(err)
	}

	want := "import\n-no-color\n-input=false\na.b[\"c 'd'\"]\n-i d\n"
	if got := string(readFile(t, filepath.Join(dir, "arguments"))); got != want {
		t.Errorf("terraform got %q, want %q", got, want)
	}
}

func TestExecService_WhenCancelled_ShouldInterruptTerraformOnceAndWaitForIt(t *testing.T) {
	commands := map[string]string{"Init": "init", "Plan": "plan", "PlanJSON": "plan", "Apply": "apply"}
	for method, args := range changes {
		commands[method], _, _ = strings.Cut(args, " ")
	}
	for method, args := range reads {
		commands[method], _, _ = strings.Cut(args, " ")
	}
	for method, command := range commands {
		t.Run(method, func(t *testing.T) {
			svc, dir := newConsoleService(t, `[ "$1" = `+command+` ] || exit 0
trap 'echo interrupted >> interrupts' INT
: > started
while [ ! -e interrupts ]; do sleep 0.02; done
sleep 0.3
: > ended
exit 1`)

			err := cancelOnceStarted(t, svc, dir, func(ctx context.Context, s *ExecService) error {
				return serviceCalls[method].run(ctx, s)
			})

			if !errors.Is(err, context.Canceled) {
				t.Errorf("error = %v, want a cancellation", err)
			}
			if _, err := os.Stat(filepath.Join(dir, "ended")); err != nil {
				t.Fatalf("%s returned before terraform ended: %v", method, err)
			}
			if got := string(readFile(t, filepath.Join(dir, "interrupts"))); got != "interrupted\n" {
				t.Errorf("terraform was %q, want interrupted once", got)
			}
		})
	}
}

func TestExecService_ShouldGiveEveryCommandTheUsersVariablesWithoutALog(t *testing.T) {
	for name, value := range map[string]string{
		"TF_IN_AUTOMATION": "", "TF_VAR_region": "eu", "TF_APPEND_USER_AGENT": "mine",
		"TF_LOG": "trace", "TF_LOG_CORE": "trace", "TF_LOG_PATH": "", "TF_LOG_PROVIDER": "trace",
	} {
		t.Setenv(name, value)
	}
	const want = "TF_APPEND_USER_AGENT=mine\nTF_IN_AUTOMATION=1\nTF_LOG=\nTF_LOG_CORE=\nTF_LOG_PATH=\nTF_LOG_PROVIDER=\nTF_VAR_region=eu\n"
	methods := slices.AppendSeq(slices.AppendSeq([]string{"Plan", "PlanJSON", "Apply", "Init"}, maps.Keys(changes)), maps.Keys(reads))
	for _, method := range methods {
		t.Run(method, func(t *testing.T) {
			svc, dir := newConsoleService(t, `env | grep -E '^TF_(IN_AUTOMATION|VAR_region|LOG|APPEND_USER_AGENT)' | LC_ALL=C sort > environment
[ "$1" = output ] && echo '{}' || echo '{"format_version":"1.0"}'`)

			if err := serviceCalls[method].run(context.Background(), svc); err != nil && method != "Show" {
				t.Fatal(err)
			}

			if got := string(readFile(t, filepath.Join(dir, "environment"))); got != want {
				t.Errorf("terraform's environment has\n%swant\n%s", got, want)
			}
		})
	}
}

func TestExecService_GivenTFWorkspace_ShouldRunEveryCommandInIt(t *testing.T) {
	t.Setenv("TF_WORKSPACE", "prod")
	for method, call := range serviceCalls {
		if call.run == nil {
			continue
		}
		t.Run(method, func(t *testing.T) {
			svc, dir := newConsoleService(t, `echo "$1 in $TF_WORKSPACE" >> "$(dirname "$0")/calls"`)

			_ = call.run(context.Background(), svc) // the fake answers too little for some

			for _, line := range strings.Split(strings.TrimSpace(string(readFile(t, filepath.Join(dir, "calls")))), "\n") {
				if !strings.HasSuffix(line, " in prod") {
					t.Errorf("terraform ran %q, want it in prod", line)
				}
			}
		})
	}
}

func TestExecService_WhenTerraformFails_ShouldStreamWholeLinesAndReportItsErrors(t *testing.T) {
	for command, call := range map[string]func(*ExecService, io.Writer) error{
		"plan": func(s *ExecService, w io.Writer) error {
			_, err := s.Plan(context.Background(), sdk.PlanOptions{Writer: w})
			return err
		},
		"apply": func(s *ExecService, w io.Writer) error {
			return s.Apply(context.Background(), sdk.ApplyOptions{Writer: w})
		},
		"init": func(s *ExecService, w io.Writer) error {
			return s.Init(context.Background(), sdk.InitOptions{Writer: w})
		},
	} {
		t.Run(command, func(t *testing.T) { testStreamOfAFailure(t, command, call) })
	}
}

func testStreamOfAFailure(t *testing.T, command string, call func(*ExecService, io.Writer) error) {
	const lines = 300
	svc, _ := newConsoleService(t, `count() { i=0; while [ $i -lt 300 ]; do printf 'line '; printf "of $1\n"; i=$((i+1)); done; }
count stdout & count stderr >&2 & wait
exit 1`)
	var out strings.Builder // not safe for concurrent writes

	err := call(svc, &out)

	if err == nil || !strings.HasPrefix(err.Error(), "running terraform "+command+": exit status 1\nline of stderr\n") || strings.Contains(err.Error(), "stdout") {
		t.Errorf("error = %v, want the exit status and terraform's stderr", err)
	}
	got := map[string]int{}
	for _, line := range strings.Split(out.String(), "\n") {
		got[line]++
	}
	want := map[string]int{"line of stdout": lines, "line of stderr": lines}
	if delete(got, ""); !reflect.DeepEqual(got, want) {
		t.Errorf("streamed %v, want %v", got, want)
	}
}

func TestExecService_WhenAChangeFails_ShouldReportTheErrorsOfTerraform(t *testing.T) {
	for method, prefix := range map[string]string{
		"Import":          `importing "a.b" with id "id": `,
		"Taint":           `tainting "a.b": `,
		"Untaint":         `untainting "a.b": `,
		"StateRm":         `removing "a.b" from state: `,
		"StateMove":       `moving "a.b" to "a.c": `,
		"WorkspaceSelect": `selecting workspace "dev": `,
		"ForceUnlock":     `force-unlocking state (ID id): `,
		"WorkspaceNew":    `creating workspace "dev": `,
		"WorkspaceDelete": `deleting workspace "dev": `,
	} {
		t.Run(method, func(t *testing.T) {
			svc, _ := newConsoleService(t, "echo 'Error: state is locked' >&2\nexit 1")

			err := serviceCalls[method].run(context.Background(), svc)

			if err == nil || !strings.HasPrefix(err.Error(), prefix) || !strings.Contains(err.Error(), "Error: state is locked") {
				t.Errorf("%s() error = %v, want %q and terraform's stderr", method, err, prefix)
			}
		})
	}
}

func TestExecServiceApply_GivenAPlanFileAndVariables_ShouldLeaveThemOutWhereTerraformRefusesThem(t *testing.T) {
	const (
		without = "apply -lock=false -lock-timeout=7s -lock-timeout=8s -parallelism=3"
		with    = without + " -var a=y -var v=x -var-file=a.tfvars -var-file=b.tfvars"
	)
	for name, tc := range map[string]struct {
		versionScript string
		want          string
	}{
		"OpenTofu 1.6.2":   {"echo 'OpenTofu v1.6.2'", without},
		"OpenTofu 1.10.6":  {"echo 'OpenTofu v1.10.6'", without},
		"Terraform 0.15.5": {"echo 'Terraform v0.15.5'", without},
		"Terraform 1.9.8":  {"echo 'Terraform v1.9.8'", without},
		"after a warning":  {"echo 'Warning: unreadable CLI configuration' >&2\necho 'Terraform v1.9.8'", without},
		"OpenTofu 1.11.4":  {"echo 'OpenTofu v1.11.4'", with},
		"Terraform 1.10.5": {"echo 'Terraform v1.10.5'", with},
		"Terraform 1.14.9": {"echo 'Terraform v1.14.9'", with},
		"unknown text":     {"echo 'terragrunt version v0.67.0'", with},
		"version fails":    {"echo 'Terraform v1.9.8'\nexit 1", with},
	} {
		t.Run(name, func(t *testing.T) {
			svc, dir := newConsoleService(t, `echo "$*" >> "$(dirname "$0")/calls"
if [ "$1" = version ]; then
`+tc.versionScript+`
fi`)
			var out strings.Builder

			err := svc.WithSettings(everySetting).Apply(context.Background(), sdk.ApplyOptions{PlanFile: "p.tfplan", Writer: &out})

			if err != nil {
				t.Fatal(err)
			}
			calls := strings.Split(strings.TrimSpace(string(readFile(t, filepath.Join(dir, "calls")))), "\n")
			if len(calls) != 2 || calls[0] != "version" {
				t.Fatalf("terraform ran %q, want version then apply", calls)
			}
			command, _, _ := strings.Cut(calls[1], " ")
			got := strings.Join(append([]string{command}, settingFlagsOf(strings.Fields(calls[1]))...), " ")
			if got != tc.want {
				t.Errorf("terraform %s: got %q, want %q", calls[1], got, tc.want)
			}
			if out.Len() != 0 {
				t.Errorf("the writer got %q, want nothing of version's output", out.String())
			}
		})
	}
}

func TestExecServiceApply_GivenAPlanFileAndTypedVariables_ShouldLeaveThemOutWhereTerraformRefusesThem(t *testing.T) {
	settings := sdk.TerraformSettings{Typed: sdk.TypedFlags{"-var=a=1", "-lock=false", "-var-file=f"}}
	for version, want := range map[string]string{
		"1.9.8":  "apply -no-color -input=false -lock=false p.tfplan",
		"1.14.9": "apply -no-color -input=false -var=a=1 -lock=false -var-file=f p.tfplan",
	} {
		t.Run(version, func(t *testing.T) {
			svc, dir := newConsoleService(t, `echo "$*" >> "$(dirname "$0")/calls"
[ "$1" != version ] || echo 'Terraform v`+version+`'`)

			if err := svc.WithSettings(settings).Apply(context.Background(), sdk.ApplyOptions{PlanFile: "p.tfplan"}); err != nil {
				t.Fatal(err)
			}

			if got := string(readFile(t, filepath.Join(dir, "calls"))); got != "version\n"+want+"\n" {
				t.Errorf("terraform ran %q, want version and %q", got, want)
			}
		})
	}
}

func TestExecServiceApply_GivenNoPlanFileOrNoVariables_ShouldNotAskForTheVersion(t *testing.T) {
	noVariables := everySetting
	noVariables.Vars, noVariables.VarFiles = nil, nil
	for name, tc := range map[string]struct {
		settings sdk.TerraformSettings
		planFile string
	}{
		"no plan file": {everySetting, ""},
		"no variables": {noVariables, "p.tfplan"},
	} {
		t.Run(name, func(t *testing.T) {
			svc, calls := answeringTerraform(t)

			err := svc.WithSettings(tc.settings).Apply(context.Background(), sdk.ApplyOptions{PlanFile: tc.planFile})

			if err != nil {
				t.Fatal(err)
			}
			if got := calls(); len(got) != 1 || !strings.HasPrefix(got[0], "apply ") {
				t.Errorf("terraform ran %q, want only apply", got)
			}
		})
	}
}

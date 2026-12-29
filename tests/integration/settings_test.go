//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/terraform"
	tfexecservice "github.com/lmarqs/terraform-ui/internal/terraform/exec"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestImport_GivenAVariableSetOnlyInTfuiHCL_ShouldImportTheResource(t *testing.T) {
	project := t.TempDir()
	member := filepath.Join(project, "m")
	if err := os.Mkdir(member, 0o700); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		filepath.Join(project, "tfui.hcl"): "member \"m\" {}\n",
		filepath.Join(member, "tfui.hcl"):  "var \"size\" {\n  value = \"small\"\n}\n",
		filepath.Join(member, "main.tf"):   "variable \"size\" {}\n\nresource \"terraform_data\" \"web\" {\n  input = var.size\n}\n",
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	initInDir(t, member)

	stdout, stderr, err := runTfui("import", "-project", project, "-chdir", "m", "-ci", "terraform_data.web", "web-1")

	if err != nil {
		t.Fatalf("import failed: %v\nstdout: %q\nstderr: %q", err, stdout, stderr)
	}
	assertStateEquals(t, member, []string{"terraform_data.web"})
}

// settingFlag matches the line of a setting's flag in terraform's help.
var settingFlag = regexp.MustCompile(`(?m)^ +(-(?:var|var-file|parallelism|lock|lock-timeout))(?:[ =]|$)`)

func TestSettingFlags_ShouldMatchTheHelpOfTerraform(t *testing.T) {
	settings := sdk.TerraformSettings{
		VarFiles: []string{"a.tfvars"}, Vars: map[string]string{"a": "b"}, Parallelism: "3", Lock: sdk.LockDisabled, LockTimeout: "7s",
	}
	for _, command := range []string{
		"plan", "apply", "import", "console", "init", "taint", "untaint", "state rm", "state mv",
		"state push", "state replace-provider", "state list", "state show", "state pull", "state identities",
		"workspace new", "workspace delete", "workspace show", "workspace list", "workspace select",
		"show", "output", "validate", "version", "force-unlock",
	} {
		t.Run(command, func(t *testing.T) {
			help, err := exec.Command("terraform", append(strings.Fields(command), "-help")...).CombinedOutput()
			// For a subcommand it does not know, terraform prints the help of the parent.
			usage := regexp.MustCompile(`(?m)^Usage: terraform \[global options\] ` + command + `(?: |$)`)
			if !usage.Match(help) {
				t.Fatalf("terraform %s -help printed no usage of that command: %v\n%s", command, err, help)
			}
			var takes []string
			for _, match := range settingFlag.FindAllStringSubmatch(string(help), -1) {
				takes = append(takes, match[1])
			}
			var gets []string
			for _, arg := range terraform.SettingFlags(command, settings) {
				if name, _, _ := strings.Cut(arg, "="); strings.HasPrefix(name, "-") {
					gets = append(gets, name)
				}
			}
			slices.Sort(takes)
			slices.Sort(gets)
			if !slices.Equal(takes, gets) {
				t.Errorf("terraform %s takes %q, and tfui gives it %q", command, takes, gets)
			}
		})
	}
}

func TestApply_GivenAnEphemeralVariableSetAtPlan_ShouldApplyThePlanFile(t *testing.T) {
	dir := t.TempDir()
	main := "variable \"size\" {}\nvariable \"token\" {\n  ephemeral = true\n}\n\nresource \"terraform_data\" \"web\" {\n  input = var.size\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "main.tf"), []byte(main), 0o600); err != nil {
		t.Fatal(err)
	}
	initInDir(t, dir)
	binary, err := exec.LookPath("terraform")
	if err != nil {
		t.Fatal(err)
	}
	svc := tfexecservice.NewExecService(dir, binary, nil).
		WithSettings(sdk.TerraformSettings{Vars: map[string]string{"size": "small", "token": "t"}})
	planFile := filepath.Join(dir, "reviewed.tfplan")
	if _, err := svc.Plan(context.Background(), sdk.PlanOptions{PlanFile: planFile}); err != nil {
		t.Fatal(err)
	}

	if err := svc.Apply(context.Background(), sdk.ApplyOptions{PlanFile: planFile}); err != nil {
		t.Fatal(err)
	}

	assertStateEquals(t, dir, []string{"terraform_data.web"})
}

func TestPlan_GivenVariableFlags_ShouldReachTerraform(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"tfui.hcl": "var \"size\" {\n  value = \"small\"\n}\nvar \"zone\" {\n  value = \"a\"\n}\n",
		"main.tf": "variable \"size\" {}\nvariable \"zone\" {}\nvariable \"tier\" {}\nvariable \"expr\" {}\nvariable \"list\" {\n  type = list(string)\n}\n" +
			"output \"size\" {\n  value = var.size\n}\noutput \"zone\" {\n  value = var.zone\n}\noutput \"tier\" {\n  value = var.tier\n}\n" +
			"output \"expr\" {\n  value = var.expr\n}\noutput \"list\" {\n  value = var.list\n}\n",
		"x.tfvars": "tier = \"gold\"\nzone = \"b\"\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	initInDir(t, dir)

	// A relative -var-file is relative to the directory terraform runs in, not to this one.
	stdout, stderr, err := runTfui("plan", "-project", dir, "-ci", "-json",
		"-var-file", "x.tfvars", "-var", "size=large", "-var", "expr=a=b", "-var", `list=["a"]`, "-parallelism", "2")

	if err != nil && !isExitCode(err, 2) {
		t.Fatalf("plan failed: %v\nstdout: %q\nstderr: %q", err, stdout, stderr)
	}
	var plan struct {
		PlannedValues struct {
			Outputs map[string]struct{ Value any }
		} `json:"planned_values"`
	}
	if err := json.Unmarshal([]byte(stdout), &plan); err != nil {
		t.Fatalf("stdout is no plan JSON: %v\n%s", err, stdout)
	}
	for output, want := range map[string]any{
		"size": "large", // -var beats tfui.hcl
		"zone": "b",     // and so does -var-file
		"tier": "gold",
		"expr": "a=b",
		"list": []any{"a"},
	} {
		if got := plan.PlannedValues.Outputs[output].Value; !reflect.DeepEqual(got, want) {
			t.Errorf("output %s = %v, want %v", output, got, want)
		}
	}
	if strings.Contains(stderr, "warning:") {
		t.Errorf("stderr = %q, want no warning", stderr)
	}
}

// helpFlag matches the line of a flag in terraform's help, and legacyFlags that of three.
var (
	helpFlag    = regexp.MustCompile(`(?m)^ {2,4}-([a-z-]+)`)
	legacyFlags = "-state, state-out, and -backup are legacy options"
)

func TestTerraformFlags_ShouldMatchTheHelpOfTerraform(t *testing.T) {
	notInTfui := map[string][]string{
		"plan":             {"destroy", "detailed-exitcode", "input", "no-color", "refresh-only", "state"},
		"apply":            {"destroy", "input", "no-color", "refresh-only", "state"},
		"init":             {"input", "json", "no-color"},
		"import":           {"config", "input", "no-color", "state"},
		"taint":            {"state"},
		"untaint":          {"state"},
		"validate":         {"json", "no-color"},
		"output":           {"json", "no-color", "state"},
		"workspace show":   nil,
		"workspace list":   nil,
		"workspace select": nil,
		"workspace new":    {"state"},
		"workspace delete": nil,
		"force-unlock":     nil,
	}
	inHelp := map[string][]string{}
	for command := range notInTfui {
		// terraform workspace list -help and show -help exit 1.
		help, _ := exec.Command("terraform", append(strings.Fields(command), "-help")...).CombinedOutput()
		if !strings.Contains(string(help), "Usage: terraform [global options] "+command) {
			t.Fatalf("terraform %s -help printed no usage of that command\n%s", command, help)
		}
		for _, match := range helpFlag.FindAllStringSubmatch(string(help), -1) {
			inHelp[command] = append(inHelp[command], match[1])
		}
		if strings.Contains(string(help), legacyFlags) {
			inHelp[command] = append(inHelp[command], "state-out", "backup")
		}
	}
	for command, without := range notInTfui {
		t.Run(command, func(t *testing.T) {
			known := slices.Sorted(maps.Keys(terraform.Flags(command)))
			for _, flag := range inHelp[command] {
				if slices.Contains(known, flag) == slices.Contains(without, flag) {
					t.Errorf("-%s must be either a flag of tfui %s or one that tfui does not have", flag, command)
				}
			}
			for _, flag := range known {
				// The help of apply refers to that of plan for the flags of its plan.
				inPlan := command == "apply" && slices.Contains(inHelp["plan"], flag)
				if !slices.Contains(inHelp[command], flag) && !inPlan {
					t.Errorf("terraform %s -help has no -%s", command, flag)
				}
			}
		})
	}
}

func TestOutput_GivenANameAfterTheDashes_ShouldPrintItsValue(t *testing.T) {
	dir := newOutputProject(t)
	if _, code := terraformIn(t, dir, "apply", "-input=false", "-auto-approve", "-var=a=plum"); code != 0 {
		t.Fatalf("terraform apply ended with %d", code)
	}

	stdout, stderr, err := runTfui("output", "-project", dir, "-json", "--", "a")

	if err != nil || stdout != "\"plum\"\n" {
		t.Errorf("ended with %v, stdout %q and stderr %q; want the value of a", err, stdout, stderr)
	}
}

// newOutputProject is an initialized project whose one output is var.a.
func newOutputProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{
		"main.tf": "variable \"a\" {}\noutput \"a\" {\n  value = var.a\n}\n",
		"f":       "a = \"file\"\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	initInDir(t, dir)
	return dir
}

func TestApply_GivenAVariableThreeTimes_ShouldUseTheLast(t *testing.T) {
	for want, flags := range map[string][]string{
		"flag": {"-var", "a=1", "-var-file=f", "-var", "a=flag"},
		"file": {"-var", "a=1", "-var", "a=2", "-var-file=f"},
	} {
		t.Run(want, func(t *testing.T) {
			dir := newOutputProject(t)

			_, stderr, err := runTfui(append([]string{"apply", "-auto-approve", "-ci", "-project", dir}, flags...)...)

			if err != nil {
				t.Fatalf("apply failed: %v\n%s", err, stderr)
			}
			if got, _ := terraformIn(t, dir, "output", "-raw", "a"); got != want {
				t.Errorf("output a = %q, want %q", got, want)
			}
		})
	}
}

func TestPlanApply_GivenAWrongValue_ShouldShowTheErrorOfTerraform(t *testing.T) {
	dir := newOutputProject(t)
	for flag, want := range map[string]string{
		"-parallelism=-1":        "parallelism",
		"-parallelism=x":         `invalid value "x" for flag -parallelism`,
		"-lock-timeout=nonsense": `invalid value "nonsense" for flag -lock-timeout`,
		"-lock=maybe":            `invalid boolean value "maybe" for -lock`,
		"-refresh=maybe":         `invalid boolean value "maybe" for -refresh`,
		"-var=novalue":           "novalue",
	} {
		for _, command := range [][]string{{"plan"}, {"apply", "-auto-approve"}} {
			t.Run(command[0]+" "+flag, func(t *testing.T) {
				_, stderr, err := runTfui(append(command, "-project", dir, "-ci", "-var=a=1", flag)...)

				if !isExitCode(err, 1) || !strings.Contains(stderr, want) {
					t.Errorf("ended with %v and stderr %q, want exit 1 and %q", err, stderr, want)
				}
			})
		}
	}
}

func TestPlan_GivenOutAfterTheDashes_ShouldShowThePlanInThatFile(t *testing.T) {
	dir := newOutputProject(t)
	if _, code := terraformIn(t, dir, "plan", "-input=false", "-var=a=older", "-out=old"); code != 0 {
		t.Fatalf("terraform plan ended with %d", code)
	}
	for _, args := range [][]string{
		{"-out=old", "--", "-out=new"},
		{"-out=old", "--", "--out", "new"},
		{"--", "-out", "new"},
		{"--", "--out=new"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			stdout, stderr, err := runTfui(append([]string{"plan", "-project", dir, "-ci", "-json", "-var=a=newer"}, args...)...)

			if !isExitCode(err, 2) || !strings.Contains(stdout, `"newer"`) || strings.Contains(stdout, `"older"`) {
				t.Errorf("ended with %v, want exit 2 and the plan in new\nstdout: %s\nstderr: %s", err, stdout, stderr)
			}
			if shown, _ := terraformIn(t, dir, "show", "-json", "new"); !strings.Contains(shown, `"newer"`) {
				t.Errorf("new does not hold the plan: %s", shown)
			}
		})
	}
}

func TestPlan_GivenOut_ShouldLeaveAPlanThatTerraformApplies(t *testing.T) {
	dir := newOutputProject(t)

	_, stderr, err := runTfui("plan", "-project", dir, "-ci", "-var=a=planned", "-out=x.tfplan")

	if !isExitCode(err, 2) {
		t.Fatalf("plan ended with %v, want exit 2\n%s", err, stderr)
	}
	if _, code := terraformIn(t, dir, "apply", "-input=false", "x.tfplan"); code != 0 {
		t.Fatalf("terraform apply of the plan file ended with %d", code)
	}
	if got, _ := terraformIn(t, dir, "output", "-raw", "a"); got != "planned" {
		t.Errorf("output a = %q, want planned", got)
	}
}

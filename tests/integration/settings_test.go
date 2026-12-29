//go:build integration

package integration

import (
	"context"
	"encoding/json"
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
		VarFiles: []string{"a.tfvars"}, Vars: map[string]string{"a": "b"}, Parallelism: 3, Lock: sdk.LockDisabled, LockTimeout: "7s",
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
		"zone": "a",     // which beats -var-file
		"tier": "gold",
		"expr": "a=b",
		"list": []any{"a"},
	} {
		if got := plan.PlannedValues.Outputs[output].Value; !reflect.DeepEqual(got, want) {
			t.Errorf("output %s = %v, want %v", output, got, want)
		}
	}
	if want := "warning: var settings in tfui.hcl override -var-file"; strings.Count(stderr, want) != 1 {
		t.Errorf("stderr = %q, want one %q", stderr, want)
	}
}

func TestPlan_GivenANegativeParallelism_ShouldShowTheErrorOfTerraform(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.tf"), []byte("output \"a\" {\n  value = 1\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	initInDir(t, dir)

	_, stderr, err := runTfui("plan", "-project", dir, "-ci", "-parallelism=-1")

	if !isExitCode(err, 1) || !strings.Contains(stderr, "parallelism") {
		t.Errorf("plan ended with %v and stderr %q, want exit 1 and terraform's error", err, stderr)
	}
}

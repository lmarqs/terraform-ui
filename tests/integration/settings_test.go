//go:build integration

package integration

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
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

// Terraform from 1.10 on needs an ephemeral variable again when it applies a saved plan.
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

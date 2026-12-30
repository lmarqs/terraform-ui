//go:build integration

package integration

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeMain(t *testing.T, dir, config string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "main.tf"), []byte(config), 0o644); err != nil {
		t.Fatalf("write main.tf: %v", err)
	}
}

// changedDir applies the first configuration, then leaves the second unapplied.
func changedDir(t *testing.T, applied, written string) string {
	t.Helper()
	dir := t.TempDir()
	writeMain(t, dir, applied)
	initInDir(t, dir)
	applyInDir(t, dir)
	writeMain(t, dir, written)
	return dir
}

// terraformIn runs terraform in dir and returns its stdout and exit code.
func terraformIn(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command("terraform", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err == nil {
		return string(out), 0
	}
	ee, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatalf("terraform %v: %v", args, err)
	}
	return string(out), ee.ExitCode()
}

func TestPlanEffects_ExitCodeFollowsTerraform(t *testing.T) {
	const kept = `resource "terraform_data" "web" {}
`
	tests := []struct {
		name    string
		applied string
		written string
		deleted string // a file that goes missing after the apply
		args    []string
		want    int // with -detailed-exitcode
	}{
		{
			name:    "create",
			written: kept,
			want:    2,
		},
		{
			name:    "forget",
			applied: `resource "terraform_data" "gone" {}`,
			written: `removed {
  from = terraform_data.gone
  lifecycle {
    destroy = false
  }
}
`,
			want: 2,
		},
		{
			name:    "move",
			applied: `resource "terraform_data" "old" {}`,
			written: `resource "terraform_data" "renamed" {}
moved {
  from = terraform_data.old
  to   = terraform_data.renamed
}
`,
			want: 2,
		},
		{
			name: "import",
			written: `resource "terraform_data" "imp" {}
import {
  to = terraform_data.imp
  id = "abc-123"
}
`,
			want: 2,
		},
		{
			name: "output change",
			applied: `output "url" {
  value = "a"
}
`,
			written: `output "url" {
  value = "b"
}
`,
			want: 2,
		},
		{
			name:    "unchanged",
			applied: kept,
			written: kept,
			want:    0,
		},
		{
			name: "refresh-only with drift",
			applied: `resource "local_file" "web" {
  filename = "${path.module}/web.txt"
  content  = "plum"
}
`,
			written: `resource "local_file" "web" {
  filename = "${path.module}/web.txt"
  content  = "plum"
}
`,
			deleted: "web.txt",
			args:    []string{"-refresh-only"},
			want:    2,
		},
		{
			name:    "refresh-only without drift",
			applied: kept,
			written: kept,
			args:    []string{"-refresh-only"},
			want:    0,
		},
		{
			name:    "failed",
			applied: kept,
			written: `resource "terraform_data" "web" {
  input = var.missing
}
`,
			want: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := changedDir(t, tt.applied, tt.written)

			if tt.deleted != "" {
				if err := os.Remove(filepath.Join(dir, tt.deleted)); err != nil {
					t.Fatal(err)
				}
			}
			if _, code := terraformIn(t, dir, slices.Concat([]string{"plan", "-input=false", "-detailed-exitcode"}, tt.args)...); code != tt.want {
				t.Fatalf("terraform plan -detailed-exitcode = %d, want %d", code, tt.want)
			}
			for _, flags := range [][]string{nil, {"-detailed-exitcode"}, {"-detailed-exitcode=true"}, {"-detailed-exitcode=false"}} {
				flags = slices.Concat(tt.args, flags)
				_, want := terraformIn(t, dir, slices.Concat([]string{"plan", "-input=false"}, flags)...)
				for _, output := range [][]string{{"-ci"}, {"-ci", "-json"}} {
					args := slices.Concat([]string{"plan", "-project", dir}, output, flags)
					_, stderr, err := runTfui(args...)
					if want == 0 && err != nil || want != 0 && !isExitCode(err, want) {
						t.Errorf("tfui %v ended with %v, want terraform's exit code %d\nstderr: %s", args, err, want, stderr)
					}
				}
			}
		})
	}
}

func TestPlanEffects_PlanLineIsTerraforms(t *testing.T) {
	const applied = `resource "terraform_data" "gone" {}
resource "terraform_data" "old" {}
resource "terraform_data" "replaced" {
  triggers_replace = "a"
}
resource "terraform_data" "deleted" {}
resource "terraform_data" "updated" {
  input = "a"
}
output "url" {
  value = "a"
}
`
	const written = `removed {
  from = terraform_data.gone
  lifecycle {
    destroy = false
  }
}
resource "terraform_data" "renamed" {}
moved {
  from = terraform_data.old
  to   = terraform_data.renamed
}
resource "terraform_data" "replaced" {
  triggers_replace = "b"
}
resource "terraform_data" "created" {}
resource "terraform_data" "updated" {
  input = "b"
}
resource "terraform_data" "imported" {}
import {
  to = terraform_data.imported
  id = "abc-123"
}
resource "terraform_data" "changed" {
  input = "a"
}
import {
  to = terraform_data.changed
  id = "def-456"
}
output "url" {
  value = "b"
}
`
	const list = `~ terraform_data.changed
+ terraform_data.created
- terraform_data.deleted
. terraform_data.gone
+. terraform_data.imported
~. terraform_data.renamed
-/+ terraform_data.replaced
~ terraform_data.updated
~ output.url

`
	dir := changedDir(t, applied, written)
	out, _ := terraformIn(t, dir, "plan", "-input=false", "-no-color")
	_, counts, found := strings.Cut(out, "\nPlan: ")
	if !found {
		t.Fatalf("setup: terraform printed no Plan line:\n%s", out)
	}
	counts, _, _ = strings.Cut(counts, "\n")

	stdout, stderr, _ := runTfui("plan", "-project", dir, "-ci")
	if want := list + "Plan: " + counts + "\n"; !strings.HasPrefix(stdout, want) {
		t.Errorf("tfui plan -ci = %q, want it to start with %q\nstderr: %s", stdout, want, stderr)
	}
}

func TestPlan_GivenAFileDeletedOutsideTerraform_ShouldListItOnlyWithRefreshOnly(t *testing.T) {
	dir := copyFixture(t, "dependency-chain")
	applyInDir(t, dir)
	if err := os.Remove(filepath.Join(dir, "out", "independent.txt")); err != nil {
		t.Fatal(err)
	}
	if _, code := terraformIn(t, dir, "plan", "-input=false", "-refresh-only", "-out=refresh.tfplan"); code != 0 {
		t.Fatalf("terraform plan -refresh-only = %d, want 0", code)
	}
	document, _ := terraformIn(t, dir, "show", "-json", "refresh.tfplan")
	loaded := filepath.Join(dir, "plan.json")
	if err := os.WriteFile(loaded, []byte(document), 0o600); err != nil {
		t.Fatal(err)
	}
	// Terraform writes no resource_changes for this normal plan either.
	writeMain(t, dir, `resource "terraform_data" "new" {}`)
	initInDir(t, dir)

	const drift = "- local_file.independent\n\nPlan: 1 changed outside terraform [refresh-only]\n"
	const none = "\nPlan: 0 to add, 0 to change, 0 to destroy.\n"
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"run", []string{"-refresh-only"}, drift},
		{"loaded", []string{"-plan", loaded}, drift},
		{"normal", []string{"-target=local_file.independent"}, none},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, err := runTfui(append([]string{"plan", "-project", dir, "-ci"}, tc.args...)...)

			if stdout != tc.want || err != nil {
				t.Errorf("ended with %v and stdout %q, want exit 0 and %q\nstderr: %s", err, stdout, tc.want, stderr)
			}
		})
	}

	if _, stderr, err := runTfui("apply", "-project", dir, "-ci", "-auto-approve", "-refresh-only"); err != nil {
		t.Fatalf("apply -refresh-only: %v\n%s", err, stderr)
	}
	assertStateEquals(t, dir, []string{"local_file.app_config", "local_file.backup", "local_file.database", "local_file.web_server"})
}

func TestPlan_GivenADeletedFileAndARemovedOutput_ShouldCallOnlyTheRunWithTheFlagRefreshOnly(t *testing.T) {
	const file = `resource "local_file" "web" {
  count    = %s
  filename = "${path.module}/web.txt"
  content  = "plum"
}
`
	dir := changedDir(t, fmt.Sprintf(file, "1")+`output "name" {
  value = one(local_file.web[*].filename)
}
`, fmt.Sprintf(file, "0"))
	if err := os.Remove(filepath.Join(dir, "web.txt")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"normal", nil, "- output.name\n\nPlan: 0 to add, 0 to change, 0 to destroy.\n"},
		{"refresh-only", []string{"-refresh-only"}, "- local_file.web[0]\n- output.name\n\nPlan: 1 changed outside terraform [refresh-only]\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, err := runTfui(append([]string{"plan", "-project", dir, "-ci"}, tc.args...)...)

			if stdout != tc.want || err != nil {
				t.Errorf("ended with %v and stdout %q, want exit 0 and %q\nstderr: %s", err, stdout, tc.want, stderr)
			}
		})
	}
}

func TestPlanEffects_PlanScreenShowsEveryEffect(t *testing.T) {
	const applied = `resource "terraform_data" "gone" {}
resource "terraform_data" "old" {}
output "url" {
  value = "before-url"
}
output "token" {
  value     = "secret-before"
  sensitive = true
}
`
	const written = `removed {
  from = terraform_data.gone
  lifecycle {
    destroy = false
  }
}
resource "terraform_data" "renamed" {}
moved {
  from = terraform_data.old
  to   = terraform_data.renamed
}
resource "terraform_data" "imp" {}
import {
  to = terraform_data.imp
  id = "abc-123"
}
resource "terraform_data" "upd" {
  input = "z"
}
import {
  to = terraform_data.upd
  id = "def-456"
}
output "url" {
  value = "after-url"
}
output "token" {
  value     = "secret-after"
  sensitive = true
}
`
	dir := changedDir(t, applied, written)
	if _, code := terraformIn(t, dir, "plan", "-input=false", "-out=tfplan"); code != 0 {
		t.Fatalf("terraform plan = %d, want 0", code)
	}
	document, code := terraformIn(t, dir, "show", "-json", "tfplan")
	if code != 0 {
		t.Fatalf("terraform show -json = %d, want 0", code)
	}
	if !strings.Contains(document, "secret-after") {
		t.Fatal("setup: want the sensitive value in the plan document")
	}

	work := t.TempDir()
	planFile := filepath.Join(work, "plan.json")
	tapeFile := filepath.Join(work, "effects.tape")
	screen := filepath.Join(work, "screen.txt")
	tape := strings.Join([]string{
		"resize 160 50",
		"wait ready",
		"key p",
		"wait view Changes to Outputs:",
		"assert view . terraform_data.gone (will no longer be managed by Terraform)",
		"assert view ~. terraform_data.renamed (moved from terraform_data.old)",
		"assert view +. terraform_data.imp (imported from abc-123)",
		"assert view ~ terraform_data.upd [low] (imported from def-456)",
		"assert view ~ token",
		"assert view ~ url",
		"assert view Plan: 2 to import, 1 to change, 1 to move, 1 to forget, 2 outputs to change",
		"screenshot " + screen,
	}, "\n") + "\n"
	for path, content := range map[string]string{planFile: document, tapeFile: tape} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	if _, stderr, err := runTfui("-plan", planFile, "-macro", tapeFile); err != nil {
		t.Fatalf("macro: %v\nstderr: %s", err, stderr)
	}
	shown, err := os.ReadFile(screen)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"secret-before", "secret-after", "before-url", "after-url"} {
		if strings.Contains(string(shown), value) {
			t.Errorf("screen shows the output value %q:\n%s", value, shown)
		}
	}
}

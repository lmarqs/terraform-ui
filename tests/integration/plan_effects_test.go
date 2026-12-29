//go:build integration

package integration

import (
	"os"
	"os/exec"
	"path/filepath"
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
		want    int
	}{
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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := changedDir(t, tt.applied, tt.written)

			if _, code := terraformIn(t, dir, "plan", "-input=false", "-detailed-exitcode"); code != tt.want {
				t.Fatalf("terraform plan -detailed-exitcode = %d, want %d", code, tt.want)
			}
			for _, args := range [][]string{
				{"plan", "-project", dir, "-ci"},
				{"plan", "-project", dir, "-ci", "-json"},
			} {
				_, stderr, err := runTfui(args...)
				code := 0
				if err != nil {
					ee, ok := err.(*exec.ExitError)
					if !ok {
						t.Fatalf("tfui %v: %v", args, err)
					}
					code = ee.ExitCode()
				}
				if code != tt.want {
					t.Errorf("tfui %v exit code = %d, want %d\nstderr: %s", args, code, tt.want, stderr)
				}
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
		"assert view Plan: 1 to import, 1 to change, 1 to move, 1 to forget, 2 outputs to change",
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

const keptResource = `terraform {
  required_providers {
    local = {
      source  = "hashicorp/local"
      version = "~> 2.5"
    }
  }
}
resource "terraform_data" "kept" {}
`

// refreshOnlyDir holds the state of a file that was deleted outside terraform, next to
// keptResource.
func refreshOnlyDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeMain(t, dir, keptResource+`resource "local_file" "a" {
  filename = "${path.module}/a.txt"
  content  = "hello"
}
`)
	initInDir(t, dir)
	applyInDir(t, dir)
	if err := os.Remove(filepath.Join(dir, "a.txt")); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestPlan_GivenRefreshOnly_ShouldReportADeletedFile(t *testing.T) {
	dir := refreshOnlyDir(t)
	const want = "Changed outside Terraform:\n- local_file.a\n\nRefresh only: 1 object changed outside Terraform.\n"

	stdout, stderr, err := runTfui("plan", "-project", dir, "-refresh-only", "-ci")
	if !isExitCode(err, 2) || stdout != want {
		t.Errorf("tfui plan -refresh-only = %q, %v; want %q and exit code 2\nstderr: %s", stdout, err, want, stderr)
	}

	stdout, stderr, err = runTfui("plan", "-project", dir, "-refresh-only", "-ci", "-json")
	if !isExitCode(err, 2) || !strings.Contains(stdout, `"resource_drift":[{"address":"local_file.a"`) {
		t.Errorf("tfui plan -refresh-only -json = %q, %v; want terraform's document and exit code 2\nstderr: %s", stdout, err, stderr)
	}
}

func TestPlan_GivenDriftAndANormalPlanWithoutAnyResource_ShouldReportNoChanges(t *testing.T) {
	dir := refreshOnlyDir(t)
	writeMain(t, dir, keptResource)

	if _, code := terraformIn(t, dir, "plan", "-input=false", "-detailed-exitcode", "-target=local_file.a", "-out=normal.tfplan"); code != 0 {
		t.Fatalf("terraform plan -detailed-exitcode = %d, want 0", code)
	}
	document, _ := terraformIn(t, dir, "show", "-json", "normal.tfplan")
	if !strings.Contains(document, `"resource_drift"`) || strings.Contains(document, `"resource_changes"`) {
		t.Fatalf("setup: want drift and no resource_changes:\n%s", document)
	}
	planFile := filepath.Join(dir, "plan.json")
	if err := os.WriteFile(planFile, []byte(document), 0o600); err != nil {
		t.Fatal(err)
	}

	const want = "\nPlan: 0 to add, 0 to change, 0 to destroy.\n"
	for name, args := range map[string][]string{
		"run":    {"plan", "-project", dir, "-ci", "-target=local_file.a"},
		"loaded": {"plan", "-project", dir, "-ci", "-plan", planFile},
	} {
		if stdout, stderr, err := runTfui(args...); err != nil || stdout != want {
			t.Errorf("%s: stdout = %q, %v; want %q and exit code 0\nstderr: %s", name, stdout, err, want, stderr)
		}
		if stdout, stderr, err := runTfui(append(args, "-json")...); err != nil || !strings.Contains(stdout, `"resource_drift"`) {
			t.Errorf("%s -json: stdout = %q, %v; want terraform's document and exit code 0\nstderr: %s", name, stdout, err, stderr)
		}
	}
}

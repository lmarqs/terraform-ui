//go:build integration

package integration

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/config"
)

func configFixtureDir(name string) string {
	return filepath.Join(findProjectRoot(), "tests", "fixtures", "config", name)
}

func loadConfig(t *testing.T, projectDir, dir string) *config.Settings {
	t.Helper()
	settings, err := config.Load(projectDir, dir, nil)
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}
	return settings
}

func TestConfig_NoConfigDir_ShouldReturnNoSettings(t *testing.T) {
	dir := configFixtureDir("no-config")
	if settings := loadConfig(t, dir, dir); settings.Root != nil || settings.Member != nil {
		t.Errorf("settings = %+v, want none without a tfui.hcl", settings)
	}
}

func TestConfig_EmptyConfig_ShouldReturnEmptyRootConfig(t *testing.T) {
	dir := configFixtureDir("empty-config")
	cfg := loadConfig(t, dir, dir).Root
	if cfg.Terraform.Bin != "" {
		t.Errorf("Terraform.Bin = %q, want empty", cfg.Terraform.Bin)
	}
	if len(cfg.Members) != 1 || cfg.Members[0].Path != "." {
		t.Errorf("Members = %v, want single %q member", cfg.Members, ".")
	}
}

func TestConfig_SingleModule_ShouldParseBinary(t *testing.T) {
	dir := configFixtureDir("single-module")
	cfg := loadConfig(t, dir, dir).Root
	if cfg.Terraform.Bin != "terraform" {
		t.Errorf("Terraform.Bin = %q, want %q", cfg.Terraform.Bin, "terraform")
	}
	if len(cfg.Members) != 1 || cfg.Members[0].Path != "." {
		t.Errorf("Members = %v, want single %q member", cfg.Members, ".")
	}
}

func TestConfig_Monorepo_ShouldParseFullConfig(t *testing.T) {
	dir := configFixtureDir("monorepo")
	cfg := loadConfig(t, dir, dir).Root

	if cfg.Terraform.Bin != "terraform" {
		t.Errorf("Terraform.Bin = %q, want %q", cfg.Terraform.Bin, "terraform")
	}
	if len(cfg.Members) != 2 {
		t.Fatalf("Members length = %d, want 2", len(cfg.Members))
	}
	if cfg.Members[0].Path != "modules/vpc" {
		t.Errorf("Members[0].Path = %q, want %q", cfg.Members[0].Path, "modules/vpc")
	}
	if cfg.Defaults.Parallelism != 10 {
		t.Errorf("Defaults.Parallelism = %d, want 10", cfg.Defaults.Parallelism)
	}
}

func TestConfig_Monorepo_ChildConfig_ShouldLoad(t *testing.T) {
	dir := configFixtureDir("monorepo")
	child := loadConfig(t, dir, filepath.Join(dir, "modules", "vpc")).Member

	if len(child.VarFiles) != 1 || child.VarFiles[0] != "base.tfvars" {
		t.Errorf("VarFiles = %v, want [base.tfvars]", child.VarFiles)
	}
	if len(child.Workspaces) != 3 {
		t.Errorf("Workspaces count = %d, want 3", len(child.Workspaces))
	}
}

func TestConfig_Monorepo_ResolveProduction_ShouldConcatenateVarFiles(t *testing.T) {
	dir := configFixtureDir("monorepo")
	settings := loadConfig(t, dir, filepath.Join(dir, "modules", "vpc"))

	resolved := settings.Resolve("production")

	varFiles := resolved.TerraformSettings(config.CommandFlags{}).VarFiles
	expected := []string{"common/tags.tfvars", "base.tfvars", "prod.tfvars"}
	if len(varFiles) != len(expected) {
		t.Fatalf("VarFiles() = %v, want %v", varFiles, expected)
	}
	for i, want := range expected {
		if varFiles[i] != want {
			t.Errorf("VarFiles()[%d] = %q, want %q", i, varFiles[i], want)
		}
	}

	vars := resolved.Vars()
	if vars["environment"] != "prod" {
		t.Errorf("Vars()[environment] = %q, want %q", vars["environment"], "prod")
	}
}

func TestConfig_Monorepo_ResolveDevGlob_ShouldMatchWorkspace(t *testing.T) {
	dir := configFixtureDir("monorepo")
	settings := loadConfig(t, dir, filepath.Join(dir, "modules", "vpc"))

	resolved := settings.Resolve("dev-us-east-1")

	vars := resolved.Vars()
	if vars["environment"] != "dev" {
		t.Errorf("Vars()[environment] = %q, want %q (from dev-* workspace)", vars["environment"], "dev")
	}
}

func TestConfig_LockedFieldViolation_ShouldRejectChildConfig(t *testing.T) {
	dir := configFixtureDir("locked-violation")
	_, err := config.Load(dir, filepath.Join(dir, "modules", "bad"), nil)
	if err == nil || !strings.Contains(err.Error(), "is not allowed in a member's tfui.hcl") {
		t.Fatalf("Load error = %v, want one for the root block of the member", err)
	}
}

func TestConfig_Monorepo_NoChildConfig_ShouldReturnNoMemberSettings(t *testing.T) {
	dir := configFixtureDir("monorepo")
	settings := loadConfig(t, dir, filepath.Join(dir, "modules", "ecs"))
	if settings.Root == nil || settings.Member != nil {
		t.Errorf("settings = %+v, want only the root's for ecs (no child tfui.hcl)", settings)
	}
}

func TestConfig_Monorepo_ResolveStagingWorkspace_ShouldSwitchVarFiles(t *testing.T) {
	dir := configFixtureDir("monorepo")
	settings := loadConfig(t, dir, filepath.Join(dir, "modules", "vpc"))

	prodResolved := settings.Resolve("production")
	stagingResolved := settings.Resolve("staging")

	prodFiles := prodResolved.TerraformSettings(config.CommandFlags{}).VarFiles
	stagingFiles := stagingResolved.TerraformSettings(config.CommandFlags{}).VarFiles

	if prodFiles[2] != "prod.tfvars" {
		t.Errorf("production VarFiles[2] = %q, want prod.tfvars", prodFiles[2])
	}
	if stagingFiles[2] != "staging.tfvars" {
		t.Errorf("staging VarFiles[2] = %q, want staging.tfvars", stagingFiles[2])
	}

	if prodResolved.Vars()["environment"] != "prod" {
		t.Errorf("production env = %q", prodResolved.Vars()["environment"])
	}
	if stagingResolved.Vars()["environment"] != "staging" {
		t.Errorf("staging env = %q", stagingResolved.Vars()["environment"])
	}
}

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	tfexec "github.com/lmarqs/terraform-ui/internal/terraform/exec"
	"github.com/lmarqs/terraform-ui/internal/ui"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// imperativeService builds the terraform service for the commands that execute
// terraform directly instead of activating a plugin through Session
// (force-unlock, workspace). Routing every one of them through here is what
// keeps them from drifting from the other commands: the member directory and
// the plugin's enabled setting are checked exactly as Session does before
// dispatching a plugin.
func imperativeService(session *Session, pluginID string) (sdk.Service, error) {
	svc, _, err := checkedService(session, pluginID)
	return svc, err
}

// configuredService is imperativeService for a command that has a flag for a setting. Its
// settings are flags over those tfui.hcl gives the workspace that is selected now.
func configuredService(session *Session, pluginID string, flags config.LockFlags) (sdk.Service, error) {
	svc, settings, err := checkedService(session, pluginID)
	if err != nil {
		return nil, err
	}
	workspace, err := svc.Workspace(context.Background())
	if err != nil {
		return nil, ui.UnknownWorkspaceError(effectiveWorkDir(session.cfg), err)
	}
	return svc.WithSettings(settings.Resolve(workspace).TerraformSettings(flags)), nil
}

func checkedService(session *Session, pluginID string) (sdk.Service, *config.Settings, error) {
	if err := session.validatePlugin(pluginID); err != nil {
		return nil, nil, err
	}
	workDir := effectiveWorkDir(session.cfg)
	settings, err := session.loadSettings(workDir)
	if err != nil {
		return nil, nil, err
	}
	return tfexec.NewExecService(workDir, session.cfg.TerraformBinary(), nil), settings, nil
}

// validateDir checks the directory the run starts in, before terraform.
func (s *Session) validateDir() error {
	if s.cfg.Chdir != "" {
		return validateChdir(s.cfg)
	}
	return nil
}

func validateChdir(cfg config.Config) error {
	place, _ := cfg.Start()
	dir := place.Dir

	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("chdir %q not found (resolved to %s)", cfg.Chdir, dir)
	}
	if !info.IsDir() {
		return fmt.Errorf("chdir %q is not a directory (resolved to %s)", cfg.Chdir, dir)
	}
	if !config.HasTerraformFiles(dir) {
		return fmt.Errorf("chdir %q has no .tf files (resolved to %s)", cfg.Chdir, dir)
	}
	return nil
}

func resolveProjectDir(project string) string {
	dir := project

	if dir == "" || dir == "." {
		dir = "."
	} else {
		base := filepath.Base(dir)
		if strings.EqualFold(base, config.HCLConfigFileName) {
			dir = filepath.Dir(dir)
		} else if info, err := os.Stat(dir); err == nil && !info.IsDir() {
			dir = filepath.Dir(dir)
		}
	}

	abs, err := filepath.Abs(dir)
	if err != nil {
		return dir
	}
	return abs
}

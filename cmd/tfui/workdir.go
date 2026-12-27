package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lmarqs/terraform-ui/internal/config"
	tfexec "github.com/lmarqs/terraform-ui/internal/terraform/exec"
)

func effectiveWorkDir(cfg config.Config) string {
	if cfg.Chdir != "" {
		return filepath.Join(cfg.Dir, cfg.Chdir)
	}
	return cfg.WorkingDir()
}

// imperativeService builds the terraform service for the commands that execute
// terraform directly instead of activating a plugin through Session
// (force-unlock, workspace). Routing every one of them through here is what
// keeps them from drifting from the other commands: the member directory and
// the plugin's enabled setting are checked exactly as Session does before
// dispatching a plugin.
func imperativeService(session *Session, pluginID string) (*tfexec.ExecService, error) {
	if err := session.validatePlugin(pluginID); err != nil {
		return nil, err
	}
	cfg := session.cfg
	workDir := effectiveWorkDir(cfg)
	if session.rootCfg != nil {
		if _, err := config.LoadMember(cfg.Dir, workDir); err != nil {
			return nil, err
		}
	}
	return tfexec.NewExecService(workDir, cfg.TerraformBinary(), nil), nil
}

// validateDir checks the directory the run starts in, before terraform.
func (s *Session) validateDir() error {
	if s.cfg.Chdir != "" {
		if err := validateChdir(s.cfg); err != nil {
			return err
		}
	}
	if dir := effectiveWorkDir(s.cfg); s.rootCfg == nil && config.HasConfigFile(dir) {
		return fmt.Errorf("%s is not read: a member's file is only read in a project with a root tfui.hcl\n\n"+
			"hint: create %s; an empty file is enough",
			filepath.Join(dir, config.HCLConfigFileName), filepath.Join(s.cfg.Dir, config.HCLConfigFileName))
	}
	return nil
}

func validateChdir(cfg config.Config) error {
	dir := filepath.Join(cfg.Dir, cfg.Chdir)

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

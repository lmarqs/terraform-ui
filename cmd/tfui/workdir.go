package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	tfexec "github.com/lmarqs/terraform-ui/internal/terraform/exec"
)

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
	place, _ := session.cfg.Start()
	if _, err := session.loadSettings(place.Dir); err != nil {
		return nil, err
	}
	return session.execService(nil)
}

// execService builds the service that runs terraform in the directory the run starts
// in. It asks CheckEnv here, although every terraform command does, because a session
// that only shows a -plan or -state file may start none.
func (s *Session) execService(cache *terraform.ServiceCache) (*tfexec.ExecService, error) {
	if err := tfexec.CheckEnv(); err != nil {
		return nil, err
	}
	place, _ := s.cfg.Start()
	return tfexec.NewExecService(place.Dir, s.cfg.TerraformBinary(), cache), nil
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

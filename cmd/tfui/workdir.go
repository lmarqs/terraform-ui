package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/internal/ui"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// directService is the service of a command that runs terraform itself instead of
// activating a plugin through Session (force-unlock, workspace).
type directService struct {
	sdk.Service
	session  *Session
	recorder *terraform.MacroService // nil when terraform runs
}

// report ends a command that changed something: it prints what a recording session
// recorded, or says what was done.
func (d *directService) report(format string, args ...any) error {
	if d.recorder != nil {
		return d.session.emitRecorded(d.recorder)
	}
	fmt.Fprintf(os.Stderr, format, args...)
	return nil
}

// imperativeService builds the directService of a command. Routing every one of them
// through here is what keeps them from drifting from the other commands: the backend,
// the member directory and the plugin's enabled setting are chosen and checked exactly
// as Session does before dispatching a plugin.
func imperativeService(session *Session, pluginID string) (*directService, error) {
	svc, _, err := checkedService(session, pluginID)
	return svc, err
}

// configuredService is imperativeService for a command that has a flag for a setting. Its
// settings are flags over those tfui.hcl gives the workspace that is selected now.
func configuredService(session *Session, pluginID string, flags config.CommandFlags) (*directService, error) {
	svc, settings, err := checkedService(session, pluginID)
	if err != nil {
		return nil, err
	}
	workspace, err := svc.Workspace(context.Background())
	if err != nil {
		place, _ := session.cfg.Start()
		return nil, ui.UnknownWorkspaceError(place.Dir, err)
	}
	svc.Service = svc.WithSettings(settings.Resolve(workspace).TerraformSettings(flags))
	return svc, nil
}

func checkedService(session *Session, pluginID string) (*directService, *config.Settings, error) {
	if err := session.validatePlugin(pluginID); err != nil {
		return nil, nil, err
	}
	place, _ := session.cfg.Start()
	settings, err := session.loadSettings(place.Dir)
	if err != nil {
		return nil, nil, err
	}
	tape, err := session.macro.LoadTape()
	if err != nil {
		return nil, nil, err
	}
	if len(tape) > 0 {
		session.effects.WriteStderr([]byte("Note: the tape is not played, because this command has no screen\n"))
	}
	svc, recorder, err := session.backend(nil)
	if err != nil {
		return nil, nil, err
	}
	return &directService{Service: svc, session: session, recorder: recorder}, settings, nil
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

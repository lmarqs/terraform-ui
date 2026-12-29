package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/internal/ui"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// directService is the service of a command that runs terraform itself instead of
// activating a plugin through Session (force-unlock, workspace, output NAME, state VERB).
type directService struct {
	sdk.Service
	session  *Session
	recorder *terraform.MacroService // nil when terraform runs
	settings *config.Settings
	command  string // of terraform, such as "workspace new"
	flags    sdk.TypedFlags
	// terraformHasTerminal is set when terraform asks its question there itself.
	terraformHasTerminal bool
}

// run calls operation, after reading the settings of a command that has flags for them,
// and waits for the terraform they start. Then it calls output, unless a signal arrived or
// operation failed. The guard watches until output returns, because a reader that stopped
// can block it. After a signal, run returns the signal's exit code.
func (d *directService) run(operation func(context.Context) error, output func() error) error {
	guard, stop := startInterruptGuard(d.Service, d.session.effects.Stderr, func() {})
	d.session.guard = guard
	defer stop()
	if d.terraformHasTerminal {
		guard.terraformHasTerminal, guard.ownProcessGroup = true, false
	}
	signalled := make(chan struct{})
	guard.Watch(func() { close(signalled) })

	// The guard cancels what the service runs; cancelling this context as well would
	// interrupt a terraform that the terminal has interrupted.
	ctx := context.Background()
	var unready, failure error
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		if unready = d.readSettings(ctx); unready != nil {
			return
		}
		if err := operation(ctx); err != nil {
			failure = fmt.Errorf("%s failed: %w", d.command, err)
			var exit *exec.ExitError
			if d.terraformHasTerminal && errors.As(err, &exit) {
				failure = &exitError{exit.ExitCode()} // terraform has said why
			}
		}
	}()
	select {
	case <-ended:
	case <-signalled:
	}
	sig, _ := guard.Finish(false)
	<-ended
	if sig != nil {
		_, message := exitStatus(failure)
		d.session.effects.WriteStderr([]byte(message))
		return &exitError{code: interruptExitCode(sig)}
	}
	if unready != nil {
		return unready
	}
	if failure != nil {
		return failure
	}
	return output()
}

// readSettings gives the service the command's flags. A command that has flags for the
// settings of tfui.hcl gets those of the workspace that is selected now before them.
func (d *directService) readSettings(ctx context.Context) error {
	if !terraform.TakesSettings(d.command) {
		d.Service = d.WithSettings(sdk.TerraformSettings{Typed: d.flags})
		return nil
	}
	workspace, err := d.Workspace(ctx)
	if err != nil {
		place, _ := d.session.cfg.Start()
		return ui.UnknownWorkspaceError(place.Dir, err)
	}
	d.Service = d.WithSettings(d.settings.Resolve(workspace).TerraformSettings(d.flags))
	return nil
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
func imperativeService(session *Session, pluginID, command string, typed sdk.TypedFlags) (*directService, error) {
	if err := session.validatePlugin(pluginID); err != nil {
		return nil, err
	}
	place, _ := session.cfg.Start()
	settings, err := session.loadSettings(place.Dir)
	if err != nil {
		return nil, err
	}
	tape, err := session.macro.LoadTape()
	if err != nil {
		return nil, err
	}
	if len(tape) > 0 {
		session.effects.WriteStderr([]byte("Note: the tape is not played, because this command has no screen\n"))
	}
	svc, recorder := session.backend(nil)
	return &directService{
		Service: svc, session: session, recorder: recorder, settings: settings, command: command, flags: session.terraformArgs(typed),
	}, nil
}

// printAnswer prints what terraform answers to command with args and the arguments after --.
func printAnswer(session *Session, pluginID, command string, args []string) error {
	svc, err := imperativeService(session, pluginID, command, nil)
	if err != nil {
		return err
	}
	var printed []byte
	return svc.run(func(ctx context.Context) (err error) {
		printed, err = svc.Passthrough(ctx, strings.Fields(command), append(args, session.cfg.ExtraArgs...), false)
		return err
	}, func() error {
		session.effects.WriteStdout(printed)
		return session.emitRecorded(svc.recorder)
	})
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

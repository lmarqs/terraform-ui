package exec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-exec/tfexec"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// Workspace returns the current workspace name. A blank answer is an error: the settings
// to use depend on the name.
func (s *ExecService) Workspace(ctx context.Context) (string, error) {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	stdout, err := s.runArgs(ctx, nil, "workspace", "show", "-no-color")
	if err != nil {
		return "", fmt.Errorf("getting current workspace: %w", err)
	}
	workspace := string(bytes.TrimSpace(stdout))
	if workspace == "" {
		return "", errors.New("getting current workspace: terraform workspace show printed no name")
	}

	return workspace, nil
}

// WorkspaceList returns all workspace names.
func (s *ExecService) WorkspaceList(ctx context.Context) ([]string, error) {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	stdout, err := s.runArgs(ctx, nil, "workspace", "list", "-no-color")
	if err != nil {
		return nil, fmt.Errorf("listing workspaces: %w", err)
	}

	workspaces := []string{}
	for line := range strings.Lines(string(stdout)) {
		// The selected workspace is marked with "* ".
		if name := strings.TrimSpace(strings.TrimPrefix(line, "*")); name != "" {
			workspaces = append(workspaces, name)
		}
	}
	return workspaces, nil
}

// WorkspaceSelect switches to the specified workspace.
func (s *ExecService) WorkspaceSelect(ctx context.Context, name string) error {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	tf, err := s.newTerraform()
	if err != nil {
		return fmt.Errorf("selecting workspace: %w", err)
	}

	err = tf.run(ctx, func(ctx context.Context, tf *tfexec.Terraform) error {
		return tf.WorkspaceSelect(ctx, name)
	})
	if err != nil {
		return fmt.Errorf("selecting workspace %q: %w", name, err)
	}
	s.cache.InvalidateAll()
	return nil
}

// WorkspaceNew creates a new workspace and switches to it.
func (s *ExecService) WorkspaceNew(ctx context.Context, name string) error {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	if _, err := s.runArgs(ctx, nil, s.workspaceArgs("new", name)...); err != nil {
		return fmt.Errorf("creating workspace %q: %w", name, err)
	}
	return nil
}

// WorkspaceDelete deletes the specified workspace.
func (s *ExecService) WorkspaceDelete(ctx context.Context, name string, opts sdk.WorkspaceDeleteOptions) error {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	var flags []string
	if opts.Force {
		flags = append(flags, "-force")
	}

	if _, err := s.runArgs(ctx, nil, s.workspaceArgs("delete", name, flags...)...); err != nil {
		return fmt.Errorf("deleting workspace %q: %w", name, err)
	}
	return nil
}

// terraform-exec would leave out -lock=true and -lock-timeout=0s, and
// TF_CLI_ARGS_workspace_new or _delete would then win.
func (s *ExecService) workspaceArgs(verb, name string, flags ...string) []string {
	settingFlags := terraform.SettingFlags("workspace "+verb, s.settings)
	return slices.Concat([]string{"workspace", verb, "-no-color"}, flags, settingFlags, []string{name})
}

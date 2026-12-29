package exec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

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
	if err := s.change(ctx, terraform.WorkspaceSelectCommand(s.settings, name)); err != nil {
		return fmt.Errorf("selecting workspace %q: %w", name, err)
	}
	s.cache.InvalidateAll()
	return nil
}

// WorkspaceNew creates a new workspace and switches to it.
func (s *ExecService) WorkspaceNew(ctx context.Context, name string) error {
	if err := s.change(ctx, terraform.WorkspaceNewCommand(s.settings, name)); err != nil {
		return fmt.Errorf("creating workspace %q: %w", name, err)
	}
	return nil
}

// WorkspaceDelete deletes the specified workspace.
func (s *ExecService) WorkspaceDelete(ctx context.Context, name string, opts sdk.WorkspaceDeleteOptions) error {
	if err := s.change(ctx, terraform.WorkspaceDeleteCommand(s.settings, name, opts)); err != nil {
		return fmt.Errorf("deleting workspace %q: %w", name, err)
	}
	return nil
}

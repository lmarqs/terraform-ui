package exec

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-exec/tfexec"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// Workspace returns the current workspace name.
func (s *ExecService) Workspace(ctx context.Context) (string, error) {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	tf, err := s.newTerraform()
	if err != nil {
		return "", fmt.Errorf("getting workspace: %w", err)
	}

	var workspace string
	err = tf.run(ctx, func(ctx context.Context, tf *tfexec.Terraform) error {
		var err error
		workspace, err = tf.WorkspaceShow(ctx)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("getting current workspace: %w", err)
	}

	return workspace, nil
}

// WorkspaceList returns all workspace names.
func (s *ExecService) WorkspaceList(ctx context.Context) ([]string, error) {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	tf, err := s.newTerraform()
	if err != nil {
		return nil, fmt.Errorf("listing workspaces: %w", err)
	}

	var workspaces []string
	var current string
	err = tf.run(ctx, func(ctx context.Context, tf *tfexec.Terraform) error {
		var err error
		workspaces, current, err = tf.WorkspaceList(ctx)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("listing workspaces: %w", err)
	}

	// Ensure the current workspace is included in the list
	found := false
	for _, ws := range workspaces {
		if ws == current {
			found = true
			break
		}
	}
	if !found {
		workspaces = append(workspaces, current)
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
func (s *ExecService) WorkspaceNew(ctx context.Context, name string, opts sdk.WorkspaceNewOptions) error {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	tf, err := s.newTerraform()
	if err != nil {
		return fmt.Errorf("creating workspace: %w", err)
	}

	var tfOpts []tfexec.WorkspaceNewCmdOption
	switch opts.Lock {
	case sdk.LockEnabled:
		tfOpts = append(tfOpts, tfexec.Lock(true))
	case sdk.LockDisabled:
		tfOpts = append(tfOpts, tfexec.Lock(false))
	case sdk.LockDefault:
	}
	if opts.LockTimeout != "" {
		tfOpts = append(tfOpts, tfexec.LockTimeout(string(opts.LockTimeout)))
	}

	err = tf.run(ctx, func(ctx context.Context, tf *tfexec.Terraform) error {
		return tf.WorkspaceNew(ctx, name, tfOpts...)
	})
	if err != nil {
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
	tf, err := s.newTerraform()
	if err != nil {
		return fmt.Errorf("deleting workspace: %w", err)
	}

	var tfOpts []tfexec.WorkspaceDeleteCmdOption
	if opts.Force {
		tfOpts = append(tfOpts, tfexec.Force(true))
	}
	switch opts.Lock {
	case sdk.LockEnabled:
		tfOpts = append(tfOpts, tfexec.Lock(true))
	case sdk.LockDisabled:
		tfOpts = append(tfOpts, tfexec.Lock(false))
	case sdk.LockDefault:
	}
	if opts.LockTimeout != "" {
		tfOpts = append(tfOpts, tfexec.LockTimeout(string(opts.LockTimeout)))
	}

	err = tf.run(ctx, func(ctx context.Context, tf *tfexec.Terraform) error {
		return tf.WorkspaceDelete(ctx, name, tfOpts...)
	})
	if err != nil {
		return fmt.Errorf("deleting workspace %q: %w", name, err)
	}
	return nil
}

package exec

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-exec/tfexec"
	"github.com/lmarqs/terraform-ui/internal/logging"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// StateList returns all resources in the current state.
func (s *ExecService) StateList(ctx context.Context, opts ...sdk.StateListOption) ([]sdk.Resource, error) {
	cfg := sdk.ApplyStateListOptions(opts)
	if cfg.ShouldSkipCache() {
		s.cache.InvalidateState()
	} else if resources, ok := s.cache.GetResources(); ok {
		return resources, nil
	}

	state, err := s.loadState(ctx)
	if err != nil {
		return nil, err
	}

	if state == nil || state.Values == nil {
		return []sdk.Resource{}, nil
	}

	resources := terraform.ParseStateResources(state.Values.RootModule)
	return resources, nil
}

// Show returns detailed information about a specific resource.
// Sensitive attribute values are redacted before returning, except the one of reveal.
func (s *ExecService) Show(ctx context.Context, address, reveal string) (sdk.ResourceDetail, error) {
	state, err := s.loadState(ctx)
	if err != nil {
		return sdk.ResourceDetail{}, err
	}
	return terraform.ShowResourceJSON(state, address, reveal)
}

// StateRm removes a resource from state.
func (s *ExecService) StateRm(ctx context.Context, address string) error {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	logging.Logger().Debug("terraform.exec", "cmd", "state rm", "dir", s.workingDir, "address", address)
	start := time.Now()

	tf, err := s.newTerraform()
	if err != nil {
		return fmt.Errorf("removing from state: %w", err)
	}

	rmOpts := settingOptions[tfexec.StateRmCmdOption](s.settings)
	if s.statePath != "" {
		rmOpts = append(rmOpts, tfexec.State(s.statePath)) //nolint:staticcheck // required for integration tests with custom state paths
	}
	err = tf.run(ctx, func(ctx context.Context, tf *tfexec.Terraform) error {
		return tf.StateRm(ctx, address, rmOpts...)
	})
	if err != nil {
		logging.Logger().Debug("terraform.result", "cmd", "state rm", "error", err.Error(), "duration", time.Since(start).String())
		return fmt.Errorf("removing %q from state: %w", address, err)
	}

	s.cache.InvalidateState()
	logging.Logger().Debug("terraform.result", "cmd", "state rm", "duration", time.Since(start).String())
	return nil
}

// StateMove moves a resource in state.
func (s *ExecService) StateMove(ctx context.Context, source, dest string) error {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	logging.Logger().Debug("terraform.exec", "cmd", "state mv", "dir", s.workingDir, "source", source)
	start := time.Now()

	tf, err := s.newTerraform()
	if err != nil {
		return fmt.Errorf("moving state: %w", err)
	}

	mvOpts := settingOptions[tfexec.StateMvCmdOption](s.settings)
	if s.statePath != "" {
		mvOpts = append(mvOpts, tfexec.State(s.statePath)) //nolint:staticcheck // required for integration tests with custom state paths
	}
	err = tf.run(ctx, func(ctx context.Context, tf *tfexec.Terraform) error {
		return tf.StateMv(ctx, source, dest, mvOpts...)
	})
	if err != nil {
		logging.Logger().Debug("terraform.result", "cmd", "state mv", "error", failureWithoutOutput(err), "duration", time.Since(start).String())
		return fmt.Errorf("moving %q to %q: %w", source, dest, err)
	}

	s.cache.InvalidateState()
	logging.Logger().Debug("terraform.result", "cmd", "state mv", "duration", time.Since(start).String())
	return nil
}

// Import imports an existing resource into state.
func (s *ExecService) Import(ctx context.Context, address, id string) error {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	logging.Logger().Debug("terraform.exec", "cmd", "import", "dir", s.workingDir)
	start := time.Now()

	tf, err := s.newTerraform()
	if err != nil {
		return fmt.Errorf("importing resource: %w", err)
	}

	importOpts := settingOptions[tfexec.ImportOption](s.settings)
	if s.statePath != "" {
		importOpts = append(importOpts, tfexec.State(s.statePath)) //nolint:staticcheck // required for integration tests with custom state paths
	}
	err = tf.run(ctx, func(ctx context.Context, tf *tfexec.Terraform) error {
		return tf.Import(ctx, address, id, importOpts...)
	})
	if err != nil {
		logging.Logger().Debug("terraform.result", "cmd", "import", "error", failureWithoutOutput(err), "duration", time.Since(start).String())
		return fmt.Errorf("importing %q with id %q: %w", address, id, err)
	}

	s.cache.InvalidateState()
	logging.Logger().Debug("terraform.result", "cmd", "import", "duration", time.Since(start).String())
	return nil
}

// Taint marks a resource for recreation.
// Note: terraform taint is deprecated in newer versions of Terraform in favor of
// using -replace with plan/apply. terraform-exec still supports the command.
func (s *ExecService) Taint(ctx context.Context, address string) error {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	logging.Logger().Debug("terraform.exec", "cmd", "taint", "dir", s.workingDir, "address", address)
	start := time.Now()

	tf, err := s.newTerraform()
	if err != nil {
		return fmt.Errorf("tainting resource: %w", err)
	}

	taintOpts := settingOptions[tfexec.TaintOption](s.settings)
	if s.statePath != "" {
		taintOpts = append(taintOpts, tfexec.State(s.statePath)) //nolint:staticcheck // required for integration tests with custom state paths
	}
	err = tf.run(ctx, func(ctx context.Context, tf *tfexec.Terraform) error {
		return tf.Taint(ctx, address, taintOpts...)
	})
	if err != nil {
		logging.Logger().Debug("terraform.result", "cmd", "taint", "error", err.Error(), "duration", time.Since(start).String())
		return fmt.Errorf("tainting %q: %w", address, err)
	}

	s.cache.InvalidateState()
	logging.Logger().Debug("terraform.result", "cmd", "taint", "duration", time.Since(start).String())
	return nil
}

// Untaint removes taint from a resource.
// Note: terraform untaint is deprecated in newer versions of Terraform.
func (s *ExecService) Untaint(ctx context.Context, address string) error {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	logging.Logger().Debug("terraform.exec", "cmd", "untaint", "dir", s.workingDir, "address", address)
	start := time.Now()

	tf, err := s.newTerraform()
	if err != nil {
		return fmt.Errorf("untainting resource: %w", err)
	}

	untaintOpts := settingOptions[tfexec.UntaintOption](s.settings)
	if s.statePath != "" {
		untaintOpts = append(untaintOpts, tfexec.State(s.statePath)) //nolint:staticcheck // required for integration tests with custom state paths
	}
	err = tf.run(ctx, func(ctx context.Context, tf *tfexec.Terraform) error {
		return tf.Untaint(ctx, address, untaintOpts...)
	})
	if err != nil {
		logging.Logger().Debug("terraform.result", "cmd", "untaint", "error", err.Error(), "duration", time.Since(start).String())
		return fmt.Errorf("untainting %q: %w", address, err)
	}

	s.cache.InvalidateState()
	logging.Logger().Debug("terraform.result", "cmd", "untaint", "duration", time.Since(start).String())
	return nil
}

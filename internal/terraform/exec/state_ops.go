package exec

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/lmarqs/terraform-ui/internal/logging"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// StateList returns all resources in the current state.
func (s *ExecService) StateList(ctx context.Context, opts ...sdk.StateListOption) ([]sdk.Resource, error) {
	cfg := sdk.ApplyStateListOptions(opts)
	if cfg.ShouldSkipCache() {
		s.cache.InvalidateState()
	}
	if resources, _, ok, err := s.cache.State(); ok {
		return resources, err
	}
	resources, _, err := s.fetchState(ctx)
	return resources, err
}

// Show returns detailed information about a specific resource.
func (s *ExecService) Show(ctx context.Context, key sdk.InstanceKey) (sdk.ResourceDetail, error) {
	state, err := s.loadState(ctx)
	if err != nil {
		return sdk.ResourceDetail{}, err
	}
	return terraform.ShowResourceJSON(state, key)
}

// StateRm removes a resource from state.
func (s *ExecService) StateRm(ctx context.Context, address string) error {
	if err := s.change(ctx, terraform.StateRmCommand(s.settings, address)); err != nil {
		return fmt.Errorf("removing %q from state: %w", address, err)
	}
	s.cache.InvalidateState()
	return nil
}

// StateMove moves a resource in state.
func (s *ExecService) StateMove(ctx context.Context, source, dest string) error {
	if err := s.change(ctx, terraform.StateMoveCommand(s.settings, source, dest)); err != nil {
		return fmt.Errorf("moving %q to %q: %w", source, dest, err)
	}
	s.cache.InvalidateState()
	return nil
}

// Import imports an existing resource into state.
func (s *ExecService) Import(ctx context.Context, address, id string) error {
	// Terraform would ask for a variable without a value, and nobody can answer it.
	if err := s.change(ctx, terraform.ImportCommand(s.settings, address, id), "-input=false"); err != nil {
		return fmt.Errorf("importing %q with id %q: %w", address, id, err)
	}
	s.cache.InvalidateState()
	return nil
}

// Taint marks a resource for recreation.
func (s *ExecService) Taint(ctx context.Context, address string) error {
	if err := s.change(ctx, terraform.TaintCommand(s.settings, address)); err != nil {
		return fmt.Errorf("tainting %q: %w", address, err)
	}
	s.cache.InvalidateState()
	return nil
}

// Untaint removes taint from a resource.
func (s *ExecService) Untaint(ctx context.Context, address string) error {
	if err := s.change(ctx, terraform.UntaintCommand(s.settings, address)); err != nil {
		return fmt.Errorf("untainting %q: %w", address, err)
	}
	s.cache.InvalidateState()
	return nil
}

// change runs a command that changes the state or the workspace, with runFlags ahead of
// its own flags.
func (s *ExecService) change(ctx context.Context, command sdk.Command, runFlags ...string) error {
	return s.exclusively(ctx, command.Verb, func(ctx context.Context) error {
		_, err := s.runArgs(ctx, nil, arguments(command, runFlags...)...)
		return err
	})
}

// arguments returns those of command for a run whose output tfui reads.
func arguments(command sdk.Command, runFlags ...string) []string {
	return slices.Concat(strings.Fields(command.Verb), []string{"-no-color"}, runFlags, command.Flags, command.Args)
}

// exclusively calls run while no other command runs in the directory. Its log leaves out
// the arguments of the command, which the user can have typed.
func (s *ExecService) exclusively(ctx context.Context, verb string, run func(context.Context) error) error {
	ctx, done := s.runs.Track(ctx)
	defer done()
	s.dirLock.Acquire(s.workingDir)
	defer s.dirLock.Release(s.workingDir)
	logging.Logger().Debug("terraform.exec", "cmd", verb, "dir", s.workingDir)
	start := time.Now()

	if err := run(ctx); err != nil {
		logging.Logger().Debug("terraform.result", "cmd", verb, "error", failureWithoutOutput(err), "duration", time.Since(start).String())
		return err
	}

	logging.Logger().Debug("terraform.result", "cmd", verb, "duration", time.Since(start).String())
	return nil
}

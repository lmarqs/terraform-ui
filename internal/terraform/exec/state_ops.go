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

// StateRm removes the addresses from state in one command.
func (s *ExecService) StateRm(ctx context.Context, addresses ...string) (string, error) {
	answer, err := s.changeAnswer(ctx, terraform.StateRmCommand(s.settings, addresses...))
	if err != nil {
		return "", fmt.Errorf("removing %s from state: %w", sdk.NameOrCount(addresses), err)
	}
	lines := strings.Split(strings.TrimSpace(string(answer)), "\n")
	return lines[len(lines)-1], nil
}

// StateMove moves a resource in state.
func (s *ExecService) StateMove(ctx context.Context, source, dest string) error {
	if err := s.change(ctx, terraform.StateMoveCommand(s.settings, source, dest)); err != nil {
		return fmt.Errorf("moving %q to %q: %w", source, dest, err)
	}
	return nil
}

// Import imports an existing resource into state.
func (s *ExecService) Import(ctx context.Context, address, id string) error {
	// Terraform would ask for a variable without a value, and nobody can answer it.
	if err := s.change(ctx, terraform.ImportCommand(s.settings, address, id), "-input=false"); err != nil {
		return fmt.Errorf("importing %q with id %q: %w", address, id, err)
	}
	return nil
}

// Taint marks a resource for recreation.
func (s *ExecService) Taint(ctx context.Context, address string) error {
	if err := s.change(ctx, terraform.TaintCommand(s.settings, address)); err != nil {
		return fmt.Errorf("tainting %q: %w", address, err)
	}
	return nil
}

// Untaint removes taint from a resource.
func (s *ExecService) Untaint(ctx context.Context, address string) error {
	if err := s.change(ctx, terraform.UntaintCommand(s.settings, address)); err != nil {
		return fmt.Errorf("untainting %q: %w", address, err)
	}
	return nil
}

// change runs a command that changes the state or the workspace, with runFlags ahead of
// its own flags.
func (s *ExecService) change(ctx context.Context, command sdk.Command, runFlags ...string) error {
	_, err := s.changeAnswer(ctx, command, runFlags...)
	return err
}

// changeAnswer is change for a command whose answer the user reads.
func (s *ExecService) changeAnswer(ctx context.Context, command sdk.Command, runFlags ...string) (answer []byte, err error) {
	defer s.cache.InvalidateState() // a command that fails can have changed the state too
	err = s.logged(ctx, command.Verb, func(ctx context.Context) (err error) {
		answer, err = s.runArgs(ctx, nil, arguments(command, runFlags...)...)
		return err
	})
	return answer, err
}

// arguments returns those of command for a run whose output tfui reads.
func arguments(command sdk.Command, runFlags ...string) []string {
	return slices.Concat(strings.Fields(command.Verb), []string{"-no-color"}, runFlags, command.Flags, command.Args)
}

// logged calls run and logs how it went, without the arguments of the command, which the
// user can have typed.
func (s *ExecService) logged(ctx context.Context, verb string, run func(context.Context) error) error {
	ctx, done := s.runs.Track(ctx)
	defer done()
	logging.Logger().Debug("terraform.exec", "cmd", verb, "dir", s.workingDir)
	start := time.Now()

	if err := run(ctx); err != nil {
		logging.Logger().Debug("terraform.result", "cmd", verb, "error", failureWithoutOutput(err), "duration", time.Since(start).String())
		return err
	}

	logging.Logger().Debug("terraform.result", "cmd", verb, "duration", time.Since(start).String())
	return nil
}

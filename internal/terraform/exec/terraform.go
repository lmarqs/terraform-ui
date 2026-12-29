package exec

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"sync"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// sharedWriter returns a writer to w for terraform's stdout and stderr, which are read at
// the same time. Without w it discards them.
func sharedWriter(w io.Writer) io.Writer {
	if w == nil {
		return io.Discard
	}
	return &lockedWriter{w: w}
}

type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// withStderr keeps terraform's text off the first line, the only one the log takes.
func withStderr(err error, stderr *bytes.Buffer) error {
	return fmt.Errorf("%w\n%s", err, stderr)
}

func firstSetLogLevelVariable() string {
	for _, name := range []string{"TF_LOG", "TF_LOG_CORE", "TF_LOG_PROVIDER"} {
		if os.Getenv(name) != "" {
			return name
		}
	}
	return ""
}

// runArgs runs terraform with args and copies its output to w, when there is one. It
// returns terraform's stdout, also when terraform fails; the error then holds its exit
// status and stderr. A cancel interrupts terraform and waits for it to stop on its own.
func (s *ExecService) runArgs(ctx context.Context, w io.Writer, args ...string) ([]byte, error) {
	binary, err := s.binary()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir = s.workingDir
	cmd.Env = terraformEnv()
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	setOwnProcessGroup(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	output := sharedWriter(w)
	var answer, failure bytes.Buffer
	var reads sync.WaitGroup
	reads.Go(func() { copyLines(io.MultiWriter(&answer, output), stdout) })
	reads.Go(func() { copyLines(io.MultiWriter(&failure, output), stderr) })
	reads.Wait() // Wait closes the pipes
	err = cmd.Wait()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return answer.Bytes(), nil
	case ctx.Err() == nil:
		return answer.Bytes(), withStderr(err, &failure)
	case errors.As(err, &exit):
		return answer.Bytes(), withStderr(cancelledExit{ExitError: exit, cancellation: ctx.Err()}, &failure)
	default:
		return nil, ctx.Err()
	}
}

// runOnTerminal runs command with the stdin, stdout, stderr and process group of tfui, as
// if the user had started terraform.
func (s *ExecService) runOnTerminal(ctx context.Context, command sdk.Command) error {
	binary, err := s.binary()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, binary, slices.Concat([]string{command.Verb}, command.Flags, command.Args)...)
	cmd.Dir = s.workingDir
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// runJSON is runArgs for a command that prints JSON. A blank answer is an error.
func (s *ExecService) runJSON(ctx context.Context, args ...string) ([]byte, error) {
	data, err := s.runArgs(ctx, nil, args...)
	if err != nil {
		return data, fmt.Errorf("terraform %s: %w", args[0], err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, fmt.Errorf("terraform %s printed no JSON", args[0])
	}
	return data, nil
}

// cancelledExit is the failure of a cancelled terraform. It matches the cancellation too,
// and unwraps to the exit status, so that rootCause finds it.
type cancelledExit struct {
	*exec.ExitError
	cancellation error
}

func (e cancelledExit) Is(target error) bool { return target == e.cancellation }
func (e cancelledExit) Unwrap() error        { return e.ExitError }

// These versions refuse variables with a saved plan, and have no ephemeral variables,
// whose values newer ones need again at apply.
var refusingVersion = regexp.MustCompile(`(?m)^(?:Terraform v(?:0|1\.[0-9])\.|OpenTofu v1\.(?:[0-9]|10)\.)`)

// knownToRefuseVariablesWithPlan is false when the version cannot be read. Its error is
// only ever a cancellation.
func (s *ExecService) knownToRefuseVariablesWithPlan(ctx context.Context) (bool, error) {
	version, err := s.runArgs(ctx, nil, "version")
	if errors.Is(err, context.Canceled) {
		return false, err
	}
	return err == nil && refusingVersion.Match(version), nil
}

// copyLines writes each line whole, so the lines of two streams do not mix. It reads r
// to its end even when w fails: terraform would block on a full pipe.
func copyLines(w io.Writer, r io.Reader) {
	lines := bufio.NewReader(r)
	for {
		line, err := lines.ReadBytes('\n')
		if len(line) > 0 {
			_, _ = w.Write(line)
		}
		if err != nil {
			return
		}
	}
}

// Without TF_LOG_PATH, blank levels keep terraform's log out of its stderr.
func terraformEnv() []string {
	env := append(os.Environ(), "TF_IN_AUTOMATION=1")
	if os.Getenv("TF_LOG_PATH") == "" {
		env = append(env, "TF_LOG=", "TF_LOG_CORE=", "TF_LOG_PATH=", "TF_LOG_PROVIDER=")
	}
	return env
}

// failureWithoutOutput describes err for the log of a command that runs on the user's
// values, typed into a prompt or set as variables. Terraform's output, which err holds,
// can quote them.
func failureWithoutOutput(err error) string { return rootCause(err).Error() }

func rootCause(err error) error {
	for next := errors.Unwrap(err); next != nil; next = errors.Unwrap(err) {
		err = next
	}
	return err
}

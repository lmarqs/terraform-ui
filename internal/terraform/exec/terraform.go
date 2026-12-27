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
	"sync"

	"github.com/hashicorp/terraform-exec/tfexec"
)

// CheckEnv returns an error when the environment holds a variable that tfui cannot
// honor. terraform-exec removes TF_WORKSPACE, and the commands started without
// terraform-exec inherit it, so one session would work in two workspaces.
func CheckEnv() error {
	workspace := os.Getenv("TF_WORKSPACE")
	if workspace == "" {
		return nil
	}
	return fmt.Errorf("TF_WORKSPACE is set to %q, which tfui cannot pass on to every terraform command\n\n"+
		"Unset it and choose the workspace with `terraform workspace select`", workspace)
}

// terraformCLI runs terraform through terraform-exec, or with runArgs where
// terraform-exec lacks an option. run is the only way to reach terraform-exec, so every
// operation survives a cancel at any moment.
type terraformCLI struct {
	tf     *tfexec.Terraform
	output io.Writer // of terraform's stdout and stderr
}

func newTerraformCLI(workingDir, binaryPath string) (*terraformCLI, error) {
	tf, err := tfexec.NewTerraform(workingDir, binaryPath)
	if err != nil {
		return nil, fmt.Errorf("creating terraform instance: %w", err)
	}
	// With the default 60s WaitDelay terraform-exec SIGKILLs terraform after an
	// interrupt; tfui waits for terraform to stop on its own instead.
	if err := tf.SetWaitDelay(0); err != nil {
		return nil, fmt.Errorf("creating terraform instance: %w", err)
	}
	return &terraformCLI{tf: tf, output: io.Discard}, nil
}

// streamTo copies terraform's output to w, when there is one.
func (c *terraformCLI) streamTo(w io.Writer) {
	if w == nil {
		return
	}
	c.output = &lockedWriter{w: w}
	c.tf.SetStdout(c.output)
	c.tf.SetStderr(c.output)
}

// lockedWriter lets terraform's stdout and stderr, which are read at the same time,
// share a writer.
type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// run calls one terraform-exec operation, which may start several commands. operation
// must pass on the context it receives.
func (c *terraformCLI) run(ctx context.Context, operation func(context.Context, *tfexec.Terraform) error) error {
	started := newStartContext(ctx)
	defer started.release()
	c.tf.SetLogger(started)
	if err := c.unblankLogVariables(started); err != nil {
		return withCause(err)
	}
	return withCause(operation(started, c.tf))
}

func firstSetLogLevelVariable() string {
	for _, name := range []string{"TF_LOG", "TF_LOG_CORE", "TF_LOG_PROVIDER"} {
		if os.Getenv(name) != "" {
			return name
		}
	}
	return ""
}

func (c *terraformCLI) unblankLogVariables(ctx context.Context) error {
	// SetLogPath turns on TRACE unless a level is set before it.
	path := os.Getenv("TF_LOG_PATH")
	if path == "" || firstSetLogLevelVariable() == "" {
		return nil
	}
	// The setters need terraform's version, and unless it is known they ask for it
	// with a context that cannot be cancelled.
	if err := c.readVersionUnstreamed(ctx); err != nil {
		return err
	}
	return errors.Join(
		c.tf.SetLog(os.Getenv("TF_LOG")),
		c.tf.SetLogCore(os.Getenv("TF_LOG_CORE")),
		c.tf.SetLogProvider(os.Getenv("TF_LOG_PROVIDER")),
		c.tf.SetLogPath(path),
	)
}

func (c *terraformCLI) readVersionUnstreamed(ctx context.Context) error {
	c.tf.SetStdout(io.Discard)
	c.tf.SetStderr(io.Discard)
	defer c.tf.SetStdout(c.output)
	defer c.tf.SetStderr(c.output)
	_, _, err := c.tf.Version(ctx, false)
	return err
}

// runArgs runs terraform with args, as terraform-exec runs its own commands. A cancel
// interrupts terraform and waits for it to stop on its own.
func (c *terraformCLI) runArgs(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, c.tf.ExecPath(), args...)
	cmd.Dir = c.tf.WorkingDir()
	cmd.Env = terraformEnv()
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	setOwnProcessGroup(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}

	var failure bytes.Buffer
	var reads sync.WaitGroup
	reads.Go(func() { copyLines(c.output, stdout) })
	reads.Go(func() { copyLines(io.MultiWriter(&failure, c.output), stderr) })
	reads.Wait() // Wait closes the pipes
	err = cmd.Wait()
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return ctx.Err()
	default:
		return fmt.Errorf("%w\n%s", err, failure.String())
	}
}

// These versions refuse variables with a saved plan, and have no ephemeral variables,
// whose values newer ones need again at apply.
var refusingVersion = regexp.MustCompile(`(?m)^(?:Terraform v(?:0|1\.[0-9])\.|OpenTofu v1\.(?:[0-9]|10)\.)`)

func (c *terraformCLI) knownToRefuseVariablesWithPlan(ctx context.Context) bool {
	var output bytes.Buffer
	probe := &terraformCLI{tf: c.tf, output: &lockedWriter{w: &output}}
	if err := probe.runArgs(ctx, "version"); err != nil {
		return false
	}
	return refusingVersion.Match(output.Bytes())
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

// terraformEnv is tfui's environment with the changes terraform-exec makes to it.
// Without TF_LOG_PATH they keep terraform's log out of its stderr.
func terraformEnv() []string {
	env := append(os.Environ(), "TF_IN_AUTOMATION=1")
	if os.Getenv("TF_LOG_PATH") == "" {
		env = append(env, "TF_LOG=", "TF_LOG_CORE=", "TF_LOG_PATH=", "TF_LOG_PROVIDER=")
	}
	return env
}

// startContext is its parent, except that a cancel waits while a command starts.
//
// terraform-exec (0.25.2 to 0.26.0) asks for ctx.Err() right after it starts a command.
// When the context has ended by then, it returns without reading the output or waiting
// for terraform, which then runs on unwatched. startContext answers that one question
// with nil and ends right after, so terraform-exec interrupts terraform and waits for it.
//
// terraform-exec logs each command just before it starts it, which is why startContext
// is also its logger.
type startContext struct {
	context.Context
	release func() bool

	mu       sync.Mutex
	starting bool
	done     chan struct{}
	err      error
}

func newStartContext(parent context.Context) *startContext {
	c := &startContext{Context: parent, done: make(chan struct{})}
	c.release = context.AfterFunc(parent, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if !c.starting {
			c.end()
		}
	})
	return c
}

// Printf receives terraform-exec's log line for a command it is about to start.
func (c *startContext) Printf(string, ...interface{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Context.Err() != nil {
		c.end()
		return
	}
	c.starting = true
}

func (c *startContext) Done() <-chan struct{} { return c.done }

func (c *startContext) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.starting {
		return c.err
	}
	c.starting = false
	if c.Context.Err() != nil {
		c.end()
	}
	return nil
}

func (c *startContext) end() {
	if c.err != nil {
		return
	}
	c.err = c.Context.Err()
	close(c.done)
}

// withCause replaces an error that cannot be formatted. When a context ends just as
// terraform exits with success, terraform-exec returns an error that wraps nil, and
// its Error method panics.
func withCause(err error) error {
	root := rootCause(err)
	if root != context.Canceled && errors.Is(root, context.Canceled) {
		return context.Canceled
	}
	return err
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

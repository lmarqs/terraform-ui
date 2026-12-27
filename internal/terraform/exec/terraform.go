package exec

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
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

// terraformCLI runs terraform through terraform-exec. run is the only way to reach
// terraform-exec, so every operation survives a cancel at any moment.
type terraformCLI struct {
	tf *tfexec.Terraform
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
	return &terraformCLI{tf: tf}, nil
}

// streamTo copies terraform's output to w, when there is one.
func (c *terraformCLI) streamTo(w io.Writer) {
	if w == nil {
		return
	}
	c.tf.SetStdout(w)
	c.tf.SetStderr(w)
}

// run calls one terraform-exec operation, which may start several commands. operation
// must pass on the context it receives.
func (c *terraformCLI) run(ctx context.Context, operation func(context.Context, *tfexec.Terraform) error) error {
	started := newStartContext(ctx)
	defer started.release()
	c.tf.SetLogger(started)
	return withCause(operation(started, c.tf))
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

// failureWithoutOutput describes err for the log of a command that runs on values the
// user typed into a prompt. Terraform's output, which err holds, can quote them.
func failureWithoutOutput(err error) string { return rootCause(err).Error() }

func rootCause(err error) error {
	for next := errors.Unwrap(err); next != nil; next = errors.Unwrap(err) {
		err = next
	}
	return err
}

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/lmarqs/terraform-ui/internal/terraform"
)

// PreseedSources holds the values of -plan and -state, "" when unused.
type PreseedSources struct {
	Plan  string
	State string
}

// Empty reports whether no pre-seed sources are configured.
func (p PreseedSources) Empty() bool {
	return p.Plan == "" && p.State == ""
}

// planPath returns value, of -plan, as terraform finds it from the directory it runs in.
func planPath(value string) (string, error) {
	if value == "" || value == "-" {
		return value, nil
	}
	return filepath.Abs(strings.TrimPrefix(value, "file://"))
}

// Seed loads the plan and the state into cache.
func (p PreseedSources) Seed(cache *terraform.ServiceCache) error {
	if p.Plan != "" {
		path, stdin, err := fileArgument(p.Plan)
		if err == nil {
			err = cache.SeedPlan(path, stdin)
		}
		if err != nil {
			return fmt.Errorf("loading plan: %w", err)
		}
	}
	if p.State != "" {
		path, stdin, err := fileArgument(p.State)
		if err == nil {
			err = cache.SeedState(path, stdin)
		}
		if err != nil {
			return fmt.Errorf("loading state: %w", err)
		}
	}
	return nil
}

// fileArgument turns the value of -macro, -plan or -state into the path it names, or
// into the bytes of stdin for "-".
func fileArgument(value string) (path string, stdin []byte, err error) {
	if value != "-" {
		return strings.TrimPrefix(value, "file://"), nil, nil
	}
	stdin, err = io.ReadAll(os.Stdin)
	if err == nil && len(stdin) == 0 {
		err = errors.New("stdin is empty: no data received (pipe input with | or redirect with <)")
	}
	return "", stdin, err
}

// rejectSharedStdin refuses a second "-" among the values of the file flags.
func rejectSharedStdin(values ...string) error {
	readers := 0
	for _, value := range values {
		if value == "-" {
			readers++
		}
	}
	if readers > 1 {
		return errors.New("stdin (-) can only be used by one flag per invocation; use a file for the other")
	}
	return nil
}

package main

import (
	"fmt"
	"strings"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/spf13/cobra"
)

// variableFlags are the values of terraform's -var and -parallelism as typed.
type variableFlags struct {
	vars        []string
	parallelism int
}

func bindVariableFlags(c *cobra.Command, f *variableFlags) {
	// StringArrayVar, not StringSliceVar, which would split a value at its commas.
	c.Flags().StringArrayVar(&f.vars, "var", nil, "Set a variable, as name=value (repeatable, taken verbatim)")
	c.Flags().IntVar(&f.parallelism, "parallelism", 0, "Limit the number of concurrent operations; 0 keeps the configured limit")
}

// addTo puts the flags in flags. Its error names at most what stands before the
// first "=", because the value after it can be a secret.
func (f variableFlags) addTo(flags *config.CommandFlags) error {
	for _, typed := range f.vars {
		name, value, found := strings.Cut(typed, "=")
		if !found || name == "" {
			return fmt.Errorf("-var %q must be name=value", name)
		}
		if flags.Vars == nil {
			flags.Vars = make(map[string]string, len(f.vars))
		}
		flags.Vars[name] = value
	}
	flags.Parallelism = f.parallelism
	return nil
}

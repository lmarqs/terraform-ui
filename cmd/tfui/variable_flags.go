package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/spf13/cobra"
)

// variableFlags are the values of terraform's -var, -var-file and -parallelism as typed.
type variableFlags struct {
	vars        []string
	varFiles    []string
	parallelism int
}

func bindVariableFlags(c *cobra.Command, f *variableFlags) {
	// StringArrayVar, not StringSliceVar, which would split a value at its commas.
	c.Flags().StringArrayVar(&f.vars, "var", nil, "Set a variable, as name=value (repeatable, taken verbatim)")
	c.Flags().StringArrayVar(&f.varFiles, "var-file", nil, "Read variables from this file, relative to the directory terraform runs in (repeatable)")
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
	flags.VarFiles = f.varFiles
	flags.Parallelism = f.parallelism
	return nil
}

const varFileWarning = "warning: var settings in tfui.hcl override -var-file; use -var to override them\n"

// warnOfVarSettings warns when the workspace the run starts in has var settings, which
// terraform gets after -var-file. It asks for the workspace itself, although the App will
// too, because the App only learns it when the TUI already has the screen.
func (s *Session) warnOfVarSettings(svc sdk.Service) error {
	loadedPlan := s.sources.Plan != "" && !s.recordsCommands()
	if len(s.cfg.CommandFlags.VarFiles) == 0 || loadedPlan {
		return nil
	}
	place, _ := s.cfg.Start()
	settings, err := s.loadSettings(place.Dir)
	if err != nil {
		return err
	}
	if settings.Member == nil { // the only file with var settings
		return nil
	}
	// The App reports the error of a workspace that terraform cannot name.
	workspace, unknown := svc.Workspace(context.Background())
	if unknown == nil && len(settings.Resolve(workspace).Vars()) > 0 {
		s.effects.WriteStderr([]byte(varFileWarning))
	}
	return nil
}

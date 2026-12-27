package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/logging"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/spf13/cobra"
)

func buildRoot() (*cobra.Command, *Session, *[]string) {
	var cfg config.Config
	var configOverrides []string
	var sources PreseedSources
	var macroSpec MacroSpec
	var ciMode bool
	var jsonStdout bool
	var dryRun bool
	var targets []string
	var extraArgs []string

	session := &Session{effects: DefaultEffects()}

	rootCmd := &cobra.Command{
		Use:          "tfui",
		Short:        "Terminal UI for Terraform operations",
		Long:         "terraform-ui provides animated terminal feedback for terraform plan and apply operations.",
		SilenceUsage: true,
		// main prints the error, so an exitError ends the run without a message.
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			cfg.Dir = resolveProjectDir(cfg.Dir)
			if info, err := os.Stat(cfg.Dir); err != nil {
				return fmt.Errorf("project directory not found: %s", cfg.Dir)
			} else if !info.IsDir() {
				return fmt.Errorf("project path is not a directory: %s", cfg.Dir)
			}
			cfg.ApplyOverrides(configOverrides)

			var rootCfg *config.RootConfig
			var err error
			rootCfg, err = config.LoadRoot(cfg.Dir)
			if err != nil {
				var notFound *config.ConfigNotFoundError
				if !errors.As(err, &notFound) {
					return err
				}
			}
			if rootCfg != nil {
				if rootCfg.Terraform.Bin != "" && cfg.Terraform.Bin == "" {
					cfg.Terraform.Bin = rootCfg.Terraform.Bin
				}
				resolved := config.Resolve(rootCfg, nil, cfg.Workspace)
				// Without this the registry builds from an empty map, and every
				// `plugin` block in tfui.hcl parses without changing anything.
				cfg.Plugins = resolved.PluginConfigs()
				// workspace and force-unlock build no registry of their own, so a
				// plugin block nobody reads has to stop them here.
				if _, err := buildRegistry(nil, cfg, rootCfg); err != nil {
					return err
				}
			}

			binary := cfg.TerraformBinary()
			logging.Init(macroSpec.RecordDir != "", version, cfg.Dir, binary, macroSpec.RecordDir)

			cfg.ExtraArgs = extraArgs
			if err := rejectModuleTargets(targets); err != nil {
				return err
			}
			cfg.Pins = targets
			cfg.PreloadedData = !sources.Empty()
			session.cfg = cfg
			session.rootCfg = rootCfg
			session.sources = sources
			session.macro = macroSpec
			session.ciMode = ciMode
			session.jsonStdout = jsonStdout
			session.dryRun = dryRun
			session.silentStderr = session.resolveSilentStderr()
			session.effects.WriteStderr([]byte(passthroughWarning(extraArgs, session.recordsCommands())))
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return session.Run()
		},
	}

	rootCmd.PersistentFlags().StringVar(&cfg.Dir, "project", ".", "Project root directory (where tfui.hcl lives)")
	rootCmd.PersistentFlags().StringVar(&cfg.Terraform.Bin, "terraform-bin", "", "Path to terraform/tofu binary")
	rootCmd.PersistentFlags().StringArrayVar(&configOverrides, "config", nil, "Override config values (key=value, e.g. --config logger.dir=/tmp/logs --config terraform.bin=tofu)")
	rootCmd.PersistentFlags().StringVar(&sources.Plan, "plan", "", "Pre-seed plan data from file (./path, /path, file://) or - for stdin")
	rootCmd.PersistentFlags().StringVar(&sources.State, "state", "", "Pre-seed state data from file (./path, /path, file://) or - for stdin")
	rootCmd.PersistentFlags().StringVar(&macroSpec.TapeURI, "macro", "", "Run a macro tape file (headless TUI recording)")
	rootCmd.PersistentFlags().StringVar(&macroSpec.RecordDir, "record", "", "Record session frames and tape to directory")
	rootCmd.PersistentFlags().StringVar(&cfg.Chdir, "chdir", "", "Select member directory (validated against member blocks in project mode)")
	rootCmd.PersistentFlags().BoolVar(&ciMode, "ci", false, "Suppress TUI (CI-friendly output)")
	rootCmd.PersistentFlags().BoolVar(&jsonStdout, "json", false, "Output JSON (terraform-compatible)")

	rootCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Record terraform commands instead of running them; print them to stdout on exit")
	// StringArrayVar, like plan's -target: a slice flag would split an address on commas.
	rootCmd.Flags().StringArrayVar(&targets, "target", nil, "Start with this resource address pinned (repeatable, taken verbatim)")

	return rootCmd, session, &extraArgs
}

// rejectModuleTargets refuses a root -target that names a module: a pin is a
// resource address (CONTEXT.md), so a module scope belongs on plan's -target.
func rejectModuleTargets(targets []string) error {
	for _, target := range targets {
		if isModulePath(target) {
			plan := sdk.Command{Binary: "tfui", Verb: "plan", Flags: []string{"-target", target}}
			return fmt.Errorf("-target %s is a module path; a pin is a resource address\n\n"+
				"Target a module on the plan command instead:\n  %s", target, plan)
		}
	}
	return nil
}

// isModulePath reports whether target, read as terraform reads -target, is a
// module path (module.a, module.a["k"], module.a.module.b) rather than a
// resource address. A target that does not parse is left for terraform to
// reject.
func isModulePath(target string) bool {
	traversal, diags := hclsyntax.ParseTraversalAbs([]byte(target), "", hcl.InitialPos)
	if diags.HasErrors() {
		return false
	}
	for i := 0; i < len(traversal); {
		if stepName(traversal[i]) != "module" || i+1 == len(traversal) {
			return false
		}
		if _, ok := traversal[i+1].(hcl.TraverseAttr); !ok {
			return false
		}
		i += 2
		if i < len(traversal) {
			if _, ok := traversal[i].(hcl.TraverseIndex); ok {
				i++
			}
		}
	}
	return true
}

func stepName(step hcl.Traverser) string {
	switch s := step.(type) {
	case hcl.TraverseRoot:
		return s.Name
	case hcl.TraverseAttr:
		return s.Name
	}
	return ""
}

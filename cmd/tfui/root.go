package main

import (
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

			settings, err := loadSettings(cfg.Dir, cfg.Dir)
			if err != nil {
				if settings, err = settingsWithout(cmd, cfg.Dir, err); err != nil {
					return err
				}
			}
			rootCfg := settings.Root
			if rootCfg != nil {
				if rootCfg.Terraform.Bin != "" && cfg.Terraform.Bin == "" {
					cfg.Terraform.Bin = rootCfg.Terraform.Bin
				}
				// Without this the registry builds from an empty map, and every
				// `plugin` block in tfui.hcl parses without changing anything.
				cfg.Plugins = config.Resolve(rootCfg, nil, "").PluginConfigs()
			}

			binary := cfg.TerraformBinary()
			logging.Init(macroSpec.RecordDir != "", version, cfg.Dir, binary, macroSpec.RecordDir)

			cfg.ExtraArgs = extraArgs
			if err := rejectModuleTargets(targets); err != nil {
				return err
			}
			if err := rejectSharedStdin(macroSpec.TapeURI, sources.Plan, sources.State); err != nil {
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
	rootCmd.PersistentFlags().StringArrayVar(&configOverrides, "config", nil, "Override config values (key=value, e.g. --config terraform.bin=tofu)")
	rootCmd.PersistentFlags().StringVar(&sources.Plan, "plan", "", "Pre-seed plan data from a file, or from stdin with -")
	rootCmd.PersistentFlags().StringVar(&sources.State, "state", "", "Pre-seed state data from a file, or from stdin with -")
	rootCmd.PersistentFlags().StringVar(&macroSpec.TapeURI, "macro", "", "Run a macro tape (headless TUI recording) from a file, or from stdin with -")
	rootCmd.PersistentFlags().StringVar(&macroSpec.RecordDir, "record", "", "Record session frames and tape to directory")
	rootCmd.PersistentFlags().StringVar(&cfg.Chdir, "chdir", "", "Directory that terraform runs in, absolute or relative to the project; it must hold .tf or .tofu files")
	rootCmd.PersistentFlags().BoolVar(&ciMode, "ci", false, "Suppress TUI (CI-friendly output)")
	rootCmd.PersistentFlags().BoolVar(&jsonStdout, "json", false, "Output JSON (terraform-compatible)")

	rootCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Record terraform commands instead of running them; print them to stdout on exit")
	// StringArrayVar, like plan's -target: a slice flag would split an address on commas.
	rootCmd.Flags().StringArrayVar(&targets, "target", nil, "Start with this resource address pinned (repeatable, taken verbatim)")

	return rootCmd, session, &extraArgs
}

// settingsWithout returns what cmd runs with when the project's tfui.hcl was rejected, or
// rejected itself when cmd needs the settings.
func settingsWithout(cmd *cobra.Command, projectDir string, rejected error) (*config.Settings, error) {
	verb := cmd
	for verb.HasParent() && verb.Parent().HasParent() {
		verb = verb.Parent()
	}
	switch verb.Name() {
	case "scaffold", "help", "completion", cobra.ShellCompRequestCmd, "version":
		root := config.LoadBinAndEnabled(projectDir)
		if root != nil || verb.Name() != "version" {
			return &config.Settings{Root: root}, nil
		}
	}
	return nil, rejected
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

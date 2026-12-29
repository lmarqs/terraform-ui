package main

import (
	"fmt"
	"os"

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
	var typed sdk.TypedFlags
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

			settings := &config.Settings{}
			verb := topCommand(cmd).Name()
			switch verb {
			case "scaffold", "help", "completion", cobra.ShellCompRequestCmd:
			default:
				var err error
				settings, err = loadSettings(cfg.Dir, cfg.Dir)
				// version needs only the binary, which Root has beside an error elsewhere.
				if err != nil && (verb != "version" || settings.Root == nil) {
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

			if err := rejectSharedStdin(macroSpec.TapeURI, sources.Plan, sources.State); err != nil {
				return err
			}
			var err error
			if sources.Plan, err = planPath(sources.Plan); err != nil {
				return err
			}
			cfg.CommandFlags = typed
			cfg.ExtraArgs = extraArgs
			cfg.PreloadedData = !sources.Empty()
			session.cfg = cfg
			session.rootCfg = rootCfg
			session.sources = sources
			session.macro = macroSpec
			session.ciMode = ciMode
			session.jsonStdout = jsonStdout
			session.dryRun = dryRun
			session.silentStderr = session.resolveSilentStderr()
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
	rootCmd.PersistentFlags().StringVar(&cfg.Chdir, "chdir", "", "Directory that terraform runs in, absolute or relative to the project")
	rootCmd.PersistentFlags().BoolVar(&ciMode, "ci", false, "Suppress TUI (CI-friendly output)")
	rootCmd.PersistentFlags().BoolVar(&jsonStdout, "json", false, "Output JSON (terraform-compatible)")

	rootCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Record terraform commands instead of running them; print them to stdout on exit")
	rootCmd.Flags().Var(typedFlag{name: "target", takesValue: true, typed: &typed}, "target", "Target of every plan of the session, as in tfui plan (repeatable)")

	return rootCmd, session, &extraArgs
}

// topCommand returns the command under the root that cmd belongs to, or the root itself.
func topCommand(cmd *cobra.Command) *cobra.Command {
	for cmd.HasParent() && cmd.Parent().HasParent() {
		cmd = cmd.Parent()
	}
	return cmd
}

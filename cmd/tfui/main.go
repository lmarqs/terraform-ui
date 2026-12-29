package main

import (
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"strings"

	"github.com/lmarqs/terraform-ui/internal/macro"
	"github.com/spf13/cobra"
)

var version string

func init() {
	info, ok := debug.ReadBuildInfo()
	version = resolveVersion(version, info, ok)
}

// resolveVersion returns the version without a leading "v": the ldflag one a
// release build sets, else the module version `go install` records, else a
// snapshot marker. The version plugin prints its own "v" prefix.
func resolveVersion(ldflagVersion string, info *debug.BuildInfo, ok bool) string {
	if ldflagVersion != "" {
		return ldflagVersion
	}
	if ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return "0.0.0-SNAPSHOT"
}

func main() {
	rootCmd, session, extraArgsDst := buildRoot()

	addCommands(rootCmd, session)

	args, extraArgs := commandLine(rootCmd, os.Args[1:])
	*extraArgsDst = extraArgs
	rootCmd.SetArgs(args)

	code, stderr := exitStatus(rootCmd.Execute())
	fmt.Fprint(os.Stderr, stderr)
	os.Exit(session.exitCode(code))
}

func addCommands(rootCmd *cobra.Command, session *Session) {
	rootCmd.AddCommand(
		buildPlanCommand(session),
		buildRiskCommand(session),
		buildApplyCommand(session),
		buildStateCommand(session),
		buildTaintCommand(session),
		buildUntaintCommand(session),
		buildImportCommand(session),
		buildInitCommand(session),
		buildValidateCommand(session),
		buildOutputCommand(session),
		buildVersionCommand(session),
		buildWorkspaceCommand(session),
		buildForceUnlockCommand(session),
		buildScaffoldCommand(session),
	)
}

// exitError ends a verb run with a non-zero exit code. The run already wrote
// its stderr, so the error has nothing more to print.
type exitError struct{ code int }

func (e *exitError) Error() string { return fmt.Sprintf("exit status %d", e.code) }

// exitStatus maps the root command's error to the process exit code and the
// text written to stderr before exiting.
func exitStatus(err error) (int, string) {
	if err == nil {
		return 0, ""
	}
	var exitErr *exitError
	if errors.As(err, &exitErr) {
		return exitErr.code, ""
	}
	stderr := "Error: " + err.Error() + "\n"
	var runErr *macro.RunError
	if errors.As(err, &runErr) {
		return runErr.Code, stderr + "macro: " + runErr.Error() + "\n"
	}
	return 1, stderr
}

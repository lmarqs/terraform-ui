package terraform

import (
	"slices"
	"strings"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// The functions below build the commands that need the same arguments for running and for
// recording. They leave the binary and the directory to the caller.

// PlanCommand and ApplyCommand leave out opts.ExtraArgs, which only a recording holds.
func PlanCommand(settings sdk.TerraformSettings, opts sdk.PlanOptions) sdk.Command {
	var flags []string
	if opts.PlanFile != "" {
		flags = append(flags, "-out="+opts.PlanFile)
	}
	for _, t := range opts.Targets {
		flags = append(flags, "-target="+t)
	}
	for _, r := range opts.Replace {
		flags = append(flags, "-replace="+r)
	}
	if opts.Destroy {
		flags = append(flags, "-destroy")
	}
	switch opts.Refresh {
	case sdk.RefreshOnly:
		flags = append(flags, "-refresh-only")
	case sdk.RefreshDisabled:
		flags = append(flags, "-refresh=false")
	case sdk.RefreshEnabled:
		flags = append(flags, "-refresh=true")
	case sdk.RefreshDefault:
	}
	return newCommand("plan", settings, flags)
}

func ApplyCommand(settings sdk.TerraformSettings, opts sdk.ApplyOptions) sdk.Command {
	var flags, args []string
	for _, t := range opts.Targets {
		flags = append(flags, "-target="+t)
	}
	if opts.AutoApprove {
		flags = append(flags, "-auto-approve")
	}
	if opts.PlanFile != "" {
		args = []string{opts.PlanFile}
	}
	return newCommand("apply", settings, flags, args...)
}

func InitCommand(settings sdk.TerraformSettings, opts sdk.InitOptions) sdk.Command {
	flags := slices.Concat(switchFlag("-upgrade", opts.Upgrade), switchFlag("-reconfigure", opts.Reconfigure))
	switch opts.Backend {
	case sdk.BackendEnabled:
		flags = append(flags, "-backend=true")
	case sdk.BackendDisabled:
		flags = append(flags, "-backend=false")
	case sdk.BackendDefault:
	}
	for _, bc := range opts.BackendConfig {
		flags = append(flags, "-backend-config="+bc)
	}
	if opts.ForceCopy {
		flags = append(flags, "-force-copy")
	}
	flags = append(flags, switchFlag("-get", opts.Get)...)
	if opts.FromModule != "" {
		flags = append(flags, "-from-module="+opts.FromModule)
	}
	for _, dir := range opts.PluginDir {
		flags = append(flags, "-plugin-dir="+dir)
	}
	return newCommand("init", settings, flags)
}

// switchFlag returns nothing for a value that nobody chose.
func switchFlag(name string, value *bool) []string {
	switch {
	case value == nil:
		return nil
	case *value:
		return []string{name}
	default:
		return []string{name + "=false"}
	}
}

func ImportCommand(settings sdk.TerraformSettings, address, id string) sdk.Command {
	return newCommand("import", settings, nil, address, id)
}

func TaintCommand(settings sdk.TerraformSettings, address string) sdk.Command {
	return newCommand("taint", settings, nil, address)
}

func UntaintCommand(settings sdk.TerraformSettings, address string) sdk.Command {
	return newCommand("untaint", settings, nil, address)
}

func StateRmCommand(settings sdk.TerraformSettings, address string) sdk.Command {
	return newCommand("state rm", settings, nil, address)
}

func StateMoveCommand(settings sdk.TerraformSettings, source, dest string) sdk.Command {
	return newCommand("state mv", settings, nil, source, dest)
}

func WorkspaceSelectCommand(settings sdk.TerraformSettings, name string) sdk.Command {
	return newCommand("workspace select", settings, nil, workspaceName(name)...)
}

func WorkspaceNewCommand(settings sdk.TerraformSettings, name string) sdk.Command {
	return newCommand("workspace new", settings, nil, workspaceName(name)...)
}

func WorkspaceDeleteCommand(settings sdk.TerraformSettings, name string, opts sdk.WorkspaceDeleteOptions) sdk.Command {
	return newCommand("workspace delete", settings, forceFlag(opts.Force), workspaceName(name)...)
}

// workspaceName returns the arguments that make terraform read name as a name, also when
// it starts with "-".
func workspaceName(name string) []string {
	if strings.HasPrefix(name, "-") {
		return []string{"--", name}
	}
	return []string{name}
}

func ForceUnlockCommand(settings sdk.TerraformSettings, lockID string, opts sdk.ForceUnlockOptions) sdk.Command {
	return newCommand("force-unlock", settings, forceFlag(opts.Force), lockID)
}

// PassthroughCommand puts the settings that command has a flag for ahead of args, in which
// the same flag then wins. The user can have typed the second word of command, so it is an
// argument, which a recording quotes.
func PassthroughCommand(settings sdk.TerraformSettings, command, args []string) sdk.Command {
	flags := SettingFlags(strings.Join(command, " "), settings)
	return sdk.Command{Verb: command[0], Args: slices.Concat(command[1:], flags, args)}
}

func forceFlag(force bool) []string {
	if force {
		return []string{"-force"}
	}
	return nil
}

// newCommand puts the settings that verb has a flag for ahead of flags.
func newCommand(verb string, settings sdk.TerraformSettings, flags []string, args ...string) sdk.Command {
	return sdk.Command{Verb: verb, Flags: slices.Concat(SettingFlags(verb, settings), flags), Args: args}
}

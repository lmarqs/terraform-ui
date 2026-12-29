package terraform

import (
	"slices"
	"strings"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// The functions below build the commands that need the same arguments for running and for
// recording. They leave the binary and the directory to the caller.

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

// OutputCommand is the command of terraform output for names.
func OutputCommand(settings sdk.TerraformSettings, names []string, opts sdk.OutputOptions) sdk.Command {
	var flags []string
	if opts.JSON {
		flags = append(flags, "-json")
	}
	if opts.Raw {
		flags = append(flags, "-raw")
	}
	return newCommand("output", settings, flags, names...)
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

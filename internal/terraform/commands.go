package terraform

import (
	"slices"
	"strings"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// The functions below build the commands that need the same arguments for running and for
// recording. They leave the binary and the directory to the caller.

// PlanCommand and ApplyCommand add only what no typed flag in settings says already, nor,
// for the plan file, an extra argument.
func PlanCommand(settings sdk.TerraformSettings, opts sdk.PlanOptions) sdk.Command {
	var flags []string
	if opts.PlanFile != "" && len(settings.Typed.Values("out"))+len(sdk.TypedFlags(opts.ExtraArgs).Values("out")) == 0 {
		flags = append(flags, "-out="+opts.PlanFile)
	}
	typed := settings.Typed.Values("target")
	for _, t := range opts.Targets {
		if !slices.Contains(typed, t) {
			flags = append(flags, "-target="+t)
		}
	}
	command := newCommand("plan", settings, flags)
	command.Flags = append(command.Flags, opts.ExtraArgs...)
	return command
}

func ApplyCommand(settings sdk.TerraformSettings, opts sdk.ApplyOptions) sdk.Command {
	var flags []string
	if opts.AutoApprove && len(settings.Typed.Values("auto-approve")) == 0 {
		flags = []string{"-auto-approve"}
	}
	if opts.PlanFile == "" {
		command := newCommand("apply", settings, flags)
		command.Flags = append(command.Flags, opts.ExtraArgs...)
		return command
	}
	settings.Typed = settings.Typed.Keep(func(name string) bool { return !planningFlags.has(name) })
	return newCommand("apply", settings, flags, opts.PlanFile)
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

func WorkspaceDeleteCommand(settings sdk.TerraformSettings, name string) sdk.Command {
	return newCommand("workspace delete", settings, nil, workspaceName(name)...)
}

// JSONCommand is a command that only reads, such as "validate", with its answer in JSON.
func JSONCommand(settings sdk.TerraformSettings, verb string) sdk.Command {
	return newCommand(verb, settings, []string{"-json"})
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
	var flags []string
	if opts.Force && len(settings.Typed.Values("force")) == 0 {
		flags = []string{"-force"}
	}
	return newCommand("force-unlock", settings, flags, lockID)
}

// PassthroughCommand puts the settings that command has a flag for ahead of args, in which
// the same flag then wins. The user can have typed the second word of command, so it is an
// argument, which a recording quotes.
func PassthroughCommand(settings sdk.TerraformSettings, command, args []string) sdk.Command {
	flags := SettingFlags(strings.Join(command, " "), settings)
	return sdk.Command{Verb: command[0], Args: slices.Concat(command[1:], flags, args)}
}

// newCommand puts flags between the settings of tfui.hcl and the typed flags, each where
// verb has the flag. Terraform stops at a typed flag with a wrong value and takes what
// follows for more errors.
func newCommand(verb string, settings sdk.TerraformSettings, flags []string, args ...string) sdk.Command {
	typed, after := settings.Typed.Split()
	return sdk.Command{Verb: verb, Flags: slices.Concat(SettingFlags(verb, settings), flags, typed.Keep(flagsOf[verb].has), after), Args: args}
}

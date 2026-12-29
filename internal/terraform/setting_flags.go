package terraform

import (
	"maps"
	"slices"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// flagSet holds names of flags, each with whether it takes a value. One that takes none is
// a switch, whose value can only follow "=".
type flagSet map[string]bool

var (
	variableFlags = flagSet{"var": true, "var-file": true}
	lockFlags     = flagSet{"lock": false, "lock-timeout": true}
	// planningFlags change nothing in the apply of a saved plan, and terraform does not say so.
	planningFlags = flagSet{"destroy": false, "refresh": false, "refresh-only": false, "replace": true, "target": true}
	// stateFlags are those of the commands that change one resource in the state.
	stateFlags = union(lockFlags, flagSet{"backup": true, "ignore-remote-version": false, "state": true, "state-out": true})
)

// flagsOf holds, for each terraform command, the flags that tfui passes on to it. The user
// can type them, except those of console and the state verbs, where only the flags of the
// settings are listed.
var flagsOf = map[string]flagSet{
	"plan": union(planningFlags, variableFlags, lockFlags, flagSet{
		"compact-warnings": false, "generate-config-out": true, "out": true, "parallelism": true,
	}),
	"apply": union(planningFlags, variableFlags, lockFlags, flagSet{
		"auto-approve": false, "backup": true, "compact-warnings": false, "parallelism": true, "state-out": true,
	}),
	"import":  union(variableFlags, stateFlags),
	"console": variableFlags,
	"init": union(lockFlags, flagSet{
		"backend": false, "backend-config": true, "force-copy": false, "from-module": true, "get": false, "ignore-remote-version": false,
		"lockfile": true, "migrate-state": false, "plugin-dir": true, "reconfigure": false, "test-directory": true, "upgrade": false,
	}),
	"taint":                  union(stateFlags, flagSet{"allow-missing": false}),
	"untaint":                union(stateFlags, flagSet{"allow-missing": false}),
	"validate":               {"no-tests": false, "query": false, "test-directory": true},
	"output":                 {"raw": false},
	"state rm":               lockFlags,
	"state mv":               lockFlags,
	"state push":             lockFlags,
	"state replace-provider": lockFlags,
	"workspace select":       {"or-create": false},
	"workspace new":          union(lockFlags, flagSet{"state": true}),
	"workspace delete":       union(lockFlags, flagSet{"force": false}),
	"force-unlock":           {"force": false},
}

func union(sets ...flagSet) flagSet {
	all := flagSet{}
	for _, set := range sets {
		maps.Copy(all, set)
	}
	return all
}

func (s flagSet) has(name string) bool {
	_, ok := s[name]
	return ok
}

// Flags returns the flags of command, such as "workspace new", each with whether it takes
// a value.
func Flags(command string) map[string]bool { return flagsOf[command] }

// TakesValue reports whether name is a flag that takes a value, of any command.
func TakesValue(name string) bool {
	for _, flags := range flagsOf {
		if flags[name] {
			return true
		}
	}
	return false
}

// TakesSettings reports whether command, such as "state rm", has a flag for a setting.
func TakesSettings(command string) bool {
	return flagsOf[command].has("lock") || flagsOf[command].has("var")
}

// SettingFlags returns the flags that give command, such as "state rm", the settings of
// tfui.hcl it has a flag for.
func SettingFlags(command string, settings sdk.TerraformSettings) []string {
	takes := flagsOf[command]
	var flags []string
	if takes.has("var") {
		for _, file := range settings.VarFiles {
			flags = append(flags, "-var-file="+file)
		}
		for _, name := range slices.Sorted(maps.Keys(settings.Vars)) {
			flags = append(flags, "-var", name+"="+settings.Vars[name])
		}
	}
	if takes.has("parallelism") && settings.Parallelism != "" {
		flags = append(flags, "-parallelism="+settings.Parallelism)
	}
	if takes.has("lock") {
		switch settings.Lock {
		case sdk.LockDisabled:
			flags = append(flags, "-lock=false")
		case sdk.LockEnabled:
			flags = append(flags, "-lock=true")
		case sdk.LockDefault:
		}
		if settings.LockTimeout != "" {
			flags = append(flags, "-lock-timeout="+string(settings.LockTimeout))
		}
	}
	return flags
}

// HasVariables reports whether settings give a variable a value.
func HasVariables(settings sdk.TerraformSettings) bool {
	return len(settings.Vars)+len(settings.VarFiles)+len(settings.Typed.Keep(variableFlags.has)) > 0
}

// WithoutVariables returns settings without the values of variables.
func WithoutVariables(settings sdk.TerraformSettings) sdk.TerraformSettings {
	settings.Vars, settings.VarFiles = nil, nil
	settings.Typed = settings.Typed.Keep(func(name string) bool { return !variableFlags.has(name) })
	return settings
}

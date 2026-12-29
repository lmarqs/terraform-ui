package terraform

import (
	"maps"
	"slices"
	"strconv"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// settingSet is a set of the settings of sdk.TerraformSettings.
type settingSet int

const (
	variables settingSet = 1 << iota
	parallelism
	locking
)

// settingsOf says which settings a terraform command has a flag for. A command that is
// not listed has none.
var settingsOf = map[string]settingSet{
	"plan":                   variables | parallelism | locking,
	"apply":                  variables | parallelism | locking,
	"import":                 variables | locking,
	"console":                variables,
	"init":                   locking,
	"taint":                  locking,
	"untaint":                locking,
	"state rm":               locking,
	"state mv":               locking,
	"state push":             locking,
	"state replace-provider": locking,
	"workspace new":          locking,
	"workspace delete":       locking,
}

// TakesSettings reports whether command, such as "state rm", has a flag for a setting.
func TakesSettings(command string) bool { return settingsOf[command] != 0 }

// SettingFlags returns the flags that give command, such as "state rm", the settings it
// has a flag for.
func SettingFlags(command string, settings sdk.TerraformSettings) []string {
	takes := settingsOf[command]
	var flags []string
	if takes&variables != 0 {
		for _, file := range settings.VarFiles {
			flags = append(flags, "-var-file="+file)
		}
		for _, name := range slices.Sorted(maps.Keys(settings.Vars)) {
			flags = append(flags, "-var", name+"="+settings.Vars[name])
		}
	}
	if takes&parallelism != 0 && settings.Parallelism != 0 {
		flags = append(flags, "-parallelism="+strconv.Itoa(settings.Parallelism))
	}
	if takes&locking != 0 {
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

package exec

import (
	"maps"
	"slices"

	"github.com/hashicorp/terraform-exec/tfexec"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// settingOptions returns every setting that terraform-exec has an O for, where O is the
// option type of one command.
func settingOptions[O any](settings sdk.TerraformSettings) []O {
	var set []any
	for _, file := range settings.VarFiles {
		set = append(set, tfexec.VarFile(file))
	}
	for _, name := range slices.Sorted(maps.Keys(settings.Vars)) {
		set = append(set, tfexec.Var(name+"="+settings.Vars[name]))
	}
	if settings.Parallelism != 0 {
		set = append(set, tfexec.Parallelism(settings.Parallelism))
	}
	switch settings.Lock {
	case sdk.LockEnabled:
		set = append(set, tfexec.Lock(true))
	case sdk.LockDisabled:
		set = append(set, tfexec.Lock(false))
	case sdk.LockDefault:
	}
	if settings.LockTimeout != "" {
		set = append(set, tfexec.LockTimeout(string(settings.LockTimeout)))
	}

	var options []O
	for _, setting := range set {
		if option, ok := setting.(O); ok {
			options = append(options, option)
		}
	}
	return options
}

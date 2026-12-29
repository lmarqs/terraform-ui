package terraform

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/mattn/go-shellwords"
)

// CheckModeVariables returns an error when a variable from which terraform takes
// arguments for command holds -destroy or -refresh-only. Such a plan or apply would do
// something else than tfui shows and asks about.
func CheckModeVariables(command string) error {
	if err := CheckModeVariable("TF_CLI_ARGS"); err != nil {
		return err
	}
	return CheckModeVariable("TF_CLI_ARGS_" + command)
}

// CheckModeVariable is CheckModeVariables for the variable name alone.
func CheckModeVariable(name string) error {
	// Terraform reads it with this parser, and stops when that fails.
	args, _ := shellwords.Parse(os.Getenv(name))
	for _, arg := range args {
		if flag := modeFlag(arg); flag != "" {
			return fmt.Errorf("%s holds %s, which tfui would not show in the plan or its confirmation\n\n"+
				"Remove it from the variable and run `tfui plan %s`", name, flag, flag)
		}
	}
	return nil
}

// modeFlag returns the planning mode that arg turns on, with one dash, or "".
func modeFlag(arg string) string {
	name, value, hasValue := strings.Cut(arg, "=")
	if strings.HasPrefix(name, "--") {
		name = name[1:]
	}
	if name != "-destroy" && name != "-refresh-only" {
		return ""
	}
	if on, _ := strconv.ParseBool(value); hasValue && !on {
		return ""
	}
	return name
}

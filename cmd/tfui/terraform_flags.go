package main

import (
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/spf13/cobra"
)

// noValue is what a switch typed without a value gets from cobra, whose help shows it as
// --lock[=true|false].
const noValue = "true|false"

// typedFlag adds a flag of terraform to typed. It takes any value: terraform checks it.
type typedFlag struct {
	name       string
	takesValue bool
	typed      *sdk.TypedFlags
}

func (f typedFlag) Set(value string) error {
	text := "-" + f.name
	if f.takesValue || value != noValue {
		text += "=" + value
	}
	*f.typed = append(*f.typed, text)
	return nil
}

func (f typedFlag) String() string { return "" }

func (f typedFlag) Type() string {
	if f.takesValue {
		return "value"
	}
	return "bool" // the help then names no value
}

// bindTerraformFlags gives c the flags of terraform's command, such as "workspace new",
// and returns where they arrive in the order typed.
func bindTerraformFlags(c *cobra.Command, command string) *sdk.TypedFlags {
	typed := &sdk.TypedFlags{}
	for name, takesValue := range terraform.Flags(command) {
		flag := c.Flags().VarPF(typedFlag{name: name, takesValue: takesValue, typed: typed}, name, "", "See terraform "+command+" -help")
		if !takesValue {
			flag.NoOptDefVal = noValue
		}
	}
	return typed
}

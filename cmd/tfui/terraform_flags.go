package main

import (
	"slices"
	"strconv"

	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/spf13/cobra"
)

// typedFlag adds a flag of terraform to typed. It takes any value: terraform checks it.
type typedFlag struct {
	name       string
	takesValue bool
	typed      *sdk.TypedFlags
}

func (f typedFlag) Set(value string) error {
	*f.typed = append(*f.typed, "-"+f.name+"="+value)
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
			flag.NoOptDefVal = "true"
		}
	}
	return typed
}

// terraformArgs returns typed and, behind a "--", what followed it on the command line.
func (s *Session) terraformArgs(typed sdk.TypedFlags) sdk.TypedFlags {
	if len(s.cfg.ExtraArgs) == 0 {
		return typed
	}
	return slices.Concat(typed, sdk.TypedFlags{"--"}, s.cfg.ExtraArgs)
}

// turnedOn reports whether typed turns the switch name on. It does with a value that is no
// boolean too, for terraform to reject.
func turnedOn(typed sdk.TypedFlags, name string) bool {
	values := typed.Values(name)
	if len(values) == 0 {
		return false
	}
	on, err := strconv.ParseBool(values[len(values)-1])
	return on || err != nil
}

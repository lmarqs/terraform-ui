package config

import (
	"reflect"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestTerraformSettings_ShouldHoldTheResolvedValuesAndTheTypedFlags(t *testing.T) {
	project, member := t.TempDir(), t.TempDir()
	writeHCL(t, project, `defaults {
  lock         = false
  lock_timeout = "1s"
  parallelism  = 4
}`)
	writeHCL(t, member, `var "region" { value = "eu" }
workspace "prod" {
  lock_timeout = "7s"
  var "env" { value = "prod" }
}`)
	root, err := LoadRoot(project)
	if err != nil {
		t.Fatal(err)
	}
	child, err := loadChild(member)
	if err != nil {
		t.Fatal(err)
	}
	resolved := Resolve(root, child, "prod")
	resolved.varFiles = []string{"prod.tfvars"}

	typed := sdk.TypedFlags{"-lock", "-var=region=us"}

	got := resolved.TerraformSettings(typed)

	want := sdk.TerraformSettings{
		VarFiles:    []string{"prod.tfvars"},
		Vars:        map[string]string{"region": "eu", "env": "prod"},
		Parallelism: "4",
		Lock:        sdk.LockDisabled,
		LockTimeout: "7s",
		Typed:       typed,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("TerraformSettings() = %+v, want %+v", got, want)
	}
}

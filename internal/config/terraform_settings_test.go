package config

import (
	"reflect"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestTerraformSettings_GivenLockFlags_ShouldPutThemOverTheResolvedValues(t *testing.T) {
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

	for name, tc := range map[string]struct {
		flags       LockFlags
		wantLock    sdk.LockMode
		wantTimeout sdk.LockTimeout
	}{
		"no flags":     {wantLock: sdk.LockDisabled, wantTimeout: "7s"},
		"lock":         {flags: LockFlags{Lock: sdk.LockEnabled}, wantLock: sdk.LockEnabled, wantTimeout: "7s"},
		"lock timeout": {flags: LockFlags{LockTimeout: "30s"}, wantLock: sdk.LockDisabled, wantTimeout: "30s"},
	} {
		t.Run(name, func(t *testing.T) {
			want := sdk.TerraformSettings{
				VarFiles:    []string{"prod.tfvars"},
				Vars:        map[string]string{"region": "eu", "env": "prod"},
				Parallelism: 4,
				Lock:        tc.wantLock,
				LockTimeout: tc.wantTimeout,
			}
			if got := resolved.TerraformSettings(tc.flags); !reflect.DeepEqual(got, want) {
				t.Errorf("TerraformSettings() = %+v, want %+v", got, want)
			}
		})
	}
}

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
		flags       CommandFlags
		wantLock    sdk.LockMode
		wantTimeout sdk.LockTimeout
	}{
		"no flags":     {wantLock: sdk.LockDisabled, wantTimeout: "7s"},
		"lock":         {flags: CommandFlags{Lock: sdk.LockEnabled}, wantLock: sdk.LockEnabled, wantTimeout: "7s"},
		"lock timeout": {flags: CommandFlags{LockTimeout: "30s"}, wantLock: sdk.LockDisabled, wantTimeout: "30s"},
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

func TestTerraformSettings_GivenFlags_ShouldPutThemOverTheFile(t *testing.T) {
	varFiles := append(make([]string, 0, 4), "base.tfvars") // room for an append to write into
	resolved := &ResolvedConfig{varFiles: varFiles, vars: map[string]string{"a": "1", "b": "2"}, parallelism: 4}
	flags := CommandFlags{VarFiles: []string{"x.tfvars"}, Vars: map[string]string{"b": "3"}, Parallelism: 9}

	got := resolved.TerraformSettings(flags)

	want := sdk.TerraformSettings{
		VarFiles:    []string{"base.tfvars", "x.tfvars"},
		Vars:        map[string]string{"a": "1", "b": "3"},
		Parallelism: 9,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("TerraformSettings() = %+v, want %+v", got, want)
	}
	if spare := varFiles[:2][1]; spare != "" {
		t.Errorf("the flag's var-file %q is in the backing array of the file's", spare)
	}

	got.VarFiles[0], got.Vars["a"] = "changed", "changed"
	if want := []string{"base.tfvars"}; !reflect.DeepEqual(resolved.VarFiles(), want) {
		t.Errorf("the file's var-files = %q, want %q", resolved.VarFiles(), want)
	}
	if want := map[string]string{"a": "1", "b": "2"}; !reflect.DeepEqual(resolved.Vars(), want) {
		t.Errorf("the file's vars = %v, want %v", resolved.Vars(), want)
	}
	if want := map[string]string{"b": "3"}; !reflect.DeepEqual(flags.Vars, want) {
		t.Errorf("the flags' vars = %v, want %v", flags.Vars, want)
	}
}

func TestTerraformSettings_GivenFlagsAndNoFile_ShouldHoldTheFlags(t *testing.T) {
	got := (&ResolvedConfig{}).TerraformSettings(CommandFlags{VarFiles: []string{"x.tfvars"}, Vars: map[string]string{"b": "3"}})

	want := sdk.TerraformSettings{VarFiles: []string{"x.tfvars"}, Vars: map[string]string{"b": "3"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("TerraformSettings() = %+v, want %+v", got, want)
	}
}

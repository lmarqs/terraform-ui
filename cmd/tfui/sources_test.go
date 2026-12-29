package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/spf13/cobra"
)

func TestPreseedSources_Empty_WhenBothBlank_ShouldReturnTrue(t *testing.T) {
	s := PreseedSources{}
	if !s.Empty() {
		t.Error("expected Empty() = true for zero value")
	}
}

func TestPreseedSources_Empty_WhenPlanSet_ShouldReturnFalse(t *testing.T) {
	s := PreseedSources{Plan: "./plan.json"}
	if s.Empty() {
		t.Error("expected Empty() = false when Plan is set")
	}
}

func TestPreseedSources_Empty_WhenStateSet_ShouldReturnFalse(t *testing.T) {
	s := PreseedSources{State: "./state.json"}
	if s.Empty() {
		t.Error("expected Empty() = false when State is set")
	}
}

// fileFlags reads the value of each flag that takes a file.
var fileFlags = map[string]func(value string) error{
	"-macro": func(value string) error {
		_, err := MacroSpec{TapeURI: value}.LoadTape()
		return err
	},
	"-plan":  func(value string) error { return PreseedSources{Plan: value}.Seed(terraform.NewServiceCache()) },
	"-state": func(value string) error { return PreseedSources{State: value}.Seed(terraform.NewServiceCache()) },
}

func TestFileFlags_ShouldReadTheSameValues(t *testing.T) {
	content := map[string]string{"-macro": "key p\n", "-plan": minimalPlanJSON, "-state": minimalStateJSON}
	for flag, read := range fileFlags {
		t.Run(flag, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			file := filepath.Join(dir, "input")
			if err := os.WriteFile(file, []byte(content[flag]), 0o600); err != nil {
				t.Fatal(err)
			}
			for _, value := range []string{"input", "./input", file, "file://" + file, "file://input", "-"} {
				stdinFrom(t, file)
				if err := read(value); err != nil {
					t.Errorf("%s %s: %v", flag, value, err)
				}
			}
		})
	}
}

func TestFileFlags_GivenNoSuchFile_ShouldGiveTheErrorOfTheSystemWithThePath(t *testing.T) {
	for flag, read := range fileFlags {
		for _, value := range []string{"missing", "https://example.com/file"} {
			t.Run(flag+" "+value, func(t *testing.T) {
				t.Chdir(t.TempDir())
				want := "open " + value + ": no such file or directory"
				if err := read(value); err == nil || !strings.HasSuffix(err.Error(), want) {
					t.Errorf("error = %v, want %q", err, want)
				}
			})
		}
	}
}

func TestFileFlags_GivenNothingToRead_ShouldFail(t *testing.T) {
	for flag, read := range fileFlags {
		for value, want := range map[string]string{"-": "stdin is empty", "file://": "no such file or directory"} {
			t.Run(flag+" "+value, func(t *testing.T) {
				stdinFrom(t, os.DevNull)
				if err := read(value); err == nil || !strings.Contains(err.Error(), want) {
					t.Errorf("error = %v, want %q", err, want)
				}
			})
		}
	}
}

func TestRoot_GivenTwoFlagsThatReadStdin_ShouldRefuse(t *testing.T) {
	for _, args := range [][]string{
		{"-plan", "-", "-state", "-"},
		{"-macro", "-", "-plan", "-"},
		{"-macro", "-", "-state", "-"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			root, session, _ := buildRoot()
			session.effects = Effects{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}
			root.RunE = func(*cobra.Command, []string) error { return nil }
			root.SetArgs(normalizeArgs(append([]string{"-project", t.TempDir()}, args...)))
			want := "stdin (-) can only be used by one flag per invocation; use a file for the other"
			if err := root.Execute(); err == nil || err.Error() != want {
				t.Errorf("Execute() error = %v, want %q", err, want)
			}
		})
	}
}

func stdinFrom(t *testing.T, path string) {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	replaceStdin(t, file)
}

const minimalPlanJSON = `{
  "format_version": "1.0",
  "terraform_version": "1.5.0",
  "planned_values": {},
  "resource_changes": [
    {
      "address": "null_resource.test",
      "type": "null_resource",
      "name": "test",
      "provider_name": "registry.terraform.io/hashicorp/null",
      "change": {
        "actions": ["create"],
        "before": null,
        "after": {},
        "after_unknown": {},
        "before_sensitive": false,
        "after_sensitive": false
      }
    }
  ]
}`

const minimalStateJSON = `{
  "format_version": "1.0",
  "values": {
    "root_module": {
      "resources": [
        {
          "address": "null_resource.test",
          "type": "null_resource",
          "name": "test",
          "provider_name": "registry.terraform.io/hashicorp/null",
          "values": {}
        }
      ]
    }
  }
}`

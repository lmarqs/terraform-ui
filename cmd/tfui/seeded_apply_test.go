package main

import (
	"os"
	"path/filepath"
	"testing"
)

type seededApply struct {
	dir, bin, plan, ran string
}

// newSeededApply lays out a project with a plan JSON and a fake terraform that
// appends the arguments of every call to a file.
func newSeededApply(t *testing.T, plan string) seededApply {
	t.Helper()
	dir := t.TempDir()
	s := seededApply{dir: dir, bin: filepath.Join(dir, "terraform"), plan: filepath.Join(dir, "plan.json"), ran: filepath.Join(dir, "ran.log")}
	script := "#!/bin/sh\necho \"$@\" >> '" + s.ran + "'\n" +
		`if [ "$1" = version ]; then echo '{"terraform_version":"1.14.0","platform":"linux_amd64","provider_selections":{}}'; fi` + "\n" +
		`if [ "$1" = workspace ]; then echo default; fi` + "\n"
	for path, content := range map[string]string{s.bin: script, s.plan: plan, filepath.Join(dir, "main.tf"): "# seeded apply\n"} {
		if err := os.WriteFile(path, []byte(content), 0700); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

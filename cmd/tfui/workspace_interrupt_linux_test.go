//go:build linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// Where terraform shares tfui's process group, tfui leaves the terminal's Ctrl+C to it,
// and the terraform that got it can still end with success.
func TestWorkspaceNew_GivenCtrlCInASharedProcessGroup_WhileItReadsItsSettings_ShouldNotStartTerraformAgain(t *testing.T) {
	registered := holdSignals(t, false)
	s := newSeededApply(t, sessionPlanJSON)
	reading, release := filepath.Join(s.dir, "reading"), filepath.Join(s.dir, "release")
	script := "#!/bin/sh\necho \"$@\" >> '" + s.ran + "'\n" +
		": > '" + reading + "'\nwhile [ ! -e '" + release + "' ]; do sleep 0.02; done\necho default\n"
	if err := os.WriteFile(s.bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	root, session, _ := buildRoot()
	addVerbs(root, session)
	root.SetArgs([]string{"--project", s.dir, "--terraform-bin", s.bin, "workspace", "new", "dev"})
	stderr := &lockedBuffer{}
	session.effects = Effects{Stdout: &lockedBuffer{}, Stderr: stderr}
	stdout := captureProcessStdout(t)
	done := make(chan error, 1)
	go func() { done <- root.Execute() }()

	waitForFile(t, reading)
	awaitInterrupt(t, registered, "tfui to take the signals") <- syscall.SIGINT
	waitFor(t, stderr, "Waiting for terraform to stop")
	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if code, _ := exitStatus(awaitInterrupt(t, done, "tfui to end")); code != 130 {
		t.Errorf("exit code %d, want 130", code)
	}
	if got := stdout(); got != "" {
		t.Errorf("stdout = %q, want nothing", got)
	}
	if calls := s.calls(t); strings.Contains(calls, "new") {
		t.Errorf("terraform started again after the signal: %q", calls)
	}
}

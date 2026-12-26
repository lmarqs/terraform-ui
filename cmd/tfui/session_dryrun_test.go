package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/macro"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	tfexec "github.com/lmarqs/terraform-ui/internal/terraform/exec"
	"github.com/lmarqs/terraform-ui/internal/ui"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/spf13/cobra"
)

func TestBuildService_GivenDryRun_ShouldPickTheRecordingService(t *testing.T) {
	tests := []struct {
		name          string
		session       Session
		wantRecording bool
	}{
		{name: "live run", session: Session{}, wantRecording: false},
		{name: "dry run", session: Session{dryRun: true}, wantRecording: true},
		{name: "macro run", session: Session{macro: MacroSpec{TapeURI: "tape.txt"}}, wantRecording: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.session.cfg = config.Config{Dir: t.TempDir()}
			svc, recorder, err := tt.session.buildService()
			if err != nil {
				t.Fatalf("buildService() error = %v", err)
			}
			if tt.wantRecording {
				if _, ok := svc.(*terraform.MacroService); !ok || recorder == nil {
					t.Fatalf("buildService() = %T, recorder %v; want the MacroService as both", svc, recorder)
				}
				return
			}
			if _, ok := svc.(*tfexec.ExecService); !ok || recorder != nil {
				t.Fatalf("buildService() = %T, recorder %v; want the ExecService and no recorder", svc, recorder)
			}
		})
	}
}

func TestDryRunFlag_GivenRoot_ShouldScopeItToTheRootCommandOnly(t *testing.T) {
	root, session, _ := buildRoot()
	plan := buildPlanCommand(session)
	root.AddCommand(plan)
	if root.LocalNonPersistentFlags().Lookup("dry-run") == nil {
		t.Error("dry-run must be a local flag of the root command")
	}
	if root.PersistentFlags().Lookup("dry-run") != nil {
		t.Error("root must not carry a persistent dry-run flag")
	}
	if plan.Flags().Lookup("dry-run") != nil {
		t.Error("plan must not inherit dry-run")
	}
}

func TestDryRunFlag_GivenPassthroughArgs_ShouldWarnOnlyOnALiveRun(t *testing.T) {
	for _, tc := range []struct {
		name        string
		args        []string
		wantDryRun  bool
		wantWarning string
	}{
		{name: "live run", wantWarning: "warning: ignoring arguments after --: -compact-warnings; only a -macro or -dry-run run records them\n"},
		{name: "dry run", args: []string{"-dry-run"}, wantDryRun: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, session, extraArgs := buildRoot()
			var stdout, stderr bytes.Buffer
			session.effects = Effects{Stdout: &stdout, Stderr: &stderr}
			root.SilenceUsage, root.SilenceErrors = true, true
			root.RunE = func(*cobra.Command, []string) error { return nil }
			*extraArgs = []string{"-compact-warnings"}
			root.SetArgs(normalizeArgs(append([]string{"--project", t.TempDir()}, tc.args...)))
			if err := root.Execute(); err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if session.dryRun != tc.wantDryRun {
				t.Errorf("session.dryRun = %v, want %v", session.dryRun, tc.wantDryRun)
			}
			if got := stderr.String(); got != tc.wantWarning {
				t.Errorf("stderr = %q, want %q", got, tc.wantWarning)
			}
		})
	}
}

func TestRecordedConsole_GivenDryRun_ShouldStartNoTerraform(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "ran")
	binary := filepath.Join(dir, "terraform")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\n: > '"+marker+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	session := &Session{cfg: config.Config{Dir: dir, Terraform: config.TerraformConfig{Bin: binary}}, dryRun: true}
	svc, recorder, err := session.buildService()
	if err != nil {
		t.Fatal(err)
	}

	_, err = svc.Console(context.Background(), "1+1")

	if !errors.Is(err, sdk.ErrNotRun) {
		t.Errorf("Console() error = %v, want ErrNotRun", err)
	}
	if commands := recorder.Commands(); len(commands) != 1 || commands[0].Verb != "console" {
		t.Errorf("recorded = %v, want the one console command", commands)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("the dry run started terraform")
	}
}

func TestDryRunConsole_GivenASmallScreen_ShouldShowThatNothingRanFirst(t *testing.T) {
	for _, size := range []struct{ width, height int }{{40, 8}, {40, 9}, {40, 10}} {
		t.Run(fmt.Sprintf("%dx%d", size.width, size.height), func(t *testing.T) {
			session := &Session{cfg: config.Config{Dir: t.TempDir(), PreloadedData: true}, dryRun: true}
			svc, _, err := session.buildService()
			if err != nil {
				t.Fatal(err)
			}
			driver := macro.NewDriver(ui.NewApp(session.cfg, svc, buildRegistry(svc, session.cfg, nil), nil), size.width, size.height)
			driver.Init()

			for _, key := range []string{"~", "1", "enter", "2", "enter"} {
				driver.SendKey(key)
			}

			// The history starts below the frame's top border.
			_, history, found := strings.Cut(driver.View(), "┌")
			_, history, _ = strings.Cut(history, "\n")
			first, _, _ := strings.Cut(history, "\n")
			if !found || !strings.Contains(first, "Not evaluated") {
				t.Errorf("first history row = %q, want the note:\n%s", first, driver.View())
			}
		})
	}
}

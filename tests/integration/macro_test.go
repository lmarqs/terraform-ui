//go:build integration

package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMacro(t *testing.T) {
	projectRoot := findProjectRoot()
	planFixture := filepath.Join(projectRoot, "tests", "fixtures", "plan.json")
	stateFixture := filepath.Join(projectRoot, "tests", "fixtures", "state.json")
	tapeDir := filepath.Join(projectRoot, "tests", "fixtures", "tapes", "macro")

	tape := func(name string) string { return filepath.Join(tapeDir, name) }

	tests := []struct {
		name       string
		tapeFile   string
		args       []string
		setup      func(t *testing.T) []string
		cwdFunc    func(t *testing.T) string
		assertFile string // when set, asserts the file exists relative to cwd after run
		wantExit   int
		wantStderr string
		wantStdout string
		wantCmd    string // recorded command after "terraform -chdir=<cwd> "
	}{
		{
			name:     "risk actions nested attributes and long plan",
			tapeFile: tape("risk_render.tape"),
			args:     []string{"-plan", filepath.Join(projectRoot, "tests", "fixtures", "risk-render-plan.json")},
			wantExit: 0,
		},
		{
			name:     "blast radius opened cold requests its assessment",
			tapeFile: tape("blastradius_render.tape"),
			args:     []string{"-plan", filepath.Join(projectRoot, "tests", "fixtures", "plan.json")},
			wantExit: 0,
		},
		{
			name:     "risk list jumps pans and wraps like plan",
			tapeFile: tape("risk_navigation.tape"),
			args:     []string{"-plan", filepath.Join(projectRoot, "tests", "fixtures", "risk-render-plan.json")},
			wantExit: 0,
		},
		{
			name:     "plan and risk page by the rows on the screen",
			tapeFile: tape("paging.tape"),
			args:     []string{"-plan", filepath.Join(projectRoot, "tests", "fixtures", "risk-render-plan.json")},
			wantExit: 0,
		},
		{
			name:     "risk opened from plan returns to plan",
			tapeFile: tape("risk_from_plan.tape"),
			args:     []string{"-plan", filepath.Join(projectRoot, "tests", "fixtures", "risk-render-plan.json")},
			wantExit: 0,
		},
		{
			name:     "partly unknown attribute keeps its known keys",
			tapeFile: tape("partly_unknown.tape"),
			args:     []string{"-plan", filepath.Join(projectRoot, "tests", "fixtures", "partly-unknown-plan.json")},
			wantExit: 0,
		},
		{
			name:     "phantom opened cold lists the plan's phantom changes",
			tapeFile: tape("phantom_cold.tape"),
			args:     []string{"-plan", filepath.Join(projectRoot, "tests", "fixtures", "phantom-plan.json")},
			wantExit: 0,
		},
		{
			name:     "phantom opened cold plans although the risk policy is unavailable",
			tapeFile: tape("phantom_cold_broken_policy.tape"),
			args:     []string{"-plan", filepath.Join(projectRoot, "tests", "fixtures", "phantom-plan.json"), "-project", filepath.Join(projectRoot, "tests", "fixtures", "risk-policy-unavailable")},
			wantExit: 0,
		},
		{
			name:     "risk selected policy unavailable",
			tapeFile: tape("risk-policy-unavailable.tape"),
			args:     []string{"-plan", filepath.Join(projectRoot, "tests", "fixtures", "plan.json"), "-project", filepath.Join(projectRoot, "tests", "fixtures", "risk-policy-unavailable")},
			wantExit: 0,
		},
		{
			name:     "risk retry from a failed assessment",
			tapeFile: tape("risk_retry.tape"),
			args:     []string{"-plan", filepath.Join(projectRoot, "tests", "fixtures", "plan.json"), "-project", filepath.Join(projectRoot, "tests", "fixtures", "risk-policy-unavailable")},
			wantExit: 0,
		},
		{
			name:     "risk empty assessment excludes no-op and read",
			tapeFile: tape("risk_empty.tape"),
			args:     []string{"-plan", filepath.Join(projectRoot, "tests", "fixtures", "risk-empty-plan.json")},
			wantExit: 0,
		},
		{
			name:     "risk explicit none classification",
			tapeFile: tape("risk_none.tape"),
			args:     []string{"-plan", filepath.Join(projectRoot, "tests", "fixtures", "risk-partial-plan.json"), "-project", filepath.Join(projectRoot, "tests", "fixtures", "risk-none")},
			wantExit: 0,
		},
		{
			name:     "risk partial assessment retains failures and classifications",
			tapeFile: tape("risk_partial.tape"),
			args:     []string{"-plan", filepath.Join(projectRoot, "tests", "fixtures", "risk-partial-plan.json"), "-project", filepath.Join(projectRoot, "tests", "fixtures", "risk-partial")},
			wantExit: 0,
		},
		{
			name:     "home menu visible after init",
			tapeFile: tape("home_menu.tape"),
			args:     []string{"-plan", planFixture},
			wantExit: 0,
		},
		{
			name:       "assert failure exits 1",
			tapeFile:   tape("assert_failure.tape"),
			args:       []string{"-plan", planFixture},
			wantExit:   1,
			wantStderr: "assertion failed",
		},
		{
			name:       "syntax error exits 2",
			tapeFile:   tape("syntax_error.tape"),
			args:       []string{"-plan", planFixture},
			wantExit:   2,
			wantStderr: "unknown command",
		},
		{
			name:     "navigate to plan and verify resources",
			tapeFile: tape("plan_resources.tape"),
			args:     []string{"-plan", planFixture},
			wantExit: 0,
		},
		{
			name:     "one q after a plan run leaves Plan",
			tapeFile: tape("plan_quit.tape"),
			args:     []string{"-plan", planFixture},
			wantExit: 0,
		},
		{
			name:     "one q after the chdir picker leaves Context",
			tapeFile: tape("context_quit.tape"),
			args:     []string{"-plan", planFixture},
			setup: func(t *testing.T) []string {
				t.Helper()
				dir := t.TempDir()
				for _, m := range []string{"modules/vpc", "modules/ecs"} {
					if err := os.MkdirAll(filepath.Join(dir, m), 0755); err != nil {
						t.Fatalf("mkdir: %v", err)
					}
				}
				hcl := "member \"modules/vpc\" {}\nmember \"modules/ecs\" {}\n"
				if err := os.WriteFile(filepath.Join(dir, "tfui.hcl"), []byte(hcl), 0644); err != nil {
					t.Fatalf("write tfui.hcl: %v", err)
				}
				return []string{"-project", dir}
			},
			wantExit: 0,
		},
		{
			name:       "screenshot writes file",
			tapeFile:   tape("screenshot.tape"),
			args:       []string{"-plan", planFixture},
			cwdFunc:    func(t *testing.T) string { return t.TempDir() },
			assertFile: "screenshot.txt",
			wantExit:   0,
		},
		{
			name:     "macro without plan or state navigates to init",
			tapeFile: tape("init_navigate.tape"),
			setup: func(t *testing.T) []string {
				t.Helper()
				dir := t.TempDir()
				vpcDir := filepath.Join(dir, "modules", "vpc")
				if err := os.MkdirAll(vpcDir, 0755); err != nil {
					t.Fatalf("mkdir: %v", err)
				}
				if err := os.WriteFile(filepath.Join(vpcDir, "main.tf"), []byte("resource \"aws_vpc\" \"main\" {}\n"), 0644); err != nil {
					t.Fatalf("write main.tf: %v", err)
				}
				if err := os.WriteFile(filepath.Join(dir, "tfui.hcl"), []byte("member \"modules/vpc\" {}\n"), 0644); err != nil {
					t.Fatalf("write tfui.hcl: %v", err)
				}
				return []string{"-project", dir}
			},
			wantExit: 0,
		},
		{
			name:     "empty tape succeeds",
			tapeFile: tape("empty.tape"),
			args:     []string{"-plan", planFixture},
			wantExit: 0,
		},
		{
			name:     "resize command",
			tapeFile: tape("resize.tape"),
			args:     []string{"-plan", planFixture},
			wantExit: 0,
		},
		{
			name:     "apply outputs command to stdout",
			tapeFile: tape("apply_record.tape"),
			args:     []string{"-plan", planFixture, "-state", stateFixture},
			wantExit: 0,
			wantCmd:  "apply ",
		},
		{
			name:     "apply confirmation shows what the plan changes",
			tapeFile: tape("apply_confirm_details.tape"),
			args:     []string{"-plan", filepath.Join(projectRoot, "tests", "fixtures", "risk-render-plan.json")},
			wantExit: 0,
			wantCmd:  "apply ",
		},
		{
			// ADR-0019: targets belong on plan, never on apply. Scoping a
			// targeted apply means generating a targeted plan file first; the
			// apply command itself only references the resulting plan file.
			name:     "targeted plan records plan command with targets",
			tapeFile: tape("apply_targeted.tape"),
			args:     []string{"-plan", planFixture, "-state", stateFixture},
			wantExit: 0,
			wantCmd:  "plan -out=",
		},
		{
			// Plan owns all replanning: pinning AFTER an initial plan must
			// make a run a second, targeted plan and show it; a on that plan
			// applies it. Without it the user would apply the stale
			// (un-targeted) plan file.
			name:       "pin after plan records targeted replan before apply",
			tapeFile:   tape("apply_after_pin_replans.tape"),
			args:       []string{"-plan", planFixture, "-state", stateFixture},
			wantExit:   0,
			wantStdout: "-target=aws_instance.web",
		},
		{
			name:     "plan records plan command",
			tapeFile: tape("plan_record.tape"),
			args:     []string{"-plan", planFixture, "-state", stateFixture},
			wantExit: 0,
			wantCmd:  "plan -out=",
		},
		{
			name:     "plan mode key records a destroy plan",
			tapeFile: tape("plan_destroy.tape"),
			setup: func(t *testing.T) []string {
				t.Helper()
				return []string{"-project", t.TempDir()}
			},
			wantExit:   0,
			wantStdout: "-destroy",
		},
		{
			name:     "console records its command without running terraform",
			tapeFile: tape("console_records.tape"),
			args:     []string{"-plan", planFixture},
			setup: func(t *testing.T) []string {
				t.Helper()
				bin := t.TempDir()
				marker := filepath.Join(bin, "ran")
				script := "#!/bin/sh\necho \"$0 $*\" >> '" + marker + "'\n"
				for _, name := range []string{"terraform", "tofu"} {
					if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0755); err != nil {
						t.Fatalf("write fake %s: %v", name, err)
					}
				}
				t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
				t.Cleanup(func() {
					if ran, err := os.ReadFile(marker); err == nil {
						t.Errorf("macro mode ran terraform: %s", ran)
					}
				})
				return nil
			},
			wantExit: 0,
			wantCmd:  "console </dev/null",
		},
		{
			name:     "state list is a data fetch not recorded",
			tapeFile: tape("state_browse.tape"),
			args:     []string{"-plan", planFixture, "-state", stateFixture},
			wantExit: 0,
		},
		{
			name:     "state q in details returns to the list",
			tapeFile: tape("state_detail_quit.tape"),
			args:     []string{"-plan", planFixture, "-state", stateFixture},
			wantExit: 0,
		},
		{
			name:     "unpin all after home ends the pinned-only view",
			tapeFile: tape("unpin_all_ends_pinned_only.tape"),
			args:     []string{"-plan", planFixture, "-state", stateFixture},
			wantExit: 0,
		},
		{
			name:     "state filter keeps typed shortcut keys",
			tapeFile: tape("filter_keeps_keys.tape"),
			args:     []string{"-plan", planFixture, "-state", stateFixture},
			wantExit: 0,
		},
		{
			name:     "state delete outputs state rm command",
			tapeFile: tape("state_delete.tape"),
			args:     []string{"-plan", planFixture, "-state", stateFixture},
			wantExit: 0,
			wantCmd:  "state rm aws_instance.web",
		},
		{
			name:     "state taint outputs taint command",
			tapeFile: tape("state_taint.tape"),
			args:     []string{"-plan", planFixture, "-state", stateFixture},
			wantExit: 0,
			wantCmd:  "taint aws_instance.web",
		},
		{
			name:     "enter leaves the taint confirmation open",
			tapeFile: tape("state_taint_enter.tape"),
			args:     []string{"-plan", planFixture, "-state", stateFixture},
			wantExit: 0,
			wantCmd:  "taint aws_instance.web",
		},
		{
			name:     "state untaint outputs untaint command",
			tapeFile: tape("state_untaint.tape"),
			args:     []string{"-plan", planFixture, "-state", stateFixture},
			wantExit: 0,
			wantCmd:  "untaint aws_instance.web",
		},
		{
			name:     "state import outputs import command",
			tapeFile: tape("state_import.tape"),
			args:     []string{"-plan", planFixture, "-state", stateFixture},
			wantExit: 0,
			wantCmd:  "import aws_instance.web i-123",
		},
		{
			name:     "import from state keeps the address under the cursor",
			tapeFile: tape("import_from_state.tape"),
			args:     []string{"-plan", filepath.Join(projectRoot, "demo", "fixtures", "plan-large.json"), "-state", filepath.Join(projectRoot, "demo", "fixtures", "state-large.json")},
			wantExit: 0,
			wantCmd:  "import module.compute.aws_iam_role.app i-123456",
		},
		{
			name:     "state move outputs state mv command",
			tapeFile: tape("state_move.tape"),
			args:     []string{"-plan", planFixture, "-state", stateFixture},
			wantExit: 0,
			wantCmd:  "state mv aws_instance.web aws_instance.new",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"-macro", tt.tapeFile}, tt.args...)
			if tt.setup != nil {
				args = append(args, tt.setup(t)...)
			}

			cwd := ""
			if tt.cwdFunc != nil {
				cwd = tt.cwdFunc(t)
			}

			stdout, stderr, err := runTfuiIn(cwd, args...)

			exitCode := 0
			if err != nil {
				if ee, ok := err.(*exec.ExitError); ok {
					exitCode = ee.ExitCode()
				} else {
					t.Fatalf("unexpected error type: %v", err)
				}
			}

			if exitCode != tt.wantExit {
				t.Errorf("exit code = %d, want %d\nstderr: %s", exitCode, tt.wantExit, stderr)
			}

			if tt.wantStderr != "" && !strings.Contains(stderr, tt.wantStderr) {
				t.Errorf("stderr = %q, want to contain %q", stderr, tt.wantStderr)
			}

			if tt.wantCmd != "" {
				if want := recorded(t, cwd, tt.wantCmd); !strings.Contains(stdout, want) {
					t.Errorf("stdout = %q, want to contain %q", stdout, want)
				}
			}

			if tt.wantStdout != "" && !strings.Contains(stdout, tt.wantStdout) {
				t.Errorf("stdout = %q, want to contain %q", stdout, tt.wantStdout)
			}

			if tt.assertFile != "" {
				if _, err := os.Stat(filepath.Join(cwd, tt.assertFile)); err != nil {
					t.Errorf("expected file %q in cwd not created: %v", tt.assertFile, err)
				}
			}
		})
	}
}

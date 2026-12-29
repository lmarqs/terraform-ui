package ui

import (
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestWorkspaceSwitch_GivenNewRootDefaults_ShouldRunWithThem(t *testing.T) {
	m := newMemberApp(t, memberRun{files: map[string]string{"tfui.hcl": "defaults {\n  var_file \"old.tfvars\" {}\n}\n"}})
	m.begin()
	writePolicyFile(t, m.dir, "tfui.hcl", "defaults {\n  parallelism = 7\n  var_file \"new.tfvars\" {}\n}\n")

	m.press("w")
	m.press("js")

	if got := m.app.holder.current; got.Workspace != "staging" || m.varFiles() != "new.tfvars" || got.Parallelism != "7" {
		t.Errorf("on %s with %q and parallelism %q, want staging with the new defaults", got.Workspace, m.varFiles(), got.Parallelism)
	}
}

const (
	goodRoot   = "member \"m\" {}\nmember \"other\" {}\n"
	goodMember = "var_file \"m.tfvars\" {}\n"
)

// badSettings are files that no session may use. The root file has members, or is the
// member file of the project root when own is set.
var badSettings = map[string]struct {
	root, member string
	own          bool
	want         string
}{
	"root: syntax":             {root: goodRoot + unterminated, want: "/tfui.hcl:3: "},
	"root: unread block":       {root: goodRoot + "chdir {}\n", want: `/tfui.hcl:3: Unsupported block type: `},
	"root: misplaced argument": {root: goodRoot + "lock = true\n", want: `/tfui.hcl:3: Unsupported argument: `},
	"root: wrong type":         {root: goodRoot + "defaults {\n  parallelism = \"many\"\n}\n", want: `/tfui.hcl:4: Unsuitable value type: `},
	"root: null lock":          {root: goodRoot + "defaults {\n  lock = null\n}\n", want: `/tfui.hcl:4: Unsuitable value type: `},
	"root: empty bin":          {root: goodRoot + "terraform {\n  bin = \"\"\n}\n", want: `/tfui.hcl:4: Empty value: `},
	"root: unknown plugin":     {root: goodRoot + "defaults {\n  plugin \"rsik\" {}\n}\n", want: `/tfui.hcl:4: `},
	"root: unknown option":     {root: goodRoot + "defaults {\n  plugin \"state\" {\n    color = 1\n  }\n}\n", want: `/tfui.hcl:5: plugin "state" has no option "color"`},

	"root as member: lock_timeout": {own: true, root: "workspace \"staging\" {\n  lock_timeout = \"\"\n}\n", want: `/tfui.hcl:2: Empty value: `},
	"root as member: root block":   {own: true, root: "terraform {}\nvar_file \"a\" {}\n", want: `/tfui.hcl:2: Unsupported block type: `},

	"member: syntax":          {member: unterminated, want: "/m/tfui.hcl:1: "},
	"member: root block":      {member: "terraform {}\n", want: `/m/tfui.hcl:1: Unsupported block type: `},
	"member: unread argument": {member: "lock = true\n", want: `/m/tfui.hcl:1: Unsupported argument: `},
	"member: wrong type":      {member: "var \"a\" {\n  value = []\n}\n", want: `/m/tfui.hcl:2: Unsuitable value type: `},
	"member: pattern":         {member: "workspace \"dev-[\" {}\n", want: `/m/tfui.hcl:1: Invalid workspace: `},
	"member: empty workspace": {member: "workspace \"\" {}\n", want: `/m/tfui.hcl:1: Invalid workspace: `},
	"member: repeated":        {member: "workspace \"a\" {}\nworkspace \"a\" {}\n", want: `/m/tfui.hcl:2: Duplicate block: `},
}

func TestSettings_GivenABadFile_ShouldGiveTheSameErrorAtStartupOnAPickAndOnAWorkspaceSwitch(t *testing.T) {
	for name, tc := range badSettings {
		t.Run(name, func(t *testing.T) {
			// start opens the member that chdir names on good files and then breaks them.
			start := func(chdir string) *memberApp {
				files := map[string]string{"tfui.hcl": goodRoot, "m/tfui.hcl": goodMember, "other/tfui.hcl": ""}
				if tc.own {
					files["tfui.hcl"] = "" // the project root is the only member
				}
				m := newMemberApp(t, memberRun{files: files, cfg: config.Config{Chdir: chdir}})
				m.begin()
				if tc.root != "" {
					writePolicyFile(t, m.dir, "tfui.hcl", tc.root)
				}
				if tc.member != "" {
					writePolicyFile(t, m.dir, "m/tfui.hcl", tc.member)
				}
				return m
			}
			member, elsewhere := "m", "other"
			if tc.own {
				member, elsewhere = "", ""
			}
			check := func(when, dir, message string) {
				t.Helper()
				if !strings.HasPrefix(message, dir+tc.want) {
					t.Errorf("%s: error = %q, want %q", when, message, tc.want)
				}
			}
			unchanged := func(m *memberApp, when string, act func()) {
				t.Helper()
				context, settings := m.app.holder.current, m.app.holder.settings
				act()
				if m.app.holder.current != context || m.app.holder.settings != settings {
					t.Errorf("%s: the Context or its settings changed", when)
				}
			}

			m := start(member)
			err := NewApp(config.Config{Dir: m.dir, Chdir: member}, m.svc, m.app.registry, m.app.load).ConfigError()
			if err == nil {
				t.Fatal("startup: no error")
			}
			check("startup", m.dir, err.Error())

			unchanged(m, "workspace switch", func() {
				m.press("w")
				m.press("js")
			})
			assertFitsShowing(t, m, m.dir+tc.want)

			m = start(elsewhere)
			unchanged(m, "pick", func() { m.send(sdk.ContextSwitchRequestMsg{Chdir: sdk.Chdir(member), Closes: "chdir"}) })
			check("pick", m.dir, m.app.commandError)
		})
	}
}

func TestSettings_GivenNewDefaults_ShouldUseThemOnEverySwitch(t *testing.T) {
	m := newMemberApp(t, memberRun{files: map[string]string{"tfui.hcl": goodRoot, "m/tfui.hcl": goodMember}, cfg: config.Config{Chdir: "m"}})
	logSettings(m.svc)
	m.begin()

	writePolicyFile(t, m.dir, "tfui.hcl", goodRoot+"defaults {\n  parallelism = 3\n}\n")
	m.press("w")
	m.press("js")
	if got := m.app.holder.current; got.Workspace != "staging" || got.Parallelism != "3" || m.varFiles() != "m.tfvars" {
		t.Errorf("after a workspace switch: %+v, want parallelism 3 and m.tfvars", got)
	}
	m.boundSettings(t)

	writePolicyFile(t, m.dir, "tfui.hcl", goodRoot+"defaults {\n  lock_timeout = \"9s\"\n}\n")
	m.send(sdk.ContextSwitchRequestMsg{Chdir: "other", Closes: "chdir"})
	if got := m.app.holder.current; got.Chdir != "other" || got.Parallelism != "" || got.LockTimeout != "9s" {
		t.Errorf("after a pick: %+v, want only lock_timeout 9s", got)
	}
	m.boundSettings(t)
}

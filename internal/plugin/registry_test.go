package plugin

import (
	"errors"
	"maps"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// mockPlugin implements the Plugin interface for testing purposes.
type mockPlugin struct {
	id          string
	name        string
	description string
	configured  map[string]interface{}
	ready       bool
}

func (m *mockPlugin) ID() string                         { return m.id }
func (m *mockPlugin) Name() string                       { return m.name }
func (m *mockPlugin) Description() string                { return m.description }
func (m *mockPlugin) Init(_ *PluginDeps) tea.Cmd         { return nil }
func (m *mockPlugin) Update(_ tea.Msg) (Plugin, tea.Cmd) { return m, nil }
func (m *mockPlugin) View(_, _ int) string               { return "mock view" }
func (m *mockPlugin) Configure(cfg map[string]interface{}) error {
	m.configured = cfg
	return nil
}
func (m *mockPlugin) Ready() bool { return m.ready }

func newMockFactory(id, name string) PluginFactory {
	return func(_ terraform.Service) Plugin {
		return &mockPlugin{
			id:    id,
			name:  name,
			ready: true,
		}
	}
}

func TestNewRegistry(t *testing.T) {
	r := NewRegistry()

	if r == nil {
		t.Fatal("NewRegistry() returned nil")
	}
	if len(r.plugins) != 0 {
		t.Errorf("NewRegistry().plugins length = %d, want 0", len(r.plugins))
	}
	if len(r.byKey) != 0 {
		t.Errorf("NewRegistry().byKey length = %d, want 0", len(r.byKey))
	}
	if len(r.byID) != 0 {
		t.Errorf("NewRegistry().byID length = %d, want 0", len(r.byID))
	}
	if len(r.factories) != 0 {
		t.Errorf("NewRegistry().factories length = %d, want 0", len(r.factories))
	}
}

func TestRegisterFactory(t *testing.T) {
	r := NewRegistry()

	r.RegisterFactory("plan", newMockFactory("plan", "Plan"), PluginMeta{Keybinding: "p", MenuVisible: true})
	r.RegisterFactory("state", newMockFactory("state", "State"), PluginMeta{Keybinding: "s", MenuVisible: true})

	if len(r.factories) != 2 {
		t.Errorf("factories length = %d, want 2", len(r.factories))
	}

	if _, ok := r.factories["plan"]; !ok {
		t.Error("factory 'plan' not registered")
	}
	if _, ok := r.factories["state"]; !ok {
		t.Error("factory 'state' not registered")
	}
}

func TestBuild_CreatesPlugins(t *testing.T) {
	r := NewRegistry()
	r.RegisterFactory("plan", newMockFactory("plan", "Plan"), PluginMeta{Keybinding: "p", MenuVisible: true})
	r.RegisterFactory("state", newMockFactory("state", "State"), PluginMeta{Keybinding: "s", MenuVisible: true})

	r.Build(nil, nil)

	if len(r.plugins) != 2 {
		t.Fatalf("Build() plugins length = %d, want 2", len(r.plugins))
	}
}

func TestBuild_DisabledConfigSkipsPlugin(t *testing.T) {
	r := NewRegistry()
	r.RegisterFactory("plan", newMockFactory("plan", "Plan"), PluginMeta{Keybinding: "p", MenuVisible: true})
	r.RegisterFactory("state", newMockFactory("state", "State"), PluginMeta{Keybinding: "s", MenuVisible: true})

	falseVal := false
	configs := map[string]config.PluginConfig{
		"state": {Enabled: &falseVal},
	}

	r.Build(nil, configs)

	if len(r.plugins) != 1 {
		t.Fatalf("Build() with disabled plugin: plugins length = %d, want 1", len(r.plugins))
	}

	if r.plugins[0].Name() != "Plan" {
		t.Errorf("Build() remaining plugin = %q, want %q", r.plugins[0].Name(), "Plan")
	}
}

// optionPlugin reads the given options and rejects its configuration with err.
type optionPlugin struct {
	mockPlugin
	options []string
	err     error
}

func (p *optionPlugin) Options() []string { return p.options }
func (p *optionPlugin) Configure(cfg map[string]interface{}) error {
	p.configured = cfg
	return p.err
}

func TestBuild_GivenReadOptions_ShouldConfigureThePlugin(t *testing.T) {
	r := NewRegistry()
	r.RegisterFactory("risk", func(_ terraform.Service) Plugin {
		return &optionPlugin{mockPlugin: mockPlugin{id: "risk"}, options: []string{"threshold", "label"}}
	}, PluginMeta{})
	options := map[string]interface{}{"threshold": "high", "label": "x"}

	if err := r.Build(nil, map[string]config.PluginConfig{"risk": {Options: options}}); err != nil {
		t.Fatalf("Build() = %v, want no error", err)
	}

	plg, ok := r.ByID("risk")
	if !ok {
		t.Fatal("risk is not registered")
	}
	if got := plg.(*optionPlugin).configured; !maps.Equal(got, options) {
		t.Errorf("configured with %v, want %v", got, options)
	}
}

func TestBuild_GivenUnusableConfig_ShouldReturnTheErrorAtItsLine(t *testing.T) {
	disabled := false
	options := func(names ...string) map[string]interface{} {
		values := map[string]interface{}{}
		for _, name := range names {
			values[name] = "x"
		}
		return values
	}
	at := func(line int, optionLines map[string]int) config.PluginSource {
		return config.PluginSource{Path: "p/tfui.hcl", Line: line, OptionLines: optionLines}
	}
	hinted := sdk.DiagnosticError{Code: sdk.ErrorConfigurationInvalid, Hint: "use threshold"}
	for _, tc := range []struct {
		name      string
		configs   map[string]config.PluginConfig
		configure error // what risk's Configure returns
		want      string
	}{
		{
			name:    "unknown plugin",
			configs: map[string]config.PluginConfig{"rsk": {Source: at(2, nil)}},
			want:    "p/tfui.hcl:2: no plugin is called \"rsk\"\n\nhint: plugins are risk, state",
		},
		{
			name:      "rejected option with a hint",
			configs:   map[string]config.PluginConfig{"risk": {Options: options("level"), Source: at(2, map[string]int{"level": 4})}},
			configure: &sdk.OptionError{Option: "level", Err: hinted},
			want:      "p/tfui.hcl:4: plugin \"risk\" rejects option \"level\"\n\nhint: use threshold",
		},
		{
			name:      "rejected option without a hint",
			configs:   map[string]config.PluginConfig{"risk": {Options: options("level"), Source: at(2, map[string]int{"level": 4})}},
			configure: &sdk.OptionError{Option: "level", Err: errors.New("level is gone")},
			want:      "p/tfui.hcl:4: plugin \"risk\" rejects option \"level\"\n\nhint: level is gone",
		},
		{
			name:      "rejected options as a whole",
			configs:   map[string]config.PluginConfig{"risk": {Options: options("threshold"), Source: at(2, map[string]int{"threshold": 4})}},
			configure: errors.New("no two alike"),
			want:      "p/tfui.hcl:2: plugin \"risk\" rejects its options: no two alike",
		},
		{
			name:      "rejected option before an unread one",
			configs:   map[string]config.PluginConfig{"risk": {Options: options("threshhold", "level"), Source: at(2, map[string]int{"threshhold": 3, "level": 4})}},
			configure: &sdk.OptionError{Option: "level", Err: hinted},
			want:      "p/tfui.hcl:4: plugin \"risk\" rejects option \"level\"\n\nhint: use threshold",
		},
		{
			name:    "option the plugin does not read",
			configs: map[string]config.PluginConfig{"risk": {Options: options("threshold", "threshhold"), Source: at(2, map[string]int{"threshold": 3, "threshhold": 4})}},
			want:    "p/tfui.hcl:4: plugin \"risk\" has no option \"threshhold\"\n\nhint: plugin \"risk\" reads enabled, threshold",
		},
		{
			name:    "option of a plugin that reads none",
			configs: map[string]config.PluginConfig{"state": {Options: options("sort"), Source: at(2, map[string]int{"sort": 3})}},
			want:    "p/tfui.hcl:3: plugin \"state\" has no option \"sort\"\n\nhint: plugin \"state\" reads only enabled",
		},
		{
			name:    "disabled plugin",
			configs: map[string]config.PluginConfig{"risk": {Enabled: &disabled, Options: options("threshhold"), Source: at(2, map[string]int{"threshhold": 4})}},
			want:    "p/tfui.hcl:4: plugin \"risk\" has no option \"threshhold\"\n\nhint: plugin \"risk\" reads enabled, threshold",
		},
		{
			name: "several errors",
			configs: map[string]config.PluginConfig{
				"rsk":   {Source: at(9, nil)},
				"state": {Options: options("sort", "order", "size"), Source: at(5, map[string]int{"sort": 8, "order": 6, "size": 7})},
				"risk":  {Options: options("threshhold"), Source: at(10, map[string]int{"threshhold": 11})},
			},
			want: "p/tfui.hcl:6: plugin \"state\" has no option \"order\"\n\nhint: plugin \"state\" reads only enabled",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := NewRegistry()
			r.RegisterFactory("state", newMockFactory("state", "State"), PluginMeta{})
			r.RegisterFactory("risk", func(_ terraform.Service) Plugin {
				return &optionPlugin{options: []string{"threshold"}, err: tc.configure}
			}, PluginMeta{})

			if err := r.Check(tc.configs); err == nil || err.Error() != tc.want {
				t.Errorf("Check() = %v, want %q", err, tc.want)
			}
			err := r.Build(nil, tc.configs)

			var located *config.FileError
			if !errors.As(err, &located) || err.Error() != tc.want {
				t.Fatalf("Build() = %v, want a FileError %q", err, tc.want)
			}
		})
	}
}

func TestCheck_GivenABuiltRegistry_ShouldLeaveItsPluginsAsTheyAre(t *testing.T) {
	r := NewRegistry()
	r.RegisterFactory("risk", func(_ terraform.Service) Plugin {
		return &optionPlugin{options: []string{"threshold"}}
	}, PluginMeta{})
	if err := r.Build(nil, nil); err != nil {
		t.Fatal(err)
	}
	before, _ := r.ByID("risk")
	disabled := false

	err := r.Check(map[string]config.PluginConfig{"risk": {Enabled: &disabled, Options: map[string]interface{}{"threshold": "high"}}})

	after, ok := r.ByID("risk")
	if err != nil || !ok || after != before || after.(*optionPlugin).configured != nil {
		t.Errorf("Check() = %v and plugin %+v, want no error and the same plugin", err, after)
	}
}

func TestBuild_NoConfigDefaultsToEnabled(t *testing.T) {
	r := NewRegistry()
	r.RegisterFactory("plan", newMockFactory("plan", "Plan"), PluginMeta{Keybinding: "p", MenuVisible: true})

	// Empty config map means plugin is not mentioned at all
	configs := map[string]config.PluginConfig{}

	r.Build(nil, configs)

	if len(r.plugins) != 1 {
		t.Fatalf("Build() with empty configs: plugins length = %d, want 1", len(r.plugins))
	}
}

func TestAll(t *testing.T) {
	r := NewRegistry()
	r.RegisterFactory("plan", newMockFactory("plan", "Plan"), PluginMeta{Keybinding: "p", MenuVisible: true})
	r.RegisterFactory("state", newMockFactory("state", "State"), PluginMeta{Keybinding: "s", MenuVisible: true})
	r.Build(nil, nil)

	all := r.All()
	if len(all) != 2 {
		t.Errorf("All() length = %d, want 2", len(all))
	}
}

func TestByKey(t *testing.T) {
	r := NewRegistry()
	r.RegisterFactory("plan", newMockFactory("plan", "Plan"), PluginMeta{Keybinding: "p", MenuVisible: true})
	r.RegisterFactory("state", newMockFactory("state", "State"), PluginMeta{Keybinding: "s", MenuVisible: true})
	r.Build(nil, nil)

	// Find existing key
	p, ok := r.ByKey("p")
	if !ok {
		t.Fatal("ByKey(\"p\") not found")
	}
	if p.Name() != "Plan" {
		t.Errorf("ByKey(\"p\").Name() = %q, want %q", p.Name(), "Plan")
	}

	s, ok := r.ByKey("s")
	if !ok {
		t.Fatal("ByKey(\"s\") not found")
	}
	if s.Name() != "State" {
		t.Errorf("ByKey(\"s\").Name() = %q, want %q", s.Name(), "State")
	}

	// Key not found
	_, ok = r.ByKey("x")
	if ok {
		t.Error("ByKey(\"x\") should not be found")
	}
}

func TestByID(t *testing.T) {
	r := NewRegistry()
	r.RegisterFactory("plan", newMockFactory("plan", "Plan"), PluginMeta{Keybinding: "p", MenuVisible: true})
	r.RegisterFactory("state", newMockFactory("state", "State"), PluginMeta{Keybinding: "s", MenuVisible: true})
	r.Build(nil, nil)

	// Find existing ID
	p, ok := r.ByID("plan")
	if !ok {
		t.Fatal("ByID(\"plan\") not found")
	}
	if p.Name() != "Plan" {
		t.Errorf("ByID(\"plan\").Name() = %q, want %q", p.Name(), "Plan")
	}

	// ID not found
	_, ok = r.ByID("nonexistent")
	if ok {
		t.Error("ByID(\"nonexistent\") should not be found")
	}
}

func TestByKey_EmptyKeyBinding(t *testing.T) {
	r := NewRegistry()
	// Plugin with no key binding
	r.RegisterFactory("nokey", func(_ terraform.Service) Plugin {
		return &mockPlugin{
			id:    "nokey",
			name:  "No Key",
			ready: true,
		}
	}, PluginMeta{Keybinding: "", MenuVisible: false})
	r.Build(nil, nil)

	// Should be findable by ID but not by key
	_, ok := r.ByKey("")
	if ok {
		t.Error("ByKey(\"\") should not find plugins with empty key binding")
	}

	p, ok := r.ByID("nokey")
	if !ok {
		t.Fatal("ByID(\"nokey\") should be found")
	}
	if p.Name() != "No Key" {
		t.Errorf("ByID(\"nokey\").Name() = %q, want %q", p.Name(), "No Key")
	}
}

func TestMenuItems(t *testing.T) {
	r := NewRegistry()
	r.RegisterFactory("context", newMockFactory("context", "Context"), PluginMeta{Keybinding: "", MenuVisible: false})
	r.RegisterFactory("state", newMockFactory("state", "State"), PluginMeta{Keybinding: "s", MenuVisible: true})
	r.RegisterFactory("plan", newMockFactory("plan", "Plan"), PluginMeta{Keybinding: "p", MenuVisible: true})
	r.Build(nil, nil)

	items := r.MenuItems()
	if len(items) != 2 {
		t.Fatalf("MenuItems() length = %d, want 2", len(items))
	}

	// Should be in registration order
	if items[0].Key != "s" {
		t.Errorf("items[0].Key = %q, want %q", items[0].Key, "s")
	}
	if items[0].Name != "State" {
		t.Errorf("items[0].Name = %q, want %q", items[0].Name, "State")
	}
	if items[1].Key != "p" {
		t.Errorf("items[1].Key = %q, want %q", items[1].Key, "p")
	}
	if items[1].Name != "Plan" {
		t.Errorf("items[1].Name = %q, want %q", items[1].Name, "Plan")
	}
}

func TestMenuItems_DisabledPlugin(t *testing.T) {
	r := NewRegistry()
	r.RegisterFactory("state", newMockFactory("state", "State"), PluginMeta{Keybinding: "s", MenuVisible: true})
	r.RegisterFactory("plan", newMockFactory("plan", "Plan"), PluginMeta{Keybinding: "p", MenuVisible: true})

	falseVal := false
	configs := map[string]config.PluginConfig{
		"plan": {Enabled: &falseVal},
	}
	r.Build(nil, configs)

	items := r.MenuItems()
	if len(items) != 1 {
		t.Fatalf("MenuItems() with disabled plugin: length = %d, want 1", len(items))
	}
	if items[0].Name != "State" {
		t.Errorf("items[0].Name = %q, want %q", items[0].Name, "State")
	}
}

func TestMenuVisible_GivenAnID_ShouldReportWhetherTheMenuListsIt(t *testing.T) {
	r := NewRegistry()
	r.RegisterFactory("plan", newMockFactory("plan", "Plan"), PluginMeta{MenuVisible: true})
	r.RegisterFactory("apply", newMockFactory("apply", "Apply"), PluginMeta{Keybinding: "a"})
	r.RegisterFactory("state", newMockFactory("state", "State"), PluginMeta{MenuVisible: true})
	disabled := false
	if err := r.Build(nil, map[string]config.PluginConfig{"state": {Enabled: &disabled}}); err != nil {
		t.Fatalf("Build() = %v, want no error", err)
	}

	for id, want := range map[string]bool{"plan": true, "apply": false, "state": false, "unknown": false} {
		if got := r.MenuVisible(id); got != want {
			t.Errorf("MenuVisible(%q) = %v, want %v", id, got, want)
		}
	}
}

func TestNavBehaviorFor(t *testing.T) {
	r := NewRegistry()
	r.RegisterFactory("state", newMockFactory("state", "State"), PluginMeta{Keybinding: "s", MenuVisible: true, Nav: NavReplace})
	r.RegisterFactory("workspace", newMockFactory("workspace", "Workspace"), PluginMeta{Keybinding: "w", MenuVisible: true, Nav: NavPush})
	r.Build(nil, nil)

	t.Run("ShouldReturnNavPushForPushPlugin", func(t *testing.T) {
		if got := r.NavBehaviorFor("workspace"); got != NavPush {
			t.Errorf("NavBehaviorFor(\"workspace\") = %d, want NavPush (%d)", got, NavPush)
		}
	})

	t.Run("ShouldReturnNavReplaceForReplacePlugin", func(t *testing.T) {
		if got := r.NavBehaviorFor("state"); got != NavReplace {
			t.Errorf("NavBehaviorFor(\"state\") = %d, want NavReplace (%d)", got, NavReplace)
		}
	})

	t.Run("ShouldReturnNavReplaceForUnknownPlugin", func(t *testing.T) {
		if got := r.NavBehaviorFor("nonexistent"); got != NavReplace {
			t.Errorf("NavBehaviorFor(\"nonexistent\") = %d, want NavReplace (%d)", got, NavReplace)
		}
	})
}

func TestBuild_PreservesRegistrationOrder(t *testing.T) {
	r := NewRegistry()
	r.RegisterFactory("alpha", newMockFactory("alpha", "Alpha"), PluginMeta{Keybinding: "a", MenuVisible: true})
	r.RegisterFactory("beta", newMockFactory("beta", "Beta"), PluginMeta{Keybinding: "b", MenuVisible: true})
	r.RegisterFactory("gamma", newMockFactory("gamma", "Gamma"), PluginMeta{Keybinding: "g", MenuVisible: true})
	r.Build(nil, nil)

	all := r.All()
	if len(all) != 3 {
		t.Fatalf("All() length = %d, want 3", len(all))
	}
	if all[0].ID() != "alpha" {
		t.Errorf("All()[0].ID() = %q, want %q", all[0].ID(), "alpha")
	}
	if all[1].ID() != "beta" {
		t.Errorf("All()[1].ID() = %q, want %q", all[1].ID(), "beta")
	}
	if all[2].ID() != "gamma" {
		t.Errorf("All()[2].ID() = %q, want %q", all[2].ID(), "gamma")
	}
}

type shutdownPlugin struct {
	mockPlugin
	shutdowns int
}

func (m *shutdownPlugin) Shutdown() { m.shutdowns++ }

func TestShutdown_ShouldShutDownEveryPluginThatImplementsIt(t *testing.T) {
	first, second := &shutdownPlugin{mockPlugin: mockPlugin{id: "first"}}, &shutdownPlugin{mockPlugin: mockPlugin{id: "second"}}
	r := NewRegistry()
	r.RegisterFactory("first", func(_ terraform.Service) Plugin { return first }, PluginMeta{})
	r.RegisterFactory("plain", newMockFactory("plain", "Plain"), PluginMeta{})
	r.RegisterFactory("second", func(_ terraform.Service) Plugin { return second }, PluginMeta{})
	r.Build(nil, nil)

	r.Shutdown()

	if first.shutdowns != 1 || second.shutdowns != 1 {
		t.Errorf("Shutdown calls = %d, %d, want 1, 1", first.shutdowns, second.shutdowns)
	}
}

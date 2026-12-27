package plugin

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// NavBehavior describes how a plugin enters the navigation.
type NavBehavior int

const (
	// NavReplace destroys the current view and takes its place (lateral navigation).
	NavReplace NavBehavior = iota
	// NavPush preserves the current view so the user can return to it after selection.
	NavPush
	// NavSwitch opens over a Home menu view, which stays as it is until the user returns to it,
	// and takes the place of another NavSwitch view.
	NavSwitch
)

// PluginMeta holds external routing metadata for a plugin. Plugins themselves
// are invocation-agnostic — keybinding and menu visibility are controlled here.
type PluginMeta struct {
	Keybinding  string
	MenuVisible bool
	Nav         NavBehavior
}

// MenuItem represents a menu entry for display on the home screen.
type MenuItem struct {
	Key         string
	Name        string
	Description string
}

// Registry holds all registered plugin factories and their instantiated plugins.
// It supports lookup by key binding or plugin ID.
type Registry struct {
	plugins   []Plugin
	byKey     map[string]Plugin
	byID      map[string]Plugin
	factories map[string]PluginFactory
	meta      map[string]PluginMeta
	order     []string
}

// NewRegistry creates a new empty Registry with no registered factories or plugins.
func NewRegistry() *Registry {
	return &Registry{
		plugins:   make([]Plugin, 0),
		byKey:     make(map[string]Plugin),
		byID:      make(map[string]Plugin),
		factories: make(map[string]PluginFactory),
		meta:      make(map[string]PluginMeta),
		order:     make([]string, 0),
	}
}

// RegisterFactory registers a plugin factory by its unique ID along with its
// routing metadata. The factory is not invoked until Build is called, allowing
// all factories to be registered before configuration is applied.
func (r *Registry) RegisterFactory(id string, factory PluginFactory, meta PluginMeta) {
	r.factories[id] = factory
	r.meta[id] = meta
	r.order = append(r.order, id)
}

// Build instantiates the plugins from the registered factories, configures them
// and registers the enabled ones. Plugins not present in the configs map are
// enabled by default. When a config names something no plugin reads, Build
// returns the *config.FileError nearest the top of the file, and the registry
// is not usable.
func (r *Registry) Build(svc sdk.Service, configs map[string]config.PluginConfig) error {
	plugins, err := r.instantiate(svc, configs)
	if err != nil {
		return err
	}
	for _, id := range r.order {
		if !configs[id].IsEnabled() {
			continue
		}
		plg := plugins[id]
		r.plugins = append(r.plugins, plg)
		if key := r.meta[id].Keybinding; key != "" {
			r.byKey[key] = plg
		}
		r.byID[id] = plg
	}
	return nil
}

// Check returns the error that Build would, and leaves the built plugins as they are.
func (r *Registry) Check(configs map[string]config.PluginConfig) error {
	_, err := r.instantiate(nil, configs)
	return err
}

func (r *Registry) instantiate(svc sdk.Service, configs map[string]config.PluginConfig) (map[string]Plugin, error) {
	var errs []*config.FileError
	for id, cfg := range configs {
		if _, known := r.factories[id]; !known {
			errs = append(errs, r.newUnknownPluginError(id, cfg.Source))
		}
	}
	plugins := make(map[string]Plugin, len(r.order))
	for _, id := range r.order {
		plugins[id] = r.factories[id](svc)
		if cfg, exists := configs[id]; exists {
			errs = append(errs, configure(id, plugins[id], cfg)...)
		}
	}
	if len(errs) == 0 {
		return plugins, nil
	}
	return nil, slices.MinFunc(errs, func(a, b *config.FileError) int { return cmp.Compare(a.Line, b.Line) })
}

func (r *Registry) newUnknownPluginError(id string, source config.PluginSource) *config.FileError {
	return &config.FileError{
		Path:    source.Path,
		Line:    source.Line,
		Message: fmt.Sprintf("no plugin is called %q", id),
		Hint:    "plugins are " + strings.Join(slices.Sorted(slices.Values(r.order)), ", "),
	}
}

// configure returns the plugin's own error, or else one for each option it does not read.
func configure(id string, plg Plugin, cfg config.PluginConfig) []*config.FileError {
	if err := plg.Configure(cfg.Options); err != nil {
		return []*config.FileError{newRejectionError(id, cfg.Source, err)}
	}
	var options []string
	if reader, ok := plg.(sdk.OptionReader); ok {
		options = reader.Options()
	}
	hint := fmt.Sprintf("plugin %q reads only enabled", id)
	if len(options) > 0 {
		hint = fmt.Sprintf("plugin %q reads enabled, %s", id, strings.Join(options, ", "))
	}
	var errs []*config.FileError
	for name := range cfg.Options {
		if slices.Contains(options, name) {
			continue
		}
		errs = append(errs, &config.FileError{
			Path:    cfg.Source.Path,
			Line:    cfg.Source.OptionLines[name],
			Message: fmt.Sprintf("plugin %q has no option %q", id, name),
			Hint:    hint,
		})
	}
	return errs
}

func newRejectionError(id string, source config.PluginSource, err error) *config.FileError {
	var option *sdk.OptionError
	if !errors.As(err, &option) {
		return &config.FileError{
			Path:    source.Path,
			Line:    source.Line,
			Message: fmt.Sprintf("plugin %q rejects its options: %v", id, err),
		}
	}
	return &config.FileError{
		Path:    source.Path,
		Line:    source.OptionLines[option.Option],
		Message: fmt.Sprintf("plugin %q rejects option %q", id, option.Option),
		Hint:    cmp.Or(sdk.DiagnosticHint(err), err.Error()),
	}
}

// All returns the slice of all enabled and instantiated plugins.
func (r *Registry) All() []Plugin {
	return r.plugins
}

// Shutdown calls Shutdown on every plugin that implements sdk.Shutdowner.
func (r *Registry) Shutdown() {
	for _, plg := range r.plugins {
		if s, ok := plg.(sdk.Shutdowner); ok {
			s.Shutdown()
		}
	}
}

// ByKey looks up a plugin by its key binding string and reports whether it was found.
func (r *Registry) ByKey(key string) (Plugin, bool) {
	plg, ok := r.byKey[key]
	return plg, ok
}

// ByID looks up a plugin by its unique identifier and reports whether it was found.
func (r *Registry) ByID(id string) (Plugin, bool) {
	plg, ok := r.byID[id]
	return plg, ok
}

// NavBehaviorFor returns the navigation mode for the given plugin ID.
func (r *Registry) NavBehaviorFor(id string) NavBehavior {
	if m, ok := r.meta[id]; ok {
		return m.Nav
	}
	return NavReplace
}

// MenuVisible reports whether the Home menu lists the plugin with the given ID.
func (r *Registry) MenuVisible(id string) bool {
	_, built := r.byID[id]
	return built && r.meta[id].MenuVisible
}

// MenuItems returns the list of menu entries for plugins that are visible in the
// home menu, in registration order.
func (r *Registry) MenuItems() []MenuItem {
	var items []MenuItem
	for _, id := range r.order {
		if !r.MenuVisible(id) {
			continue
		}
		m, plg := r.meta[id], r.byID[id]
		items = append(items, MenuItem{
			Key:         m.Keybinding,
			Name:        plg.Name(),
			Description: plg.Description(),
		})
	}
	return items
}

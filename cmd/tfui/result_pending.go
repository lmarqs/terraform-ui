package main

import (
	"github.com/lmarqs/terraform-ui/internal/plugin"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// resultPending reports whether a plugin runs terraform, or the verb or entry
// plugin still loads.
func resultPending(registry *plugin.Registry, pluginID, entryID string) bool {
	for _, p := range registry.All() {
		if busy, ok := p.(sdk.Busy); ok && busy.Busy() {
			return true
		}
	}
	verb, _ := registry.ByID(pluginID)
	entry, _ := registry.ByID(entryID)
	return statusOf(verb) == sdk.StatusLoading || statusOf(entry) == sdk.StatusLoading
}

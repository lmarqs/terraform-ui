package ui

import (
	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// settingsOf reads the tfui.hcl files of the project in dir, without a check of plugins.
func settingsOf(dir string) SettingsLoader {
	return func(member string) (*config.Settings, error) { return config.Load(dir, member, nil) }
}

// begin runs Init for a test that starts once the workspace is known.
func begin(app App) {
	app.Init()
	app.holder.reading = nil
}

// workspaceLoaded is terraform's answer that the session starts on workspace.
func workspaceLoaded(app App, workspace sdk.Workspace) workspaceLoadedMsg {
	if app.holder.current == nil {
		begin(app)
	}
	if app.holder.reading == nil {
		app.holder.reading = &workspaceRead{place: app.start.place, settings: app.holder.settings}
	}
	return workspaceLoadedMsg{read: app.holder.reading, workspace: workspace}
}

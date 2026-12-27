package ui

import "github.com/lmarqs/terraform-ui/pkg/sdk"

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
		app.holder.reading = &workspaceRead{dir: startupDir(app.cfg), member: app.holder.member, startup: true}
	}
	return workspaceLoadedMsg{read: app.holder.reading, workspace: workspace}
}

package plan

import "github.com/lmarqs/terraform-ui/pkg/sdk"

// noMatches reports that the filter or the pinned-only view leaves out every
// resource change, so "No matching changes." stands in place of the list.
func (e *Plugin) noMatches() bool {
	return len(e.filtered) == 0 && len(e.summary.Changes) > 0
}

// listedOutputs are the output changes under the resource rows. The filter and
// the pinned-only view never leave one out.
func (e *Plugin) listedOutputs() []sdk.OutputChange {
	if e.summary == nil || e.noMatches() {
		return nil
	}
	return e.summary.Outputs
}

// appendOutputRows adds the outputs section under the resource rows.
func (e *Plugin) appendOutputRows(rows []string) []string {
	outputs := e.listedOutputs()
	if len(outputs) == 0 {
		return rows
	}
	if len(rows) > 0 {
		rows = append(rows, "")
	}
	rows = append(rows, sdk.StyleKey.Render("Changes to Outputs:"))
	for _, output := range outputs {
		rows = append(rows, "  "+sdk.ActionSymbol(output.Action)+" "+output.Name)
	}
	return rows
}

// cursorRow is the cursor's index in the list's rows. The outputs are the last
// of them.
func (e *Plugin) cursorRow(rows []string) int {
	if e.outputCursor == 0 {
		return e.tree.Cursor()
	}
	return len(rows) - len(e.listedOutputs()) + e.outputCursor - 1
}

// firstOutputCursor is where the output cursor is on the list's first row: on
// the first output when there is no resource row, else on none.
func (e *Plugin) firstOutputCursor() int {
	if e.tree.VisibleCount() == 0 && len(e.listedOutputs()) > 0 {
		return 1
	}
	return 0
}

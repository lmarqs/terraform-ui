package plan

import (
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// noMatches reports that the filter or the pinned-only view leaves out every
// resource change, so "No matching changes." stands in place of their rows.
func (e *Plugin) noMatches() bool {
	return len(e.filtered) == 0 && len(e.summary.Changes) > 0
}

// listedOutputs are the output changes under the resource rows. The filter and
// the pinned-only view never leave one out.
func (e *Plugin) listedOutputs() []sdk.OutputChange {
	if e.summary == nil {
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

// itemBlocks returns the rows of each resource and output in a list of count rows, of
// which the outputs are the last. The first output's include the heading above it.
func (e *Plugin) itemBlocks(count int) []ui.Block {
	var blocks []ui.Block
	for row := range e.tree.VisibleCount() {
		blocks = append(blocks, ui.Block{Start: row, End: row + 1})
	}
	heading := count - len(e.listedOutputs()) - 1
	for i := range e.listedOutputs() {
		row := heading + 1 + i
		blocks = append(blocks, ui.Block{Start: row, End: row + 1})
		if i == 0 {
			blocks[len(blocks)-1].Start = heading
		}
	}
	return blocks
}

// firstOutputCursor is where the output cursor is on the list's first row: on
// the first output when there is no resource row, else on none.
func (e *Plugin) firstOutputCursor() int {
	if e.tree.VisibleCount() == 0 && len(e.listedOutputs()) > 0 {
		return 1
	}
	return 0
}

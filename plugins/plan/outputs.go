package plan

import (
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// appendOutputRows adds the outputs section under the resource rows.
func (e *Plugin) appendOutputRows(rows []string) []string {
	if len(e.summary.Outputs) == 0 {
		return rows
	}
	if len(rows) > 0 {
		rows = append(rows, "")
	}
	rows = append(rows, sdk.StyleKey.Render("Changes to Outputs:"))
	for _, output := range e.summary.Outputs {
		rows = append(rows, "  "+sdk.ActionSymbol(output.Action)+" "+output.Name)
	}
	return rows
}

// itemBlocks returns the rows of each cursor stop in a list of count rows, of which the
// outputs are the last. The first output's include the heading above it.
func (e *Plugin) itemBlocks(count int) []ui.Block {
	_, stops := e.list.Position()
	firstOutput := stops - len(e.summary.Outputs)
	blocks := make([]ui.Block, stops)
	for i := range blocks {
		row := i
		if i >= firstOutput {
			row += count - stops
		}
		blocks[i] = ui.Block{Start: row, End: row + 1}
		if i == firstOutput {
			blocks[i].Start--
		}
	}
	return blocks
}

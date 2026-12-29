package plan

import (
	"slices"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

const driftHeading = "Changed outside Terraform:"

type section struct {
	heading string
	rows    []string
}

func (e *Plugin) sections() []section {
	drift := section{heading: driftHeading}
	for _, change := range e.summary.Drift {
		drift.rows = append(drift.rows, "  "+sdk.ActionSymbol(change.Action)+" "+sdk.Printable(change.Address))
	}
	outputs := section{heading: "Changes to Outputs:"}
	for _, output := range e.summary.Outputs {
		outputs.rows = append(outputs.rows, "  "+sdk.ActionSymbol(output.Action)+" "+output.Name)
	}
	invocations := section{heading: "Actions to invoke:"}
	for _, invocation := range e.summary.Invocations {
		row := "  " + invocation.Address
		if invocation.Trigger != "" {
			row += " (" + invocation.Trigger + ")"
		}
		invocations.rows = append(invocations.rows, row)
	}
	return slices.DeleteFunc([]section{drift, outputs, invocations}, func(s section) bool { return len(s.rows) == 0 })
}

func sectionStops(summary *sdk.PlanSummary) int {
	return len(summary.Drift) + len(summary.Outputs) + len(summary.Invocations)
}

func appendSectionRows(rows []string, sections []section) []string {
	for _, s := range sections {
		if len(rows) > 0 {
			rows = append(rows, "")
		}
		rows = append(rows, sdk.StyleKey.Render(s.heading))
		rows = append(rows, s.rows...)
	}
	return rows
}

// The first stop of a section includes its heading. Blocks are counted from the end
// because "No matching changes." can precede the sections without being a stop.
func (e *Plugin) itemBlocks(count int, sections []section) []ui.Block {
	const blankAndHeadingRows = 2
	_, stops := e.list.Position()
	blocks := make([]ui.Block, stops)
	stop, row := stops, count
	for _, s := range slices.Backward(sections) {
		stop, row = stop-len(s.rows), row-len(s.rows)
		for i := range s.rows {
			blocks[stop+i] = ui.Block{Start: row + i, End: row + i + 1}
		}
		blocks[stop].Start--
		row -= blankAndHeadingRows
	}
	for i := range stop {
		blocks[i] = ui.Block{Start: i, End: i + 1}
	}
	return blocks
}

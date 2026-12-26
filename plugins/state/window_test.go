package state

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

func TestView_GivenWrapOn_ShouldWindowByWrappedLinesAndPlaceTheGutterThumbByThem(t *testing.T) {
	const width, height = 60, 20
	tests := []struct {
		name      string
		down      int
		toEnd     bool
		up        int
		wantFirst string
		wantLast  string
		// The thumb is sized and placed by wrapped lines, not rows: 20 rows of 2 lines each.
		// Counting rows would draw a thumb about a third shorter.
		wantGutter string
	}{
		{name: "cursor on the first row", wantFirst: "row00", wantLast: "row08", wantGutter: "▲┃┃┃┃┃┃┃│││││││││▼"},
		{name: "cursor ten rows down", down: 10, wantFirst: "row02", wantLast: "row10", wantGutter: "▲│┃┃┃┃┃┃┃││││││││▼"},
		{name: "cursor fifteen rows down", down: 15, wantFirst: "row07", wantLast: "row15", wantGutter: "▲│││││┃┃┃┃┃┃┃││││▼"},
		{name: "cursor on the last row", toEnd: true, wantFirst: "row11", wantLast: "row19", wantGutter: "▲│││││││││┃┃┃┃┃┃┃▼"},
		{name: "cursor one row above the last", toEnd: true, up: 1, wantFirst: "row11", wantLast: "row19", wantGutter: "▲│││││││││┃┃┃┃┃┃┃▼"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resources := make([]sdk.Resource, 20)
			for i := range resources {
				resources[i] = sdk.Resource{
					Address: fmt.Sprintf("aws_subnet.row%02d_%s", i, strings.Repeat("x", 60)),
					Type:    "aws_subnet",
				}
			}
			svc := &sdktest.MockService{}
			p := New(svc).(*Plugin)
			p.Init(sdktest.NewDeps(svc).Deps)
			_, cmd := p.Update(StateListMsg{Resources: resources})
			if cmd == nil {
				t.Fatal("loading the list should announce the refresh")
			}
			if _, ok := cmd().(sdk.StateRefreshedEvent); !ok {
				t.Fatalf("loading the list should announce the refresh, got %T", cmd())
			}
			p.listPanel.HandleKey(tea.KeyMsg{Type: tea.KeyCtrlW})
			p.View(width, height)

			// The window follows the frames drawn, so each move draws one.
			for range tt.down {
				p.Move(ui.MoveDown)
				p.View(width, height)
			}
			if tt.toEnd {
				p.Move(ui.MoveEnd)
				p.View(width, height)
			}
			for range tt.up {
				p.Move(ui.MoveUp)
				p.View(width, height)
			}
			view := ansi.Strip(p.View(width, height))

			for _, row := range []string{tt.wantFirst, tt.wantLast} {
				if !strings.Contains(view, row) {
					t.Errorf("view should draw %s:\n%s", row, view)
				}
			}
			if got := strings.Join(sdktest.GutterColumn(view), ""); got != tt.wantGutter {
				t.Errorf("gutter = %s, want %s:\n%s", got, tt.wantGutter, view)
			}
		})
	}
}

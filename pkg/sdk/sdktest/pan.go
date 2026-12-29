package sdktest

import (
	"strings"

	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// PanOf returns how many columns panel is panned to the right, read from a ruler that
// it draws. A panel that wraps is not panned.
func PanOf(panel *ui.ContentPanel) int {
	const first, columns = 'Ā', 200
	var ruler strings.Builder
	for column := range rune(columns) {
		ruler.WriteRune(first + column)
	}
	drawn := StripANSI(panel.Render(ui.RenderParams{Rows: []string{ruler.String()}, Width: 20, Height: 1, TotalItems: 1}))
	return int([]rune(drawn)[0] - first)
}

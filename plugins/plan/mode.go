package plan

import (
	"strings"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// Mode is the planning mode of terraform and whether it refreshes the state first.
type Mode struct {
	Destroy bool
	Refresh sdk.RefreshMode
}

// Label names a mode in which a plan means something else than a normal one, and is
// empty for the others.
func (m Mode) Label() string {
	var names []string
	if m.Destroy {
		names = append(names, "destroy")
	}
	if m.Refresh == sdk.RefreshOnly {
		names = append(names, "refresh-only")
	}
	return strings.Join(names, " ")
}

// suffix is the label as it follows other text, in brackets.
func (m Mode) suffix() string {
	if label := m.Label(); label != "" {
		return " [" + label + "]"
	}
	return ""
}

// modeLabel marks a plan of another mode after its summary, as targetedLabel does
// a targeted one.
func (e *Plugin) modeLabel() string {
	if suffix := e.ran.suffix(); suffix != "" {
		return " " + sdk.StyleUpdate.Render(suffix[1:])
	}
	return ""
}

// modeHeading is the label as a line of its own, above an error.
func (e *Plugin) modeHeading() string {
	if label := e.modeLabel(); label != "" {
		return label[1:] + "\n"
	}
	return ""
}

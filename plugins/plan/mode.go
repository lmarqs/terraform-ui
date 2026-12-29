package plan

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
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

// tag is the label in brackets, or empty.
func (m Mode) tag() string {
	if label := m.Label(); label != "" {
		return "[" + label + "]"
	}
	return ""
}

// runTitle names a terraform plan in this mode.
func (m Mode) runTitle() string {
	return strings.TrimSpace("terraform plan " + m.tag())
}

// modeLabel is the tag of the plan on screen after its summary, as targetedLabel is for
// a targeted plan.
func (e *Plugin) modeLabel() string {
	if tag := e.ran.tag(); tag != "" {
		return " " + sdk.StyleUpdate.Render(tag)
	}
	return ""
}

// runHeading has the labels of a run without a plan on a line of their own, above its error.
func (e *Plugin) runHeading() string {
	if labels := strings.TrimSpace(e.targetedLabel() + e.modeLabel()); labels != "" {
		return labels + "\n"
	}
	return ""
}

// flags are those of the command. A plan loaded with -plan ignores all but the targets,
// also in the commands that a macro or dry run records: an apply there must not do what
// the plan on screen does not show. Targets only narrow it, and without them the
// recorded apply would cover more than the user asked for.
func (e *Plugin) flags() Input {
	if sdk.HoldsLoadedPlan(e.Svc) {
		return Input{Targets: e.input.Targets}
	}
	return e.input
}

// endUntargetedDestroy ends a destroy mode chosen with the key once a pin change leaves
// it no target: a replan must not widen it to every resource without the user choosing so.
func (e *Plugin) endUntargetedDestroy() {
	if e.keyMode != nil && e.keyMode.Destroy && len(e.targetsIn(*e.keyMode)) == 0 {
		e.keyMode = nil
	}
}

// nextMode is the mode of the next run: the one chosen with the key, until the plan is
// invalidated or endUntargetedDestroy ends it, else that of the flags.
func (e *Plugin) nextMode() Mode {
	if e.keyMode != nil {
		return *e.keyMode
	}
	return e.flags().Mode
}

// targetsIn are what a plan in mode covers; none means every resource. The Context's
// pins and the -target flags cannot speak for each other, so it is their union. The App
// unpins what a plan does not change, and a destroy plan must not widen to every
// resource because of that.
func (e *Plugin) targetsIn(mode Mode) []string {
	var pins []string
	if e.GetCtx != nil {
		current := e.GetCtx()
		pins = current.PlanOptions().Targets
		if len(pins) == 0 && mode.Label() != "" {
			pins = current.PrunedPins
		}
	}
	return mergeTargets(pins, e.input.Targets)
}

// offersModes reports whether the user can choose a mode: terraform made the plan on
// screen, or failed to.
func (e *Plugin) offersModes() bool {
	ended := e.status == sdk.StatusDone || e.status == sdk.StatusError
	return ended && !e.input.JSON && !sdk.HoldsLoadedPlan(e.Svc)
}

func (e *Plugin) modeChips() []ui.ActionChip {
	if !e.offersModes() {
		return nil
	}
	return []ui.ActionChip{{Key: "c", Label: "plan mode"}}
}

func (e *Plugin) buildModeFrame() *frames.ActionFrame {
	normal := Mode{Refresh: e.input.Mode.Refresh}
	if normal.Refresh == sdk.RefreshOnly {
		normal.Refresh = sdk.RefreshDefault
	}
	destroy := Mode{Destroy: true, Refresh: normal.Refresh}
	choose := func(mode Mode) func() tea.Cmd {
		return func() tea.Cmd {
			e.Log.Debug("plan.mode", "mode", mode.Label())
			e.keyMode = &mode
			return e.startReplan(true)
		}
	}
	return frames.NewActionFrame("Plan mode\n"+modeScope(e.targetsIn(normal), e.targetsIn(destroy)), []frames.Action{
		{Key: "n", Label: "normal", Handler: choose(normal)},
		{Key: "d", Label: "destroy", Handler: choose(destroy)},
		{Key: "r", Label: "refresh-only", Handler: choose(Mode{Refresh: sdk.RefreshOnly})},
	})
}

// modeScope says what the next plan covers: a normal one its targets, the others theirs.
func modeScope(normal, others []string) string {
	text := "covers " + scope(normal)
	if !slices.Equal(normal, others) {
		text = "destroy and refresh-only cover " + scope(others) + ",\nnormal " + scope(normal)
	}
	if len(others) > 0 {
		text += "\n(destroy also takes what depends on them)"
	}
	return text
}

func scope(targets []string) string {
	if len(targets) == 0 {
		return "every resource"
	}
	return counted(len(targets), "target")
}

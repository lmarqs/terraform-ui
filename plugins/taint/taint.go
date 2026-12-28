package taint

import (
	"context"
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// verb is what differs between taint and untaint.
type verb struct {
	id, name, description string
	action                sdk.BatchAction
	running, done, failed string
	call                  func(sdk.Service, context.Context, string) error
}

var taint = verb{
	id:          "taint",
	name:        "Taint",
	description: "Mark resources for recreation on next apply",
	action:      sdk.BatchTaint,
	running:     "Tainting",
	done:        "Tainted",
	failed:      "Taint failed",
	call:        sdk.Service.Taint,
}

var untaint = verb{
	id:          "untaint",
	name:        "Untaint",
	description: "Remove taint mark from resources",
	action:      sdk.BatchUntaint,
	running:     "Untainting",
	done:        "Untainted",
	failed:      "Untaint failed",
	call:        sdk.Service.Untaint,
}

// Plugin implements the standalone taint and untaint verbs. The confirm prelude
// is its own; the run/result/render lifecycle is delegated to the embedded
// ActionRunner.
type Plugin struct {
	sdk.PluginBase
	sdk.ActionRunner
	verb      verb
	input     Input
	addresses []string
	// question numbers the confirmation in force: the App may still hold the
	// prompt of an earlier one, whose answer must run nothing.
	question     int
	invalidating bool
}

// New creates a new taint plugin.
func New(svc sdk.Service) sdk.Plugin { return newPlugin(taint, svc) }

// NewUntaint creates a new untaint plugin.
func NewUntaint(svc sdk.Service) sdk.Plugin { return newPlugin(untaint, svc) }

func newPlugin(v verb, svc sdk.Service) *Plugin {
	p := &Plugin{PluginBase: sdk.NewPluginBase(v.id, v.name, v.description), verb: v}
	p.Svc = svc
	return p
}

func (p *Plugin) Configure(_ map[string]interface{}) error { return nil }

func (p *Plugin) Init(deps *sdk.PluginDeps) tea.Cmd {
	p.InitBase(deps)
	p.InitRunner(p.Log)
	return nil
}

// Activate stores the typed input, arms the runner with the verb's spec, and
// requests confirmation. Returns immediately if already running or if there is
// nothing to act on.
func (p *Plugin) Activate(input Input) tea.Cmd {
	if p.Busy() {
		return nil
	}
	p.question++
	p.input = input
	p.addresses = input.Addrs
	if len(p.addresses) == 0 {
		return func() tea.Msg { return sdk.DeactivateMsg{} }
	}
	p.Arm(p.spec())
	if input.AutoConfirm {
		return p.Start()
	}
	return p.confirm()
}

func (p *Plugin) confirm() tea.Cmd {
	addresses, marked := p.addresses, p.input.MarkedPinned
	wording := func() (prompt string, ok bool) {
		subject, names, ok := p.Screen().ConfirmOperands(p.verb.action, addresses, marked, "")
		prompt = p.verb.action.Question(subject)
		if names != "" {
			prompt += "\n" + names
		}
		return prompt, ok
	}
	asked := p.question
	request := sdk.InputConfirmFitting(wording, func() tea.Cmd {
		if asked != p.question {
			return nil
		}
		return p.Start()
	})
	if p.input.Batch {
		request = p.FollowPins(request, addresses)
	} else {
		request.Reword = nil
	}
	return func() tea.Msg { return sdk.RequestInputMsg{Request: request} }
}

func (p *Plugin) spec() sdk.ActionSpec {
	addrs := p.addresses
	svc := p.Svc
	v := p.verb
	// Terraform refuses to untaint an instance that is not tainted.
	var done []string
	return sdk.ActionSpec{
		Name: v.id,
		Run: func(ctx context.Context) ([]string, error) {
			for _, addr := range addrs[len(done):] {
				if err := v.call(svc, ctx, addr); err != nil {
					return done, fmt.Errorf("%s: %w", addr, err)
				}
				done = append(done, addr)
			}
			return done, nil
		},
		OnSuccess:  []tea.Msg{sdk.PlanInvalidatedEvent{}},
		Operands:   len(addrs),
		Changed:    v.action.Changed,
		Idle:       "Waiting for confirmation...",
		Running:    func() string { return v.running + " " + label(addrs) },
		Done:       v.doneLabel,
		ErrorLabel: v.failed,
		OfferPlan:  p.input.OfferPlan,
	}
}

func label(addrs []string) string {
	if len(addrs) > 1 {
		return fmt.Sprintf("%d resources", len(addrs))
	}
	return addrs[0]
}

func (v verb) doneLabel(done []string) string {
	if len(done) == 1 {
		return "✓ " + v.done + " " + done[0]
	}
	return fmt.Sprintf("✓ %s %d resources", v.done, len(done))
}

// Busy lasts until the plan invalidation of a run arrives: Plan, which keeps its
// plan for an edit made there, must not open before it.
func (p *Plugin) Busy() bool { return p.ActionRunner.Busy() || p.invalidating }

// HandlePlanInvalidated implements sdk.PlanInvalidatedHandler.
func (p *Plugin) HandlePlanInvalidated(_ sdk.PlanInvalidatedEvent) tea.Cmd {
	p.invalidating = false
	return nil
}

func (p *Plugin) Update(msg tea.Msg) (sdk.Plugin, tea.Cmd) {
	running := p.ActionRunner.Busy()
	if handled, cmd := p.ActionRunner.Update(msg); handled {
		// A run that changed something ends with the command that emits OnSuccess.
		if running && !p.ActionRunner.Busy() && cmd != nil {
			p.invalidating = true
		}
		return p, cmd
	}
	// While invalidating, Esc would return to Plan past the App's busy guard.
	if key, ok := msg.(tea.KeyMsg); ok && !p.invalidating {
		return p, p.StandardKeys(key)
	}
	return p, nil
}

func (p *Plugin) View(_, _ int) string { return p.ActionRunner.View() }

// HandleContextChanged resets the runner and clears targets on a chdir or
// workspace switch. The App closes a batch question that the pins no longer match
// (see FollowPins).
func (p *Plugin) HandleContextChanged(ev sdk.ContextChangedEvent) tea.Cmd {
	return p.ReactToContext(ev, nil, func() {
		p.question++
		p.Reset()
		p.addresses = nil
	})
}

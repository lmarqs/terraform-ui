package init

import (
	"context"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	sdkframes "github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// InitResultMsg is sent when the init operation completes.
type InitResultMsg struct {
	Err      error
	Duration time.Duration
}

// Changed implements sdk.ChangeResult.
func (m InitResultMsg) Changed() bool { return m.Err == nil }

// Plugin implements the terraform init feature.
type Plugin struct {
	sdk.PluginBase
	timer ui.Timer
	stack *sdk.Stack
	ch    <-chan string // the output of the latest init

	// flags are those typed on the command line, with the changes made in the form.
	flags sdk.TypedFlags

	running bool         // an init runs whose result the plugin awaits
	result  *resultFrame // shows the latest init, also after `q` closed it

	// The last finished run, which the output port reports whatever is on screen.
	finished bool
	failure  error
}

// New creates a new init plugin.
func New(svc sdk.Service) sdk.Plugin {
	p := &Plugin{
		PluginBase: sdk.NewPluginBase("init", "Init", "Initialize terraform working directory"),
		stack:      sdk.NewStack(),
	}
	p.Svc = svc
	return p
}

func (p *Plugin) Ready() bool       { return true }
func (p *Plugin) Busy() bool        { return p.running }
func (p *Plugin) Stack() *sdk.Stack { return p.stack }

func (p *Plugin) Configure(_ map[string]interface{}) error { return nil }

func (p *Plugin) Init(deps *sdk.PluginDeps) tea.Cmd {
	p.InitBase(deps)
	return nil
}

// HandleContextChanged implements sdk.ContextChangedHandler.
func (p *Plugin) HandleContextChanged(ev sdk.ContextChangedEvent) tea.Cmd {
	return p.ReactToContext(ev, nil, func() {
		p.stack.Reset()
		p.timer.Stop()
		p.result, p.running = nil, false
	})
}

// Activate opens the form with the typed flags, and starts init when input says so.
func (p *Plugin) Activate(input Input) tea.Cmd {
	if p.Busy() {
		return nil
	}
	p.result = nil
	p.flags = p.GetCtx().Typed
	p.stack.Reset()
	p.stack.Push(p.buildForm())
	if input.Run {
		return p.run()
	}
	return nil
}

func (p *Plugin) Update(msg tea.Msg) (sdk.Plugin, tea.Cmd) {
	switch msg := msg.(type) {
	case sdkframes.StreamLineMsg, sdkframes.StreamDoneMsg, ui.TimerTickMsg:
		if p.result == nil {
			return p, nil
		}
		_, cmd := p.result.Update(msg)
		return p, cmd

	case InitResultMsg:
		p.running = false
		p.finished, p.failure = true, msg.Err
		if p.result == nil {
			return p, nil
		}
		_, cmd := p.result.Update(msg)
		if msg.Err == nil {
			// On success the result frame becomes a terminal confirmation
			// screen that lingers until the user leaves. Collapse the stack so
			// it is the sole (root) frame: otherwise the form sitting beneath
			// keeps the stack at depth 2, and the app's global `q` handler would
			// only Clear() back to the form instead of deactivating init to home.
			// The error path keeps the form beneath so Esc/Enter returns to it.
			p.stack.Reset()
		}
		p.ShowRun()
		return p, cmd
	}
	return p, nil
}

// ShowRun puts the log or the result of the latest init on top, where the user may have
// closed it.
func (p *Plugin) ShowRun() {
	if p.stack.Peek() != p.result {
		p.stack.Push(p.result)
	}
}

func (p *Plugin) View(width, height int) string {
	return p.stack.View(width, height)
}

func (p *Plugin) buildForm() *sdkframes.FormFrame {
	return sdkframes.NewFormFrame(sdkframes.FormOpts{
		// Enter runs init from any field; Space operates the focused field.
		OnSubmit:   p.run,
		SubmitHint: "run",
		Fields: []sdkframes.FormField{
			p.toggleField("upgrade", false),
			p.toggleField("reconfigure", false),
			p.toggleField("backend", true),
			p.toggleField("get", true),
			p.toggleField("force-copy", false),
			p.valueField("from-module", func(text string) []string { return []string{text} }),
			p.valueField("plugin-dir", strings.Fields),
			p.valueField("backend-config", strings.Fields),
			{
				Label:      "",
				Value:      func() string { return "Run terraform init" },
				Selectable: true,
				IsAction:   true,
				OnSpace:    p.run,
				SpaceHint:  "run",
			},
		},
	})
}

// values returns those of the flag name that the form shows.
func (p *Plugin) values(name string) []string {
	flags, _ := p.flags.Split()
	return flags.Values(name)
}

// toggleField is a checkbox for a switch of terraform init. Space flips it, and back at
// terraform's default there is no flag.
func (p *Plugin) toggleField(name string, byDefault bool) sdkframes.FormField {
	isOn := func() bool {
		if values := p.values(name); len(values) > 0 {
			if on, err := strconv.ParseBool(values[len(values)-1]); err == nil {
				return on
			}
		}
		return byDefault
	}
	return sdkframes.FormField{
		Label:      name,
		Value:      func() string { return checkbox(isOn()) },
		Selectable: true,
		SpaceHint:  "toggle",
		OnSpace: func() tea.Cmd {
			if on := !isOn(); on == byDefault {
				p.flags = p.flags.With(name)
			} else {
				p.flags = p.flags.With(name, strconv.FormatBool(on))
			}
			return nil
		},
	}
}

// valueField is a text for the values of a flag of terraform init, which split takes from
// it. Space edits it.
func (p *Plugin) valueField(name string, split func(string) []string) sdkframes.FormField {
	current := func() string { return strings.Join(p.values(name), " ") }
	return sdkframes.FormField{
		Label:      name,
		Value:      func() string { return display(current()) },
		Selectable: true,
		SpaceHint:  "edit",
		OnSpace: func() tea.Cmd {
			return func() tea.Msg {
				return sdk.RequestInputMsg{Request: sdk.InputText(name+":", current(), func(text string) tea.Cmd {
					switch text {
					case current(): // as it was, also a value with a space in it
					case "":
						p.flags = p.flags.With(name)
					default:
						p.flags = p.flags.With(name, split(text)...)
					}
					return nil
				})}
			}
		},
	}
}

// run starts init with the form's values, or returns to the log of the init that runs.
func (p *Plugin) run() tea.Cmd {
	if p.Busy() {
		p.ShowRun()
		return nil
	}
	p.stack.Reset()
	p.stack.Push(p.buildForm())
	lw, ch := sdkframes.NewLineWriter()
	p.ch = ch
	ctx, cancel := context.WithCancel(context.Background())
	sf := sdkframes.NewStreamFrame("terraform init", ch, cancel).WithElapsed(p.timer.FormatElapsed)
	p.result = newResultFrame(&p.timer, sf)
	p.stack.Push(p.result)
	return p.submit(ctx, lw)
}

func (p *Plugin) submit(ctx context.Context, lw *sdkframes.LineWriter) tea.Cmd {
	p.running = true
	settings := p.GetCtx().TerraformSettings
	settings.Typed = p.flags
	svc := p.GetCtx().WithSettings(settings).Service

	start := time.Now()
	return tea.Batch(
		func() tea.Msg {
			err := svc.Init(ctx, sdk.InitOptions{Writer: lw})
			lw.Close()
			return InitResultMsg{Err: err, Duration: time.Since(start)}
		},
		p.timer.Start(),
		sdkframes.WaitForLine(p.ch),
	)
}

// display renders a form value, falling back to "(none)" when empty.
func display(v string) string {
	if v == "" {
		return "(none)"
	}
	return v
}

func checkbox(v bool) string {
	if v {
		return "[x]"
	}
	return "[ ]"
}

// Stdout produces stdout content for standalone/CI mode. Only an init that ran
// and succeeded claims success.
func (p *Plugin) Stdout() ([]byte, error) {
	if !p.finished || p.failure != nil {
		return nil, nil
	}
	return []byte("Initialized successfully.\n"), nil
}

// Stderr surfaces the terraform init failure on the error channel so a headless
// `tfui init -ci` does not exit non-zero silently.
func (p *Plugin) Stderr() []byte {
	if p.failure == nil {
		return nil
	}
	return []byte(p.failure.Error() + "\n")
}

// ExitCode returns 1 when init failed so CI pipelines see a non-zero status.
func (p *Plugin) ExitCode() int {
	if p.failure != nil {
		return 1
	}
	return 0
}

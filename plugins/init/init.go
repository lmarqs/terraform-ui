package init

import (
	"context"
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

// Plugin implements the terraform init feature.
type Plugin struct {
	sdk.PluginBase
	timer ui.Timer
	stack *sdk.Stack
	ch    <-chan string // the output of the latest init

	// Form state (preserved across runs for re-fill). Each field maps to a
	// terraform init flag.
	upgrade        bool
	reconfigure    bool
	backend        bool
	get            bool
	forceCopy      bool
	fromModule     string
	pluginDir      []string
	backendConfigs []string
	typed          Input // the flags of the command line
	cancelFn       context.CancelFunc

	running bool         // an init runs whose result the plugin awaits
	result  *resultFrame // shows the latest init, also after `q` closed it

	// The last finished run, which the output port reports whatever is on screen.
	finished bool
	failure  error

	invalidating bool // a successful init's PlanInvalidatedEvent is still queued
}

// New creates a new init plugin.
func New(svc sdk.Service) sdk.Plugin {
	p := &Plugin{
		PluginBase: sdk.NewPluginBase("init", "Init", "Initialize terraform working directory"),
		stack:      sdk.NewStack(),
		backend:    true,
		get:        true,
	}
	p.Svc = svc
	return p
}

func (p *Plugin) Ready() bool       { return true }
func (p *Plugin) Busy() bool        { return p.running }
func (p *Plugin) Stack() *sdk.Stack { return p.stack }

func (p *Plugin) Invalidating() bool { return p.invalidating }

func (p *Plugin) HandlePlanInvalidated(_ sdk.PlanInvalidatedEvent) tea.Cmd {
	p.invalidating = false
	return nil
}

func (p *Plugin) Configure(_ map[string]interface{}) error { return nil }

func (p *Plugin) Init(deps *sdk.PluginDeps) tea.Cmd {
	p.InitBase(deps)
	return nil
}

// HandleContextChanged implements sdk.ContextChangedHandler.
func (p *Plugin) HandleContextChanged(ev sdk.ContextChangedEvent) tea.Cmd {
	if !p.HandleContextChangedDefault(ev) {
		return nil
	}
	p.stack.Reset()
	p.result = nil
	return nil
}

// Activate stores the typed input and returns the initial command.
func (p *Plugin) Activate(input Input) tea.Cmd {
	if p.Busy() {
		return nil
	}
	p.resetState()
	p.result = nil
	p.typed = input
	p.upgrade = input.Upgrade != nil && *input.Upgrade
	p.reconfigure = input.Reconfigure != nil && *input.Reconfigure
	if input.Backend != nil {
		p.backend = *input.Backend
	}
	p.backendConfigs = input.BackendConfig
	p.stack.Reset()
	p.stack.Push(p.buildForm())
	if input.Run || p.upgrade || p.reconfigure || input.Backend != nil || len(input.BackendConfig) > 0 {
		return p.run()
	}
	return nil
}

func (p *Plugin) resetState() {
	p.upgrade = false
	p.reconfigure = false
	p.backend = true
	p.get = true
	p.forceCopy = false
	p.fromModule = ""
	p.pluginDir = nil
	p.backendConfigs = nil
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
			p.invalidating = true // the result frame emits PlanInvalidatedEvent
		}
		p.ShowRun()
		return p, cmd
	}
	return p, nil
}

// ShowRun puts the log or the result of the latest init on top, where `q` may have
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
			toggleField("upgrade", &p.upgrade),
			toggleField("reconfigure", &p.reconfigure),
			toggleField("backend", &p.backend),
			toggleField("get", &p.get),
			toggleField("force-copy", &p.forceCopy),
			textField("from-module", &p.fromModule),
			listField("plugin-dir", &p.pluginDir),
			listField("backend-config", &p.backendConfigs),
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

// toggleField builds a checkbox form field bound to a boolean. Space flips it.
func toggleField(label string, v *bool) sdkframes.FormField {
	return sdkframes.FormField{
		Label:      label,
		Value:      func() string { return checkbox(*v) },
		Selectable: true,
		OnSpace:    func() tea.Cmd { *v = !*v; return nil },
		SpaceHint:  "toggle",
	}
}

// textField builds a form field whose value is edited via a text prompt (Space).
func textField(label string, v *string) sdkframes.FormField {
	return sdkframes.FormField{
		Label:      label,
		Value:      func() string { return display(*v) },
		Selectable: true,
		OnSpace:    func() tea.Cmd { return editText(label, *v, func(s string) { *v = s }) },
		SpaceHint:  "edit",
	}
}

// listField builds a form field that edits a space-separated string slice (Space).
func listField(label string, v *[]string) sdkframes.FormField {
	return sdkframes.FormField{
		Label:      label,
		Value:      func() string { return display(strings.Join(*v, " ")) },
		Selectable: true,
		SpaceHint:  "edit",
		OnSpace: func() tea.Cmd {
			return editText(label, strings.Join(*v, " "), func(s string) {
				if fields := strings.Fields(s); len(fields) > 0 {
					*v = fields
				} else {
					*v = nil
				}
			})
		},
	}
}

// editText returns a command that opens a text input prompt and stores the
// result via set.
func editText(label, current string, set func(string)) tea.Cmd {
	return func() tea.Msg {
		return sdk.RequestInputMsg{
			Request: sdk.InputText(label+":", current, func(value string) tea.Cmd {
				set(value)
				return nil
			}),
		}
	}
}

// run starts init with the form's values, or returns to the log of the init that
// runs. Busy reports it before the next key, so no other terraform starts beside it.
func (p *Plugin) run() tea.Cmd {
	if p.Busy() {
		p.ShowRun()
		return nil
	}
	p.stack.Reset()
	p.stack.Push(p.buildForm())
	lw, ch := sdkframes.NewLineWriter()
	p.ch = ch
	sf := sdkframes.NewStreamFrame("terraform init", ch, p.Cancel).WithElapsed(p.timer.FormatElapsed)
	p.result = newResultFrame(&p.timer, sf)
	p.stack.Push(p.result)
	return p.submit(lw)
}

// Cancel aborts any in-flight terraform operation.
func (p *Plugin) Cancel() {
	if p.cancelFn != nil {
		p.cancelFn()
		p.cancelFn = nil
	}
}

func (p *Plugin) submit(lw *sdkframes.LineWriter) tea.Cmd {
	p.Cancel()
	ctx, cancel := context.WithCancel(context.Background())
	p.cancelFn, p.running = cancel, true
	svc := p.Svc
	opts := sdk.InitOptions{
		Upgrade:       chosen(p.upgrade, false, p.typed.Upgrade),
		Reconfigure:   chosen(p.reconfigure, false, p.typed.Reconfigure),
		BackendConfig: p.backendConfigs,
		ForceCopy:     p.forceCopy,
		Get:           chosen(p.get, true, nil),
		FromModule:    p.fromModule,
		PluginDir:     p.pluginDir,
		Writer:        lw,
	}
	if !p.backend {
		opts.Backend = sdk.BackendDisabled
	} else if p.typed.Backend != nil {
		opts.Backend = sdk.BackendEnabled
	}

	start := time.Now()
	return tea.Batch(
		func() tea.Msg {
			err := svc.Init(ctx, opts)
			lw.Close()
			return InitResultMsg{Err: err, Duration: time.Since(start)}
		},
		p.timer.Start(),
		sdkframes.WaitForLine(p.ch),
	)
}

// chosen returns the value of an option for terraform, and nil when it is terraform's
// default and no flag was typed.
func chosen(value, byDefault bool, typed *bool) *bool {
	if value == byDefault && typed == nil {
		return nil
	}
	return &value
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

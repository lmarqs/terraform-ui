package sdk

import tea "github.com/charmbracelet/bubbletea"

// Plugin is the interface that all tfui features must implement to participate
// in the plugin system. Each plugin provides a focused view accessible via a
// single key press from the home screen.
type Plugin interface {
	// ID returns the unique identifier used as the key in the tfui.yaml plugins map.
	ID() string

	// Name returns the human-readable display name shown in the status bar and home menu.
	Name() string

	// Description returns a one-line summary of the plugin's purpose.
	Description() string

	// Init initializes the plugin with shared dependencies and returns an
	// optional startup command. PluginDeps is invariant for the process
	// lifetime; live terraform state lives on the immutable Context, which
	// plugins receive via ContextChangedEvent.
	Init(deps *PluginDeps) tea.Cmd

	// Update processes a bubbletea message and returns the updated plugin and an optional command.
	Update(msg tea.Msg) (Plugin, tea.Cmd)

	// View renders the plugin's UI within the given width and height constraints.
	View(width, height int) string

	// Configure applies the options of the plugin's block in tfui.hcl. tfui first calls it
	// with each option alone, and an error stops tfui at the line of that option.
	Configure(cfg map[string]interface{}) error

	// Ready reports whether the plugin has loaded its data and is ready to display.
	Ready() bool
}

// OptionReader is an optional interface for a plugin that reads options of its
// plugin block in tfui.hcl. Any other option there is an error, and so is every
// option of a plugin without this interface; enabled is read for every plugin.
type OptionReader interface {
	Options() []string
}

// Activatable is an optional interface plugins can implement to perform work
// when the user navigates to them (e.g., trigger a plan on first visit).
type Activatable interface {
	Activate() tea.Cmd
}

// Countable is an optional interface plugins implement to report item counts
// for display in the content border title (e.g., "State Browser (30/1549)").
type Countable interface {
	Count() (filtered int, total int)
}

// Pinnable is an optional interface plugins implement to report pinned item count
// for display in the content border title.
type Pinnable interface {
	PinnedCount() int
}

// Positionable is an optional interface plugins implement to report cursor
// position for display in the content border title (e.g., "[3/30]").
type Positionable interface {
	CursorPosition() (cursor int, navigable int)
}

// Hintable is an optional interface plugins implement to supply
// context-sensitive key hints for the status bar without needing a full Stack.
type Hintable interface {
	Hints() []KeyHint
}

// Busy is an optional interface plugins implement to report that Terraform is
// running for them, which may hold a state lock. The App rejects quitting,
// navigation and Context changes while any plugin is Busy, so a terraform call
// is not killed or raced (:q! still quits). A result that is pending without
// Terraform, such as a policy-only risk assessment, keeps Ready false instead.
// The App also keeps Esc from the root frame of a Busy view, unless the view asks
// a question or is a PlanCompletedHandler, which only waits for a plan it reads
// (docs/development/view-contract.md, Cancellation).
// The operation decides the answer, not the frame that shows it: it stays true when
// the user closes that frame, until the operation's own result arrives.
type Busy interface {
	Busy() bool
}

// Cancellable is an optional interface plugins implement to support aborting
// in-flight terraform operations. The app calls Cancel() when deactivating a
// plugin or navigating away, which must cancel the context passed to the
// service so the terraform subprocess is terminated.
type Cancellable interface {
	Cancel()
}

// Leaver is an optional interface for a plugin that shows something only while the user
// looks at it, such as a revealed value. The App calls Leave when another view becomes
// active, also one that opens on top.
type Leaver interface {
	Leave()
}

// DeactivateMsg is returned by a plugin's Update to signal the app should
// deactivate it and return to the home screen.
type DeactivateMsg struct{}

// NavigateMsg is returned by a plugin to request the app navigate to another
// plugin by ID. The app applies the target plugin's NavBehavior (push/replace).
type NavigateMsg struct {
	PluginID string
}

// KeyCapturer is an optional interface plugins implement to signal they need
// exclusive keyboard input (an open filter, the terraform console REPL). While
// CapturesKeys() returns true, the app routes every key to the plugin, through
// its frame stack if it has one, except ctrl+c (quit) and ctrl+s (log the active view's name).
type KeyCapturer interface {
	CapturesKeys() bool
}

// StdoutEmitter is an optional interface plugins implement to produce content
// on stdout after the model exits. The plugin owns the bytes — the framework
// just pumps them to os.Stdout. JSON intent is plugin state (set via the
// plugin's typed Input at Activate time); the SDK does not interpret it.
type StdoutEmitter interface {
	Stdout() ([]byte, error)
}

// StderrEmitter is an optional interface plugins implement to produce post-quit
// stderr content (warnings, summaries) independent of TUI rendering.
type StderrEmitter interface {
	Stderr() []byte
}

// ExitCoder is an optional interface plugins implement to control the process
// exit code in standalone/CI mode (e.g., plan returns 2 when changes are present).
type ExitCoder interface {
	ExitCode() int
}

// Statusable is an optional interface plugins implement to expose their
// lifecycle Status. The macro-driven CI path reads it to short-circuit
// WaitUntil once the plugin reaches a terminal state (StatusDone or
// StatusError) — Ready() alone covers Done but not Error.
type Statusable interface {
	Status() Status
}

// Shutdowner is an optional interface plugins implement to release what they
// leave on disk when the program ends (e.g., plan removes its temp plan file,
// which holds variable values in plaintext). The session calls Shutdown once
// on every registered plugin after the BubbleTea program or macro driver
// stops, when Session.Run or the verb run returns, before the process exits.
// On a SIGINT, a SIGTERM or a TUI quit, Shutdown runs after every terraform
// process has exited. A forced exit (a second signal, or a signal while tfui
// waits for terraform) skips the wait and still runs Shutdown. A signal after
// terraform has finished ends the process once Shutdown has run.
type Shutdowner interface {
	Shutdown()
}

// ResultScreen is an optional interface for a plugin whose result is a screen of its
// own, drawn without a frame. Closing its last frame, such as the log, uncovers that
// screen instead of leaving the plugin.
type ResultScreen interface {
	// ResultFailed reports that the result is a failure. Leaving it starts nothing in
	// the view underneath, which stays as it was.
	ResultFailed() bool
}

// Reopener is an optional interface for a plugin that decides for itself what to run
// again when the user asks by name for its view, which an analysis view covered.
type Reopener interface {
	Reopen() tea.Cmd
}

// PluginFactory is a constructor function that creates a new plugin instance
// bound to the given terraform service.
type PluginFactory func(svc Service) Plugin

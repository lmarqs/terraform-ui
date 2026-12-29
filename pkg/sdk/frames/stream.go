package frames

import (
	"bytes"
	"sync"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
)

// StreamLineMsg carries a single log line from an in-progress terraform command.
type StreamLineMsg struct {
	Stream <-chan string // the run it belongs to
	Line   string
}

// StreamDoneMsg signals that the command's output channel has been closed.
type StreamDoneMsg struct {
	Stream <-chan string // the run it belongs to
}

// LineWriter implements io.Writer, splitting input into lines and
// forwarding each complete line to a channel for BubbleTea consumption.
type LineWriter struct {
	mu     sync.Mutex
	ch     chan<- string
	buf    []byte
	closed bool
}

// NewLineWriter creates a LineWriter. The returned receive-only channel carries
// one string per complete line. Call Close after the command finishes to flush
// any partial trailing line and signal channel closure to consumers.
func NewLineWriter() (*LineWriter, <-chan string) {
	ch := make(chan string, 256)
	return &LineWriter{ch: ch}, ch
}

// Write splits p on newlines and sends each complete line to the channel.
// Lines exceeding the buffer capacity are silently dropped to avoid blocking.
func (w *LineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	for {
		idx := bytes.IndexByte(w.buf, '\n')
		if idx < 0 {
			break
		}
		line := string(w.buf[:idx])
		w.buf = w.buf[idx+1:]
		select {
		case w.ch <- line:
		default:
		}
	}
	return len(p), nil
}

// Close flushes any trailing partial line and closes the channel. Idempotent.
func (w *LineWriter) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	w.closed = true
	if len(w.buf) > 0 {
		select {
		case w.ch <- string(w.buf):
		default:
		}
	}
	close(w.ch)
}

// WaitForLine returns a Cmd that blocks until one line arrives on ch or the channel closes.
// On close it emits StreamDoneMsg; otherwise StreamLineMsg. ch must not be nil: the Cmd would never return, and the
// macro driver runs one Cmd at a time.
func WaitForLine(ch <-chan string) tea.Cmd {
	return func() tea.Msg {
		line, ok := <-ch
		if !ok {
			return StreamDoneMsg{Stream: ch}
		}
		return StreamLineMsg{Stream: ch, Line: line}
	}
}

// Quitter is a frame that gives up some of its keys to quit tfui.
type Quitter interface {
	Quits(key tea.KeyMsg) bool
}

// StreamFrame renders streaming terraform output as a scrollable log.
// It auto-scrolls to the bottom while the command is running; any upward movement
// stops auto-scroll until the user moves to the end.
//
// A cancelled run can still send messages after the next run opened its own frame,
// so the frame ignores those of another stream.
//
// Cancellation: ^c (first press) calls cancelFn for a graceful SIGINT.
// A second ^c asks whether to quit tfui, which waits for terraform. Nothing here
// forces terraform to stop, since it gets one interrupt (ADR-0023).
type StreamFrame struct {
	title      string
	lines      []string
	scrollY    int
	autoScroll bool
	done       bool
	ch         <-chan string
	cancelFn   func()
	sigintSent bool
	confirm    *ConfirmFrame
	panel      *ui.ContentPanel
	elapsed    func() string
}

// NewStreamFrame creates a StreamFrame.
// title is displayed as context (e.g. "terraform plan").
// ch receives log lines produced by a LineWriter.
// cancelFn is invoked on the first ^c for graceful cancellation.
func NewStreamFrame(title string, ch <-chan string, cancelFn func()) *StreamFrame {
	return &StreamFrame{
		title:      title,
		autoScroll: true,
		ch:         ch,
		cancelFn:   cancelFn,
		panel:      ui.NewContentPanel(),
	}
}

// WithElapsed wires an elapsed-time provider so the stream renders a header line
// (title + elapsed) as its first line — always, even before the command emits any
// output. This gives immediate feedback during the silent startup phase (state
// lock, init, refresh) instead of a blank panel. Returns the frame for chaining.
func (f *StreamFrame) WithElapsed(elapsed func() string) *StreamFrame {
	f.elapsed = elapsed
	return f
}

func (f *StreamFrame) ID() string { return "stream" }

func (f *StreamFrame) Update(msg tea.Msg) (sdk.Frame, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok && f.confirm != nil {
		next, cmd := f.confirm.Update(key)
		if next == nil {
			f.confirm = nil
		}
		return f, cmd
	}

	switch msg := msg.(type) {
	case StreamLineMsg:
		if msg.Stream != f.ch {
			return f, nil
		}
		f.lines = append(f.lines, msg.Line)
		return f, WaitForLine(f.ch)

	case StreamDoneMsg:
		if msg.Stream != f.ch {
			return f, nil
		}
		f.End()
		return f, nil

	case tea.KeyMsg:
		if f.done {
			if msg.String() == "esc" {
				return nil, nil
			}
			f.handleScroll(msg)
			return f, nil
		}
		switch msg.String() {
		case "ctrl+c":
			if !f.sigintSent {
				f.sigintSent = true
				if f.cancelFn != nil {
					f.cancelFn()
				}
				return f, nil
			}
			f.confirm = NewConfirmFrame(
				"Terraform is still stopping. Quit tfui?\n"+
					"tfui then waits for terraform; Ctrl+C there forces the exit\n"+
					"and may leave infrastructure in a partial state.",
				nil,
				nil,
			)
			return f, nil
		default:
			f.handleScroll(msg)
			return f, nil
		}
	}
	return f, nil
}

// End marks the command as ended. Its result can overtake the last lines, which the
// log still takes.
func (f *StreamFrame) End() {
	f.done = true
	f.confirm = nil
}

func (f *StreamFrame) Quits(key tea.KeyMsg) bool {
	switch key.String() {
	case "ctrl+c":
		return f.done || f.confirm != nil
	case "y", "Y":
		return f.confirm != nil
	}
	return false
}

// IsConfirming tells the App that y answers what the frame draws.
func (f *StreamFrame) IsConfirming() bool { return f.confirm != nil }

func (f *StreamFrame) handleScroll(msg tea.KeyMsg) {
	move := ui.MoveFor(msg)
	switch move {
	case ui.MoveUp, ui.MovePageUp, ui.MoveStart:
		f.autoScroll = false
	case ui.MoveEnd:
		f.autoScroll = true
	}
	f.scrollY = f.panel.ScrollText(move, f.scrollY, len(f.lines))
}

func (f *StreamFrame) View(width, height int) string {
	if f.confirm != nil {
		return f.confirm.View(width, height)
	}
	if height <= 0 {
		height = 20
	}

	// A sticky elapsed header occupies the first line so it never scrolls away;
	// the log fills the remaining height beneath it.
	header := f.headerLine()
	logHeight := height
	if header != "" {
		logHeight = height - 1
	}

	// Advance auto-scroll to the bottom before rendering.
	if f.autoScroll && len(f.lines) > 0 {
		f.scrollY = len(f.lines) - 1
	}

	body, top, _ := f.panel.RenderText(f.lines, width, logHeight, f.scrollY)
	f.scrollY = top

	switch {
	case header == "":
		return body
	case body == "":
		return header
	default:
		return header + "\n" + body
	}
}

// headerLine returns the sticky elapsed header, or "" when no elapsed provider
// is wired (in which case the frame renders the log alone).
func (f *StreamFrame) headerLine() string {
	if f.elapsed == nil {
		return ""
	}
	return sdk.StyleFaintItalic.Render(f.title + "... " + f.elapsed())
}

func (f *StreamFrame) Hints() []sdk.KeyHint {
	if f.confirm != nil {
		return f.confirm.Hints()
	}
	if f.done {
		return []sdk.KeyHint{sdk.HintBack}
	}
	if f.sigintSent {
		return []sdk.KeyHint{{Key: "^c", Description: "quit"}}
	}
	return []sdk.KeyHint{{Key: "^c", Description: "cancel"}}
}

// Lines returns a snapshot of all accumulated log lines.
// Useful for re-displaying the log after the frame has been popped.
func (f *StreamFrame) Lines() []string {
	result := make([]string, len(f.lines))
	copy(result, f.lines)
	return result
}

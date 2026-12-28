package macro

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

type Manifest struct {
	Width  int         `json:"width"`
	Height int         `json:"height"`
	Frames []FrameMeta `json:"frames"`
}

type FrameMeta struct {
	File    string `json:"file"`
	DelayMs int64  `json:"delay_ms"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
}

type Recorder struct {
	inner    tea.Model
	dir      string
	width    int
	height   int
	frames   []FrameMeta
	tape     []string
	running  int // where the tape's last Running key begins
	frameNum int
	lastTime time.Time
	writeErr error
}

// keyGate is a model that drops some keys. A replay runs at another pace, so a dropped key
// in the tape could act there.
type keyGate interface {
	AcceptsKey(msg tea.KeyMsg) bool
}

// Replay is what a key leaves in the tape, so that a replay, where every command has ended
// before the next key, ends like the session.
type Replay struct {
	Keys []tea.KeyMsg
	// Running marks a key pressed in a view that ran terraform. It may leave that view.
	Running bool
	// Returned marks a key that showed that view again while terraform still ran. The tape
	// takes back the keys since the last Running one, because opening the view in a replay
	// starts it afresh.
	Returned bool
}

// keyReplayer is a model that knows, after it handled a key, what the key leaves in the tape.
type keyReplayer interface {
	ReplayKey(pressed tea.KeyMsg) Replay
}

func NewRecorder(inner tea.Model, dir string, width, height int) *Recorder {
	return &Recorder{
		inner:    inner,
		dir:      dir,
		width:    width,
		height:   height,
		lastTime: time.Now(),
	}
}

// Inner returns the wrapped model (nil in headless mode).
func (r *Recorder) Inner() tea.Model {
	return r.inner
}

func (r *Recorder) Init() tea.Cmd {
	if r.inner == nil {
		return nil
	}
	return r.inner.Init()
}

func (r *Recorder) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, recorded := msg.(tea.KeyMsg)
	if gate, ok := r.inner.(keyGate); ok && recorded {
		recorded = gate.AcceptsKey(key)
	}
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		r.recordResize(size)
	}

	var cmd tea.Cmd
	if r.inner != nil {
		r.inner, cmd = r.inner.Update(msg)
	}
	if recorded {
		replay := Replay{Keys: []tea.KeyMsg{key}}
		if replayer, ok := r.inner.(keyReplayer); ok {
			replay = replayer.ReplayKey(key)
		}
		r.record(replay)
	}
	if r.inner != nil {
		r.CaptureView(r.inner.View())
	}
	return r, cmd
}

func (r *Recorder) View() string {
	if r.inner == nil {
		return ""
	}
	return r.inner.View()
}

// Finalize writes the manifest and the tape. It returns the first frame write error as well, so a
// recording that lost a frame never looks complete.
func (r *Recorder) Finalize() error {
	if err := os.MkdirAll(r.dir, 0o700); err != nil {
		return errors.Join(r.writeErr, err)
	}

	manifest := Manifest{
		Width:  r.width,
		Height: r.height,
		Frames: r.frames,
	}
	if err := writePrivateFile(filepath.Join(r.dir, "manifest.json"), sdk.MarshalJSON(manifest)); err != nil {
		return errors.Join(r.writeErr, err)
	}

	if len(r.tape) > 0 {
		tapeContent := strings.Join(r.tape, "\n") + "\n"
		return errors.Join(r.writeErr, writePrivateFile(filepath.Join(r.dir, "recording.tape"), []byte(tapeContent)))
	}
	return r.writeErr
}

func (r *Recorder) CaptureView(view string) {
	r.frameNum++
	filename := fmt.Sprintf("frame_%04d.txt", r.frameNum)

	now := time.Now()
	var delayMs int64
	if r.frameNum > 1 {
		delayMs = now.Sub(r.lastTime).Milliseconds()
	}
	r.lastTime = now

	path := filepath.Join(r.dir, filename)
	err := os.MkdirAll(r.dir, 0o700)
	if err == nil {
		err = writePrivateFile(path, []byte(view))
	}
	if err != nil && r.writeErr == nil {
		r.writeErr = err
	}

	r.frames = append(r.frames, FrameMeta{
		File:    filename,
		DelayMs: delayMs,
		Width:   r.width,
		Height:  r.height,
	})
}

func (r *Recorder) record(replay Replay) {
	if replay.Running {
		r.running = len(r.tape)
	}
	if replay.Returned {
		isKey := func(line string) bool { return !strings.HasPrefix(line, "resize ") }
		r.tape = append(r.tape[:r.running], slices.DeleteFunc(slices.Clone(r.tape[r.running:]), isKey)...)
	}
	for _, key := range replay.Keys {
		r.recordKey(key)
	}
}

func (r *Recorder) recordKey(msg tea.KeyMsg) {
	elapsed := time.Since(r.lastTime)
	if elapsed > 200*time.Millisecond && len(r.tape) > 0 {
		r.tape = append(r.tape, fmt.Sprintf("sleep %s", roundDuration(elapsed)))
	}

	key := KeyToString(msg)
	if key != "" {
		r.tape = append(r.tape, fmt.Sprintf("key %s", key))
	}
	r.lastTime = time.Now()
}

// Resize updates the recorder's dimensions (used by headless runner on CmdResize).
func (r *Recorder) Resize(width, height int) {
	r.width = width
	r.height = height
}

func (r *Recorder) recordResize(msg tea.WindowSizeMsg) {
	r.width = msg.Width
	r.height = msg.Height
	r.tape = append(r.tape, fmt.Sprintf("resize %d %d", msg.Width, msg.Height))
}

// writePrivateFile writes data to a file only the user can read.
func writePrivateFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	// A device or a pipe is not ours to chmod.
	if err == nil && info.Mode().IsRegular() {
		if err = f.Chmod(0o600); err == nil {
			err = f.Truncate(0)
		}
	}
	if err == nil {
		_, err = f.Write(data)
	}
	return errors.Join(err, f.Close())
}

func roundDuration(d time.Duration) string {
	ms := d.Milliseconds()
	if ms < 100 {
		return "100ms"
	}
	rounded := (ms / 100) * 100
	return time.Duration(rounded * int64(time.Millisecond)).String()
}

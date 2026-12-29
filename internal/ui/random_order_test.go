package ui

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	sdkui "github.com/lmarqs/terraform-ui/pkg/sdk/ui"
	tfuichdir "github.com/lmarqs/terraform-ui/plugins/chdir"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
	tfuiworkspace "github.com/lmarqs/terraform-ui/plugins/workspace"
)

// TestRandomOrder presses keys while the commands and results of earlier keys are
// pending, in an order that the seed decides, and checks after each step that
//
//   - terraform runs in the directory and workspace, and on the address, that were on
//     the screen when the user pressed the key;
//   - y starts nothing without its question on the screen;
//   - typed text goes only to the input on the screen;
//   - the screen shows nothing of another directory or workspace;
//   - a value revealed in State's details shows nowhere else.
//
// TFUI_RANDOM_SEEDS=<n> runs n seeds instead of the fixed 100, from TFUI_RANDOM_FIRST=<seed>
// on if it is set.
func TestRandomOrder_GivenKeysAndResultsInAnyOrder_ShouldActOnWhatTheUserSaw(t *testing.T) {
	first, count := uint64(1), uint64(100)
	if n, err := strconv.ParseUint(os.Getenv("TFUI_RANDOM_FIRST"), 10, 64); err == nil {
		first = n
	}
	if n, err := strconv.ParseUint(os.Getenv("TFUI_RANDOM_SEEDS"), 10, 64); err == nil {
		count = n
	}
	t.Logf("seeds %d to %d", first, first+count-1)
	ran := map[string]int{}
	for seed := first; seed < first+count; seed++ {
		var s *session
		synctest.Test(t, func(t *testing.T) {
			s = newSession(t, seed)
			s.play(150)
		})
		for op, n := range s.ran {
			ran[op] += n
		}
		if s.violation != "" {
			t.Fatalf("seed %d: %s", seed, s.violation)
		}
	}
	t.Logf("terraform calls: %v", ran)
	var missed []string
	for _, op := range []string{"plan", "apply", "init", "rm", "mv", "taint", "import", "unlock", "show", "ws select", "ws new", "ws delete"} {
		if ran[op] == 0 {
			missed = append(missed, op)
		}
	}
	if count >= 1000 && ran["revealed"] == 0 {
		t.Error("no seed revealed a value, so the test does not check where one shows")
	}
	if count >= 1000 && len(missed) > 0 || count >= 100 && len(missed) > 4 {
		t.Errorf("no seed ran %v, so the test covers too little", missed)
	}
}

// revealedMarker is the value of every attribute that State reveals.
const revealedMarker = "revealed-value"

// keystroke is a key and what the user saw when pressing it.
type keystroke struct {
	key            string
	view, frame    string
	dir, workspace string
	target         string // the address or workspace the key acts on
	screen         string
	retries        bool // the view shows a failure that ctrl+r runs again
}

type pendingCmd struct {
	from keystroke
	cmd  tea.Cmd
}

type pendingMsg struct {
	from keystroke
	msg  tea.Msg
}

type session struct {
	*appDriver
	rng       *rand.Rand
	views     []string // the keys that open the few views of this session, so that they meet often
	hasty     int      // how often of 10 an older event arrives before the newest
	typing    []string // the keys still to press of a text or command
	cmds      []pendingCmd
	mu        sync.Mutex
	msgs      []pendingMsg
	running   keystroke         // the key whose command runs
	selected  map[string]string // terraform's workspace in each directory
	ran       map[string]int
	confirmed map[string]string // the target that each command last ran on
	drawn     string            // the screen after the last step
	steps     []string
	violation string
}

func newSession(t *testing.T, seed uint64) *session {
	s := &session{
		rng:       rand.New(rand.NewPCG(seed, 0)),
		selected:  map[string]string{"a": "default", "b": "default"},
		ran:       map[string]int{},
		confirmed: map[string]string{},
	}
	s.hasty = s.rng.IntN(10)
	s.views = []string{"esc", "esc", "s"}
	for _, i := range s.rng.Perm(len(opened))[:4] {
		s.views = append(s.views, opened[i])
	}
	base := s.service("a")
	base.WithDirFn = func(dir string) sdk.Service { return s.service(filepath.Base(dir)) }
	s.appDriver = newRoutedApp(t, base, "")
	chdir, _ := s.app.registry.ByID("chdir")
	chdir.(*tfuichdir.Plugin).SetMembers([]string{"a", "b"})
	s.queue(keystroke{dir: "a", workspace: "default"}, s.send(sdk.ContextSwitchRequestMsg{Chdir: "a", Workspace: "default"}))
	s.check()
	return s
}

func (s *session) fail(format string, args ...any) {
	if s.violation == "" {
		s.violation = fmt.Sprintf(format, args...) + "\nsteps:\n" + strings.Join(s.steps, "\n") + "\nscreen:\n" + s.screen()
	}
}

func (s *session) play(steps int) {
	for i := 0; i < steps && s.violation == ""; i++ {
		switch n := s.rng.IntN(100); {
		case n < 40 || len(s.cmds)+len(s.msgs) == 0:
			s.press(s.nextKey())
		case n < 72 && len(s.cmds) > 0:
			s.run(s.pick(len(s.cmds)))
		case len(s.msgs) > 0:
			s.deliver(s.pick(len(s.msgs)))
		}
		s.check()
	}
	s.settle()
	if ctx := s.app.holder.current; s.selected[ctx.Chdir.String()] != ctx.Workspace.String() {
		s.fail("terraform is on %s and the App on %s after everything arrived", s.selected[ctx.Chdir.String()], ctx.Workspace)
	}
}

// pick returns one of n pending events, often the newest, so that keys also get to see
// what they led to.
func (s *session) pick(n int) int {
	if s.rng.IntN(10) >= s.hasty {
		return n - 1
	}
	return s.rng.IntN(n)
}

// settle lets everything that is pending arrive. After a violation it only runs the
// commands, because no goroutine may outlive the test.
func (s *session) settle() {
	for {
		switch {
		case len(s.cmds) > 0:
			s.run(0)
		case len(s.msgs) > 0 && s.violation == "":
			s.deliver(0)
			s.check()
		default:
			s.mu.Lock()
			s.msgs = nil
			s.mu.Unlock()
			time.Sleep(2 * time.Second) // the ticks end
			synctest.Wait()
			if len(s.cmds) == 0 && !slices.ContainsFunc(s.msgs, func(m pendingMsg) bool { return !isTick(m.msg) }) {
				return
			}
		}
	}
}

func isTick(msg tea.Msg) bool {
	_, tick := msg.(sdkui.TimerTickMsg)
	return tick
}

// opened are the keys that open or leave a view, wherever the user is.
var opened = []string{"q", "R", "P", "B", "C", "p", "s", "w", "i", "v", ":state", ":plan", ":workspace", ":chdir", ":chdir", ":init", ":risk"}

// viewKeys are the keys that do something in a view.
var viewKeys = map[string][]string{
	"plan":      {"j", "k", "enter", " ", "a", "a", "A", "t", "e", "ctrl+r", "/", "!", "u", "l", "ctrl+u"},
	"state":     {"j", "k", "enter", " ", "d", "d", "m", "m", "t", "T", "n", "n", "e", "x", "ctrl+r", "/", "!", "u", "u", "ctrl+u"},
	"workspace": {"j", "j", "k", "enter", "s", "n", "d", "ctrl+r"},
	"chdir":     {"j", "k", "enter", "enter"},
	"init":      {"enter", "enter", "j", " "},
	"validate":  {"ctrl+r", "enter"},
	"risk":      {"enter", "j", "ctrl+r"},
	"phantom":   {"j", "ctrl+r"},
	"context":   {"j", "enter"},
}

func (s *session) nextKey() string {
	if len(s.typing) > 0 {
		key := s.typing[0]
		s.typing = s.typing[1:]
		return key
	}
	pick := func(keys []string) string { return keys[s.rng.IntN(len(keys))] }
	var key string
	switch view := s.view(); {
	case s.app.input.isOpen() && s.app.input.mode == sdk.InputRequestBool:
		return pick([]string{"y", "y", "y", "y", "n", "esc", "j"})
	case s.app.input.isOpen():
		key = pick([]string{"text", "text", "text", "text", "enter", "esc"})
	case s.app.commandMode:
		return pick([]string{"enter", "esc", "s"})
	case s.app.capturesKeys():
		return pick([]string{"d", "y", "enter", "esc", "down", " "})
	case s.frame() == "confirm" || view == "apply" || view == "taint" || view == "untaint" || view == "import" || view == "forceunlock":
		key = pick([]string{"y", "y", "y", "n", "esc", "p", "ctrl+r", ":state"})
	case s.frame() == "actions":
		return pick([]string{"d", "t", "m", "a", "esc"})
	case view == "state" && s.frame() == "inspect" && s.rng.IntN(2) == 0:
		return pick([]string{"x", "x", "x", "d", "R", "q", "esc", "C"})
	case view != "" && s.rng.IntN(10) < 7 && viewKeys[view] != nil:
		return pick(viewKeys[view])
	default:
		key = pick(s.views)
	}
	if key == "text" {
		s.typing = append(s.typing, "x", "1", "enter")
		return s.nextKey()
	}
	if len(key) > 1 && key[0] == ':' {
		s.typing = append(strings.Split(key, ""), "enter")
		return s.nextKey()
	}
	return key
}

func (s *session) view() string {
	if s.app.nav.Active() == nil {
		return ""
	}
	return s.app.nav.Active().ID()
}

func (s *session) frame() string {
	if p, ok := s.app.nav.Active().(sdk.Stackable); ok && !p.Stack().IsEmpty() {
		return p.Stack().Peek().ID()
	}
	return ""
}

var (
	addresses  = regexp.MustCompile(`aws_instance\.(\w+)__(\w+)__\w+`)
	workspaces = regexp.MustCompile(`\b([ab])_staging\b`)
)

func address(dir, workspace, name string) string {
	return "aws_instance." + dir + "__" + workspace + "__" + name
}

// seen returns the key as pressed on the current screen.
func (s *session) seen(key string) keystroke {
	ctx := s.app.holder.current
	p := keystroke{
		key: key, view: s.view(), frame: s.frame(), screen: s.drawn,
		dir: ctx.Chdir.String(), workspace: ctx.Workspace.String(),
	}
	if view, ok := s.app.nav.Active().(sdk.Statusable); ok {
		p.retries = view.Status() == sdk.StatusError
	}
	switch view := s.app.nav.Active().(type) {
	case *tfuistate.Plugin:
		p.target = view.SelectedResource().Address
	case *tfuiworkspace.Plugin:
		p.target = view.SelectedWorkspace()
	case interface{ SelectedChange() *sdk.PlanChange }:
		if change := view.SelectedChange(); change != nil {
			p.target = change.Resource.Address
		}
	}
	if p.frame == "inspect" {
		p.target = addresses.FindString(p.screen)
	}
	return p
}

func (s *session) press(key string) {
	from := s.seen(key)
	s.steps = append(s.steps, fmt.Sprintf("press %q in %s/%s of %s/%s at %q", key, from.view, from.frame, from.dir, from.workspace, from.target))
	msg := keyPress(key)
	switch key {
	case "ctrl+r":
		msg = tea.KeyMsg{Type: tea.KeyCtrlR}
	case "ctrl+u":
		msg = tea.KeyMsg{Type: tea.KeyCtrlU}
	case "down":
		msg = tea.KeyMsg{Type: tea.KeyDown}
	}
	before, want := s.inputs(), s.inputs()
	if s.app.holder.reading != nil {
		if cmd := s.send(msg); cmd != nil || s.inputs() != before || s.view() != from.view || s.frame() != from.frame {
			s.fail("%q acted while the workspace was read", key)
		}
		return
	}
	if msg.Type == tea.KeyRunes {
		switch {
		case s.app.input.isOpen():
			if s.app.input.mode == sdk.InputRequestText {
				want.answer += key
			}
		case s.app.commandMode:
			want.command += key
		case s.app.capturesKeys():
			want.filter += key
		}
	}
	s.queue(from, s.send(msg))
	if s.view() != from.view {
		return // the inputs of another view are not comparable
	}
	if got := s.inputs(); len(got.answer) > len(before.answer) && got != want ||
		len(got.command) > len(before.command) && got != want ||
		len(got.filter) > len(before.filter) && got != want ||
		want != before && got != want {
		s.fail("%q typed: inputs = %+v, want %+v", key, got, want)
	}
}

// inputs are the texts that the user can type into.
type inputs struct{ answer, command, filter string }

func (s *session) inputs() inputs {
	in := inputs{answer: s.app.input.answer, command: s.app.commandInput}
	if view, ok := s.app.nav.Active().(interface{ Filter() string }); ok {
		in.filter = view.Filter()
	}
	return in
}

func (s *session) queue(from keystroke, cmd tea.Cmd) {
	if cmd != nil {
		s.cmds = append(s.cmds, pendingCmd{from, cmd})
	}
}

// run starts a pending command. A command that waits, for a tick or for output, adds
// its message when it ends.
func (s *session) run(i int) {
	next := s.cmds[i]
	s.cmds = slices.Delete(s.cmds, i, i+1)
	s.running = next.from
	go func() {
		msg := next.cmd()
		s.mu.Lock()
		defer s.mu.Unlock()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, cmd := range batch {
				s.queue(next.from, cmd)
			}
			return
		}
		if _, quits := msg.(tea.QuitMsg); msg != nil && !quits {
			s.msgs = append(s.msgs, pendingMsg{next.from, msg})
		}
	}()
	synctest.Wait()
}

func (s *session) deliver(i int) {
	next := s.msgs[i]
	s.msgs = slices.Delete(s.msgs, i, i+1)
	if isTick(next.msg) {
		return // moves only the clocks
	}
	s.steps = append(s.steps, fmt.Sprintf("deliver %T of %q in %s", next.msg, next.from.key, next.from.view))
	before, picker, asked := s.app.holder.current, s.view(), s.app.input.isOpen()
	cmd := s.send(next.msg)
	from, after := next.from, s.app.holder.current
	if before.Chdir != after.Chdir || before.Workspace != after.Workspace {
		if _, ok := next.msg.(workspaceLoadedMsg); ok && picker != "chdir" {
			s.fail("the directory chosen in chdir changed from %q", picker)
		}
		if s.app.input.isOpen() {
			s.fail("the prompt %q of %s/%s is open in %s/%s", s.app.input.prompt, before.Chdir, before.Workspace, after.Chdir, after.Workspace)
		}
		// What follows, such as the load of the view below a picker, serves the new screen.
		s.drawn = s.screen()
		from = s.seen("context switch")
	}
	if !asked && s.app.input.isOpen() {
		s.checkPrompt(next.from)
	}
	s.queue(from, cmd)
}

// checkPrompt checks that the prompt that just opened asks about the key's target.
func (s *session) checkPrompt(from keystroke) {
	ctx := s.app.holder.current
	if from.dir != ctx.Chdir.String() || from.workspace != ctx.Workspace.String() {
		s.fail("the prompt %q of %s/%s opened in %s/%s", s.app.input.prompt, from.dir, from.workspace, ctx.Chdir, ctx.Workspace)
	}
	if from.frame == "actions" || !strings.Contains("dmtTn", from.key) || from.view != "state" && from.view != "plan" {
		return
	}
	if asks := shownPrompt(&s.app.input); !strings.Contains(asks, from.target) {
		s.fail("%q on %s asks %q", from.key, from.target, asks)
	}
}

func (s *session) check() {
	s.drawn = s.screen()
	ctx, view := s.app.holder.current, s.drawn
	for _, shown := range []string{"Chdir: " + ctx.Chdir.String() + " ", "Workspace: " + ctx.Workspace.String() + " "} {
		if !strings.Contains(view, shown) {
			s.fail("the header does not show %s", shown)
		}
	}
	for _, m := range addresses.FindAllStringSubmatch(view, -1) {
		if m[1] != ctx.Chdir.String() || m[2] != ctx.Workspace.String() {
			s.fail("%s/%s shows %s", ctx.Chdir, ctx.Workspace, m[0])
		}
	}
	for _, m := range workspaces.FindAllStringSubmatch(view, -1) {
		if m[1] != ctx.Chdir.String() {
			s.fail("%s shows the workspace %s", ctx.Chdir, m[0])
		}
	}
	if strings.Contains(view, revealedMarker) {
		s.ran["revealed"]++
		if s.view() != "state" || s.frame() != "inspect" {
			s.fail("%s/%s shows a value revealed in State's details", s.view(), s.frame())
		}
	}
	if s.app.input.isOpen() {
		if s.app.commandMode {
			s.fail("the prompt %q and the command bar are both open", s.app.input.prompt)
		}
		if !strings.Contains(view, strings.Split(s.app.input.prompt, "\n")[0]) {
			s.fail("the prompt %q takes the keys and is not on the screen", s.app.input.prompt)
		}
	}
	path := append(slices.Clone(s.app.nav.Below()), s.app.nav.Active())
	for i, p := range path {
		if p != nil && slices.Contains(path[i+1:], p) {
			s.fail("%s is in the return path twice", p.ID())
		}
	}
}

// terraform records a command that changes something, or that the user reads before a
// change, and checks it against the key that started it. target is empty when the
// command acts on the whole workspace.
func (s *session) terraform(ctx context.Context, op, dir, target string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s.ran[op]++
	from := s.running
	s.steps = append(s.steps, fmt.Sprintf("terraform %s %s in %s/%s", op, target, dir, s.selected[dir]))
	if dir != from.dir || s.selected[dir] != from.workspace {
		s.fail("%s ran in %s/%s for %q pressed in %s/%s", op, dir, s.selected[dir], from.key, from.dir, from.workspace)
	}
	retried := from.key == "ctrl+r" && from.retries
	if retried && s.confirmed[op] != target {
		s.fail("ctrl+r ran %s on %s after y confirmed %s", op, target, s.confirmed[op])
	}
	if !retried && !strings.Contains(from.screen, target) {
		s.fail("%s ran on %s, which was not on the screen for %q:\n%s", op, target, from.key, from.screen)
	}
	switch op {
	case "show", "ws select":
		if target != from.target {
			s.fail("%s ran on %s for %q pressed on %s", op, target, from.key, from.target)
		}
	case "apply", "rm", "mv", "taint", "untaint", "import", "unlock", "ws delete":
		asked := from.key == "y" && strings.Contains(from.screen, "?")
		auto := op == "apply" && from.key == "A" && from.view == "plan" && addresses.MatchString(from.screen)
		if !asked && !auto && !retried {
			s.fail("%s ran on %q without a question on the screen:\n%s", op, from.key, from.screen)
		}
		s.confirmed[op] = target
	}
	switch s.rng.IntN(12) {
	case 0:
		return errors.New("refused by the backend")
	case 1, 2, 3:
		return errors.New(lockError)
	}
	return nil
}

func (s *session) service(dir string) *sdktest.MockService {
	resourcesOf := func() []string {
		return []string{address(dir, s.selected[dir], "web"), address(dir, s.selected[dir], "db")}
	}
	return &sdktest.MockService{
		PlanFn: func(ctx context.Context, _ sdk.PlanOptions) (*sdk.PlanSummary, error) {
			if err := s.terraform(ctx, "plan", dir, ""); err != nil {
				return nil, err
			}
			planned := resourcesOf()
			if s.rng.IntN(3) == 0 {
				planned = planned[:1] // the plan prunes a pin on the other resource
			}
			return changes(planned...), nil
		},
		ApplyFn: func(ctx context.Context, _ sdk.ApplyOptions) error { return s.terraform(ctx, "apply", dir, "") },
		InitFn:  func(ctx context.Context, _ sdk.InitOptions) error { return s.terraform(ctx, "init", dir, "") },
		StateListFn: func(ctx context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
			return resources(resourcesOf()...), ctx.Err()
		},
		ShowFn: func(ctx context.Context, key sdk.InstanceKey, reveal string) (sdk.ResourceDetail, error) {
			text := "id = 1"
			if reveal != "" {
				text = revealedMarker
			}
			return sdk.ResourceDetail{Text: text, Sensitive: []string{"password", "token"}}, s.terraform(ctx, "show", dir, key.Address)
		},
		StateRmFn:   func(ctx context.Context, address string) error { return s.terraform(ctx, "rm", dir, address) },
		StateMoveFn: func(ctx context.Context, source, _ string) error { return s.terraform(ctx, "mv", dir, source) },
		TaintFn:     func(ctx context.Context, address string) error { return s.terraform(ctx, "taint", dir, address) },
		UntaintFn:   func(ctx context.Context, address string) error { return s.terraform(ctx, "untaint", dir, address) },
		ImportFn: func(ctx context.Context, address, _ string) error {
			return s.terraform(ctx, "import", dir, address)
		},
		ForceUnlockFn: func(ctx context.Context, lockID string, _ sdk.ForceUnlockOptions) error {
			return s.terraform(ctx, "unlock", dir, lockID)
		},
		WorkspaceFn: func(ctx context.Context) (string, error) { return s.selected[dir], ctx.Err() },
		WorkspaceListFn: func(ctx context.Context) ([]string, error) {
			return []string{"default", dir + "_staging"}, ctx.Err()
		},
		WorkspaceSelectFn: func(ctx context.Context, name string) error {
			err := s.terraform(ctx, "ws select", dir, name)
			if err == nil {
				s.selected[dir] = name
			}
			return err
		},
		WorkspaceNewFn: func(ctx context.Context, name string) error {
			err := s.terraform(ctx, "ws new", dir, name)
			if err == nil {
				s.selected[dir] = name
			}
			return err
		},
		WorkspaceDeleteFn: func(ctx context.Context, name string, _ sdk.WorkspaceDeleteOptions) error {
			return s.terraform(ctx, "ws delete", dir, name)
		},
	}
}

package browser_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/browser"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
	"github.com/muesli/termenv"
)

type disk struct{ name, size string }

func disks(names ...string) []disk {
	items := make([]disk, len(names))
	for i, name := range names {
		items[i] = disk{name: name, size: "1G"}
	}
	return items
}

func numbered(count int) []disk {
	items := make([]disk, count)
	for i := range items {
		items[i] = disk{name: fmt.Sprintf("disk.n%02d", i), size: "1G"}
	}
	return items
}

// host is the least a plugin does around a browser.
type host struct {
	*browser.Browser[disk]
	deps      *sdktest.PluginDepsHarness
	stack     *sdk.Stack
	log       *bytes.Buffer
	inspected []string
	withheld  sdk.HintSet
	values    map[string][]sdk.ResourceValue // by name of the disk
}

func (h *host) pinnedOnly() bool { return strings.Contains(h.FilterLine(80), "[pinned]") }

func newHost(items []disk, extra int) *host {
	h := &host{deps: sdktest.NewDeps(&sdktest.MockService{}), stack: sdk.NewStack(), log: &bytes.Buffer{}}
	h.deps.Deps.Logger = debugLogger(h.log)
	base := sdk.NewPluginBase("disks", "Disks", "Lists disks")
	base.InitBase(h.deps.Deps)
	h.Browser = browser.New(browser.Options[disk]{
		Plugin:  &base,
		Pins:    base.ContextPins(),
		Stack:   h.stack,
		Address: func(d disk) string { return d.name },
		Row:     func(d disk, label string) string { return label + " " + d.size },
		Inspect: func() tea.Cmd {
			if item, ok := h.Selected(); ok {
				h.inspected = append(h.inspected, item.name)
			}
			return nil
		},
		Match: func(filter string) func(disk) bool {
			if size, ok := strings.CutPrefix(filter, "+"); ok {
				return func(d disk) bool { return d.size == size }
			}
			return nil
		},
		Withheld: func() sdk.HintSet { return h.withheld },
		Values:   func(d disk) []sdk.ResourceValue { return h.values[d.name] },
	})
	h.SetItems(items, extra)
	return h
}

func debugLogger(out *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewTextHandler(out, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

var namedKeys = map[string]tea.KeyType{
	"enter": tea.KeyEnter, "esc": tea.KeyEsc, "space": tea.KeySpace, "up": tea.KeyUp, "down": tea.KeyDown,
	"left": tea.KeyLeft, "right": tea.KeyRight, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown,
	"ctrl+w": tea.KeyCtrlW, "ctrl+p": tea.KeyCtrlP, "ctrl+t": tea.KeyCtrlT, "ctrl+u": tea.KeyCtrlU, "ctrl+r": tea.KeyCtrlR,
}

func key(name string) tea.KeyMsg {
	if name == "space" {
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}
	}
	if keyType, ok := namedKeys[name]; ok {
		return tea.KeyMsg{Type: keyType}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(name)}
}

// press sends keys to the open filter, or to the list when there is none, and runs their
// commands.
func (h *host) press(keys ...string) {
	for _, name := range keys {
		var cmd tea.Cmd
		if h.Filtering() {
			cmd = h.stack.Update(key(name))
		} else {
			cmd, _ = h.HandleKey(key(name))
		}
		if cmd != nil {
			cmd()
		}
	}
}

func (h *host) pin(addresses ...string) {
	h.deps.Ctx.Pins = addresses
	h.PinsChanged()
}

func (h *host) shown() string {
	var names []string
	for _, item := range h.Shown() {
		names = append(names, item.name)
	}
	return strings.Join(names, " ")
}

func (h *host) at() string {
	pos, count := h.Position()
	return fmt.Sprintf("%d/%d", pos, count)
}

func (h *host) draw(width, height int) string {
	return ansi.Strip(h.Window(h.Rows(), nil, width, height))
}

func assertEqual[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func hintKeys(hints []sdk.KeyHint) string {
	var keys []string
	for _, hint := range hints {
		keys = append(keys, hint.Key+" "+hint.Description)
	}
	return strings.Join(keys, ", ")
}

var modules = disks("disk.root", "module.b.disk.two", "module.b.disk.one", "module.a.module.c.disk.deep")

func TestSetItems_GivenItems_ShouldListThemInOrderWithTheCursorOnTheFirst(t *testing.T) {
	h := newHost(modules, 0)

	assertEqual(t, "rows", strings.Join(h.Rows(), "\n"),
		"[ ] disk.root 1G\n[ ] module.b.disk.two 1G\n[ ] module.b.disk.one 1G\n[ ] module.a.module.c.disk.deep 1G")
	assertEqual(t, "position", h.at(), "0/4")
	item, ok := h.Selected()
	assertEqual(t, "selected", item, modules[0])
	assertEqual(t, "ok", ok, true)
	assertEqual(t, "node", h.CursorNode().Address(), "disk.root")
}

func TestSetItems_GivenOpenFilter_ShouldApplyItsTextToTheNewItems(t *testing.T) {
	h := newHost(disks("disk.web", "disk.db"), 0)
	h.press("/", "w", "e", "b")

	h.Clear()
	assertEqual(t, "filter while reloading", h.OpenFilterLine(40), "/ web█\n\n")
	assertEqual(t, "shown while reloading", h.shown(), "")
	h.SetItems(disks("disk.cache", "disk.web2", "disk.web3"), 0)

	assertEqual(t, "shown", h.shown(), "disk.web2 disk.web3")
	assertEqual(t, "filtering", h.Filtering(), true)
	h.press("3")
	assertEqual(t, "shown after typing on", h.shown(), "disk.web3")
}

func TestClear_GivenClosedFilter_ShouldDropItWithTheItemsAndExtraStops(t *testing.T) {
	h := newHost(disks("disk.web", "disk.db"), 2)
	h.press("/", "w", "e", "b", "esc")
	assertEqual(t, "filter before", h.Filter(), "web")

	h.Clear()

	assertEqual(t, "filter", h.Filter(), "")
	assertEqual(t, "shown", h.shown(), "")
	assertEqual(t, "position", h.at(), "0/0")
	_, ok := h.Selected()
	assertEqual(t, "selected", ok, false)
}

func TestSetFilter_GivenText_ShouldKeepWhatMatches(t *testing.T) {
	items := []disk{{"disk.a_x_b", "1G"}, {"module.m.disk.ab", "2G"}, {"disk.other", "2G"}}
	tests := []struct {
		name   string
		tree   bool
		filter string
		shown  string
		scored bool
	}{
		{name: "no text", shown: "disk.a_x_b module.m.disk.ab disk.other"},
		{name: "fuzzy text, best match first", filter: "ab", shown: "module.m.disk.ab disk.a_x_b", scored: true},
		{name: "fuzzy text in the tree, row order", tree: true, filter: "ab", shown: "module.m.disk.ab disk.a_x_b", scored: true},
		{name: "text the plugin matches, item order", filter: "+2G", shown: "module.m.disk.ab disk.other"},
		{name: "text without a match", filter: "zzz"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHost(items, 0)
			if tt.tree {
				h.press("ctrl+t")
			}
			h.SetFilter("ab")
			h.SetFilter(tt.filter)

			assertEqual(t, "shown", h.shown(), tt.shown)
			score, scored := h.Score("module.m.disk.ab")
			assertEqual(t, "scored", scored, tt.scored)
			assertEqual(t, "score is positive", score > 0, tt.scored)
			assertEqual(t, "log has the count", strings.HasSuffix(h.log.String(),
				fmt.Sprintf("msg=disks.filter results=%d\n", len(h.Shown()))), true)
		})
	}
}

func TestSetFilter_GivenNoMatch_ShouldAcceptEveryKeyOnTheEmptyList(t *testing.T) {
	h := newHost(modules, 0)
	h.SetFilter("zzz")

	h.press("down", "G", "pgup", "space", "enter")

	assertEqual(t, "position", h.at(), "0/0")
	assertEqual(t, "pins requested", len(h.deps.PinRequests), 0)
	assertEqual(t, "inspected", len(h.inspected), 0)
}

func TestSlash_GivenFilteredList_ShouldOpenAnEmptyFilterOverEveryItem(t *testing.T) {
	h := newHost(numbered(3), 0)
	h.SetFilter("n02")

	h.press("/")

	assertEqual(t, "filtering", h.Filtering(), true)
	assertEqual(t, "filter", h.Filter(), "")
	assertEqual(t, "shown", len(h.Shown()), 3)
}

func TestOpenFilter_GivenListKeys_ShouldActOnTheRows(t *testing.T) {
	h := newHost(modules, 0)
	h.press("/", "d", "i", "s", "k", "ctrl+t")
	assertEqual(t, "tree mode", h.TreeMode(), true)
	assertEqual(t, "rows", strings.Join(h.Rows(), "\n"), strings.Join([]string{
		"[ ] ▼ module.a (1)",
		"[ ] └─▼ module.c (1)",
		"[ ] │ └─disk.deep 1G",
		"[ ] ▼ module.b (2)",
		"[ ] ├─disk.one 1G",
		"[ ] └─disk.two 1G",
		"[ ] disk.root 1G",
	}, "\n"))

	h.press("enter")
	assertEqual(t, "stops after Enter folds the module", h.at(), "0/5")
	h.press("[")
	assertEqual(t, "stops after collapsing", h.at(), "0/3")
	h.press("]", "down", "down", "up", "space")
	assertEqual(t, "pins requested", strings.Join(h.deps.PinRequests, " "), "module.a.module.c.disk.deep")
	h.press("down", "enter")
	assertEqual(t, "inspected", strings.Join(h.inspected, " "), "module.a.module.c.disk.deep")
	assertEqual(t, "filter", h.Filter(), "disk")
}

func TestOpenFilter_GivenExtraStops_ShouldNavigateThroughThem(t *testing.T) {
	h := newHost(numbered(1), 2)
	h.press("/", "down", "down", "down")
	assertEqual(t, "position at the end", h.at(), "2/3")
	h.press("space")
	assertEqual(t, "pins requested", len(h.deps.PinRequests), 0)
	h.press("up", "up", "up")
	assertEqual(t, "position at the top", h.at(), "0/3")
}

func TestPinsChanged_GivenPinnedOnlyView_ShouldDropUnpinnedRowsAndEndWithTheLastPin(t *testing.T) {
	h := newHost(numbered(4), 0)
	h.pin("disk.n01", "disk.n02")
	assertEqual(t, "shown in the full view", len(h.Shown()), 4)
	h.press("ctrl+p", "down")
	assertEqual(t, "shown in the pinned-only view", h.shown(), "disk.n01 disk.n02")

	h.pin("disk.n01")
	assertEqual(t, "shown without the removed pin", h.shown(), "disk.n01")
	assertEqual(t, "pinned only", h.pinnedOnly(), true)
	assertEqual(t, "position", h.at(), "0/1")

	h.pin()
	assertEqual(t, "pinned only without a pin", h.pinnedOnly(), false)
	assertEqual(t, "shown without a pin", len(h.Shown()), 4)
}

func TestPinsChanged_GivenFullView_ShouldKeepTheCursor(t *testing.T) {
	h := newHost(numbered(4), 0)
	h.press("down", "down")

	h.pin("disk.n00")

	assertEqual(t, "position", h.at(), "2/4")
	assertEqual(t, "first row", h.Rows()[0], "[*] disk.n00 1G")
}

func TestPinsChanged_GivenAnOpenPalette_ShouldCloseItWithTheLastPin(t *testing.T) {
	h := newHost(numbered(2), 0)
	h.pin("disk.n00", "disk.n01")
	h.stack.Push(frames.NewActionFrame("2 pinned resources", nil))

	h.pin("disk.n00")
	assertEqual(t, "frames with a pin", h.stack.Depth(), 1)

	h.pin()
	assertEqual(t, "frames without a pin", h.stack.Depth(), 0)
}

func TestCtrlP_GivenPins_ShouldToggleThePinnedOnlyViewUnderTheFilter(t *testing.T) {
	h := newHost(numbered(4), 0)
	h.press("ctrl+p")
	assertEqual(t, "pinned only without a pin", h.pinnedOnly(), false)

	h.pin("disk.n01", "disk.n02")
	h.SetFilter("n02")
	h.press("ctrl+p")
	assertEqual(t, "shown", h.shown(), "disk.n02")
	h.SetFilter("")
	assertEqual(t, "shown without the filter", h.shown(), "disk.n01 disk.n02")
	h.press("ctrl+p")
	assertEqual(t, "shown in the full view", len(h.Shown()), 4)
}

func TestCtrlU_GivenPinnedOnlyView_ShouldRequestNoPinsAndStayUntilTheyGo(t *testing.T) {
	h := newHost(numbered(3), 0)
	h.press("ctrl+u")
	h.pin("disk.n01")
	h.press("ctrl+p", "ctrl+u")

	assertEqual(t, "requests", h.deps.ClearPinsCount, 2)
	assertEqual(t, "pinned only before the pins go", h.pinnedOnly(), true)
	assertEqual(t, "shown before the pins go", h.shown(), "disk.n01")
	assertEqual(t, "log", strings.Count(h.log.String(), "msg=disks.pin.clear-all.request\n"), 2)

	h.pin()

	assertEqual(t, "pinned only", h.pinnedOnly(), false)
	assertEqual(t, "shown", len(h.Shown()), 3)
}

func TestRebuild_GivenCursorOnAnExtraStop_ShouldReturnToTheFirstStop(t *testing.T) {
	tests := []struct {
		name     string
		rebuild  func(*host)
		position string
		selected string
	}{
		{"filter with a match", func(h *host) { h.SetFilter("n01") }, "0/3", "disk.n01"},
		{"filter without a match", func(h *host) { h.SetFilter("zzz") }, "0/2", ""},
		{"pinned-only view with a pinned item", func(h *host) { h.pin("disk.n01"); h.press("ctrl+p") }, "0/3", "disk.n01"},
		{"pinned-only view with other pins", func(h *host) { h.pin("disk.gone"); h.press("ctrl+p") }, "0/2", ""},
		{"tree mode", func(h *host) { h.press("ctrl+t") }, "0/4", "disk.n00"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHost(numbered(2), 2)
			h.press("G")
			assertEqual(t, "position before", h.at(), "3/4")
			assertEqual(t, "node on an extra stop", h.CursorNode() == nil, true)

			tt.rebuild(h)

			assertEqual(t, "position", h.at(), tt.position)
			item, ok := h.Selected()
			assertEqual(t, "selected", item.name, tt.selected)
			assertEqual(t, "on an item", ok, tt.selected != "")
			assertEqual(t, "on an extra stop", h.CursorNode() == nil, tt.selected == "")
			h.press("down")
			pos, _ := h.Position()
			assertEqual(t, "position after down", pos, 1)
		})
	}
}

func TestBrackets_GivenCursorOnAnExtraStop_ShouldKeepItThere(t *testing.T) {
	h := newHost(modules, 2)
	h.press("ctrl+t", "G", "up")
	assertEqual(t, "position", h.at(), "3/5")
	h.press("]")
	assertEqual(t, "position expanded", h.at(), "7/9")
	h.press("[")
	assertEqual(t, "position collapsed", h.at(), "3/5")
}

func TestBrackets_GivenFlatList_ShouldLeaveTheCursor(t *testing.T) {
	h := newHost(modules, 0)
	h.press("down", "[", "]")
	assertEqual(t, "position", h.at(), "1/4")
}

func TestSpace_GivenModuleRow_ShouldPinEveryItemInIt(t *testing.T) {
	h := newHost(modules, 0)
	h.press("ctrl+t", "down", "space")

	assertEqual(t, "pins requested", strings.Join(h.deps.PinRequests, " "), "module.b.disk.one module.b.disk.two")
	assertEqual(t, "log", strings.Contains(h.log.String(),
		`msg=disks.pin.toggle.request addresses="[module.b.disk.one module.b.disk.two]"`), true)
}

func TestRows_GivenPins_ShouldMarkThem(t *testing.T) {
	h := newHost(modules, 0)
	h.pin("module.b.disk.one", "module.a.module.c.disk.deep")
	assertEqual(t, "flat rows", strings.Join(h.Rows(), "\n"),
		"[ ] disk.root 1G\n[ ] module.b.disk.two 1G\n[*] module.b.disk.one 1G\n[*] module.a.module.c.disk.deep 1G")

	h.press("ctrl+t")
	assertEqual(t, "tree rows", strings.Join(h.Rows(), "\n"), "[*] ▶ module.a (1)\n[-] ▶ module.b (2)\n[ ] disk.root 1G")
}

func TestEnter_GivenRow_ShouldFoldAModuleAndInspectAnItem(t *testing.T) {
	for _, open := range []string{"enter", "i"} {
		t.Run(open, func(t *testing.T) {
			h := newHost(modules, 0)
			h.press("ctrl+t", open)
			assertEqual(t, "stops with the module open", h.at(), "0/4")
			h.press(open)
			assertEqual(t, "stops with the module folded", h.at(), "0/3")
			assertEqual(t, "inspected on a module", len(h.inspected), 0)

			h.press("G", open)
			assertEqual(t, "inspected", strings.Join(h.inspected, " "), "disk.root")
		})
	}
}

func TestReveal_GivenHiddenItems_ShouldGiveEachItsOwnRow(t *testing.T) {
	addresses := []string{"module.b.disk.one", "module.a.module.c.disk.deep"}
	h := newHost(modules, 0)
	h.press("ctrl+t")
	h.SetFilter("one")
	assertEqual(t, "shows all when filtered", h.ShowsAll(addresses), false)

	h.Reveal()

	assertEqual(t, "filter", h.Filter(), "")
	assertEqual(t, "shows all", h.ShowsAll(addresses), true)
	h.press("[")
	assertEqual(t, "shows all when collapsed", h.ShowsAll(addresses), false)
}

func TestReveal_GivenOpenFilter_ShouldKeepItsText(t *testing.T) {
	h := newHost(modules, 0)
	h.press("/", "o", "n", "e")

	h.Reveal()

	assertEqual(t, "filter", h.Filter(), "one")
	assertEqual(t, "shown", h.shown(), "module.b.disk.one")
}

func TestLeavePinnedOnly_GivenReveal_ShouldShowEveryItem(t *testing.T) {
	h := newHost(numbered(3), 0)
	h.pin("disk.n01")
	h.press("ctrl+p")

	h.LeavePinnedOnly()
	assertEqual(t, "shown before the next step", h.shown(), "disk.n01")
	h.Reveal()

	assertEqual(t, "shown", len(h.Shown()), 3)
	assertEqual(t, "pinned only", h.pinnedOnly(), false)
}

func TestHandleKey_GivenAKeyOfThePlugin_ShouldLeaveIt(t *testing.T) {
	h := newHost(numbered(2), 0)
	for _, name := range []string{"esc", "e", "!", "ctrl+r"} {
		cmd, handled := h.HandleKey(key(name))
		if handled || cmd != nil {
			t.Errorf("%s should be left to the plugin", name)
		}
	}
	for _, name := range []string{"[", "]", "ctrl+w", "left", "right", "ctrl+p", "down", "enter", "i", "space", "ctrl+t", "ctrl+u", "/"} {
		if _, handled := h.HandleKey(key(name)); !handled {
			t.Errorf("%s should be handled", name)
		}
	}
}

func TestHints_GivenView_ShouldNameTheKeysThatAct(t *testing.T) {
	tests := []struct {
		name     string
		items    []disk
		extra    int
		pins     []string
		keys     []string
		withheld sdk.HintSet
		want     string
	}{
		{name: "flat list", items: modules, want: "Enter inspect, / filter, Space pin, ^t tree, ^r refresh, q quit"},
		{name: "tree with modules", items: modules, keys: []string{"ctrl+t"},
			want: "Enter inspect, / filter, Space pin, ^t flat, [ collapse, ] expand, ^r refresh, q quit"},
		{name: "tree without modules", items: numbered(1), keys: []string{"ctrl+t"},
			want: "Enter inspect, / filter, Space pin, ^t flat, ^r refresh, q quit"},
		{name: "extra stop", items: modules, extra: 1, keys: []string{"G"}, want: "/ filter, ^t tree, ^r refresh, q quit"},
		{name: "no items", want: "^r refresh, q quit"},
		{name: "pins", items: modules, pins: []string{"disk.root"},
			want: "Enter inspect, / filter, ^t tree, ^p pinned, ^r refresh, ^u unpin all, q quit"},
		{name: "pinned-only view", items: modules, pins: []string{"disk.root"}, keys: []string{"ctrl+p"},
			want: "Enter inspect, / filter, ^t tree, ^p all, ^r refresh, ^u unpin all, q quit"},
		{name: "pinned-only view without a row", items: modules, pins: []string{"disk.gone"}, keys: []string{"ctrl+p"},
			want: "/ filter, ^t tree, ^p all, ^r refresh, ^u unpin all, q quit"},
		{name: "pins, no items", pins: []string{"disk.gone"}, want: "^r refresh, ^u unpin all, q quit"},
		{name: "pins, pin changes withheld", items: modules, pins: []string{"disk.root"}, withheld: sdk.HintSetPin | sdk.HintSetClearPins,
			want: "Enter inspect, / filter, ^t tree, ^p pinned, ^r refresh, q quit"},
		{name: "withheld", items: modules, withheld: sdk.HintSetInspect | sdk.HintSetRefresh,
			want: "/ filter, Space pin, ^t tree, q quit"},
		{name: "open filter", items: modules, keys: []string{"/"}, want: "Enter inspect, Space pin, Esc back"},
		{name: "open filter in the tree", items: modules, keys: []string{"ctrl+t", "/"},
			want: "Enter inspect, Space pin, [ collapse, ] expand, Esc back"},
		{name: "open filter, withheld", items: modules, keys: []string{"/"}, withheld: sdk.HintSetPin, want: "Enter inspect, Esc back"},
		{name: "open filter, pins", items: modules, pins: []string{"disk.root"}, keys: []string{"/"},
			want: "Enter inspect, Space pin, ^p pinned, Esc back"},
		{name: "open filter in the pinned-only view", items: modules, pins: []string{"disk.root"}, keys: []string{"ctrl+p", "/"},
			want: "Enter inspect, Space pin, ^p all, Esc back"},
		{name: "open filter, pins, no items", pins: []string{"disk.gone"}, keys: []string{"/"}, want: "Esc back"},
		{name: "open filter without a match", items: modules, keys: []string{"/", "z"}, want: "Esc back"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHost(tt.items, tt.extra)
			h.withheld = tt.withheld
			h.pin(tt.pins...)
			h.press(tt.keys...)

			hints := h.Hints()
			if h.Filtering() {
				hints = h.stack.Hints()
			}

			assertEqual(t, "hints", hintKeys(hints), tt.want)
		})
	}
}

func TestActions_GivenPins_ShouldAddTheBatchUnlessTheFilterIsOpen(t *testing.T) {
	edit, batch := ui.ActionChip{Key: "e", Label: "edit"}, ui.ActionChip{Key: "!", Label: "batch"}
	for _, tt := range []struct {
		name  string
		items []disk
		pins  []string
		keys  []string
		row   []ui.ActionChip
		want  []ui.ActionChip
	}{
		{name: "no pins", items: modules, row: []ui.ActionChip{edit}, want: []ui.ActionChip{edit}},
		{name: "pins", items: modules, pins: []string{"disk.root"}, row: []ui.ActionChip{edit}, want: []ui.ActionChip{edit, batch}},
		{name: "pins, no items", pins: []string{"disk.gone"}, want: []ui.ActionChip{batch}},
		{name: "open filter", items: modules, pins: []string{"disk.root"}, keys: []string{"/"}, row: []ui.ActionChip{edit}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := newHost(tt.items, 0)
			h.pin(tt.pins...)
			h.press(tt.keys...)

			if got := h.Actions(tt.row...); !slices.Equal(got, tt.want) {
				t.Errorf("actions = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestHints_GivenTheLastPinGone_ShouldOfferSpaceAgain(t *testing.T) {
	h := newHost(modules, 0)
	h.pin("disk.root")
	h.press("ctrl+p")

	h.pin()
	h.PinsChanged()

	assertEqual(t, "hints", hintKeys(h.Hints()), "Enter inspect, / filter, Space pin, ^t tree, ^r refresh, q quit")
}

func TestFilterLine_GivenView_ShouldSayWhatNarrowsTheList(t *testing.T) {
	tests := []struct {
		name  string
		keys  []string
		width int
		open  string
		line  string
	}{
		{name: "nothing", width: 40},
		{name: "open filter", keys: []string{"/", "n", "0"}, width: 40, open: "/ n0█\n\n", line: "/ n0█\n\n"},
		{name: "open filter in the pinned-only view", keys: []string{"ctrl+p", "/", "n"}, width: 40,
			open: "/ n█ [pinned]\n\n", line: "/ n█ [pinned]\n\n"},
		{name: "closed filter", keys: []string{"/", "n", "0", "esc"}, width: 40, line: "ᗊ: n0\n\n"},
		{name: "closed filter in the pinned-only view", keys: []string{"ctrl+p", "/", "n", "esc"}, width: 40, line: "ᗊ: n [pinned]\n\n"},
		{name: "pinned-only view", keys: []string{"ctrl+p"}, width: 40, line: "[pinned]\n\n"},
		{name: "text wider than the line", keys: []string{"/", "disk.n01", "esc"}, width: 7, line: "ᗊ: …n01\n\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHost(numbered(2), 0)
			h.pin("disk.n01")
			h.press(tt.keys...)

			assertEqual(t, "open filter line", h.OpenFilterLine(tt.width), tt.open)
			assertEqual(t, "filter line", h.FilterLine(tt.width), tt.line)
		})
	}
}

func TestWindow_GivenMoves_ShouldScrollOnlyAsFarAsTheCursorNeeds(t *testing.T) {
	h := newHost(numbered(10), 0)
	top := func() string { return strings.Fields(h.draw(40, 4))[2] }

	assertEqual(t, "top row", top(), "disk.n00")
	h.press("down", "down", "down", "down")
	assertEqual(t, "top row four down", top(), "disk.n01")
	h.press("up", "up")
	assertEqual(t, "top row two back up", top(), "disk.n01")
	h.press("pgdown")
	assertEqual(t, "position a page down", h.at(), "6/10")
	assertEqual(t, "top row a page down", top(), "disk.n03")
	h.press("G")
	assertEqual(t, "top row at the end", top(), "disk.n06")

	h.SetItems(numbered(10), 0)
	assertEqual(t, "top row of new items", top(), "disk.n00")
}

func TestWindow_GivenPaneWithoutRows_ShouldKeepTheScroll(t *testing.T) {
	h := newHost(numbered(20), 0)
	h.draw(40, 4)
	h.press("G")
	assertEqual(t, "window at the end", strings.Contains(h.draw(40, 4), "disk.n16"), true)

	h.press("g")
	h.draw(40, 0)
	h.press("down")

	top := strings.Fields(h.draw(40, 4))[2]
	assertEqual(t, "top row, reached from below", top, "disk.n01")
}

func TestWindow_GivenRebuildWhileScrolled_ShouldStartFromTheTop(t *testing.T) {
	h := newHost(numbered(20), 0)
	h.draw(40, 4)
	h.press("G")
	h.draw(40, 4)

	h.SetFilter("disk")
	h.press("down")

	assertEqual(t, "window", strings.Contains(h.draw(40, 4), "disk.n00"), true)
}

func TestWindow_GivenCursorRow_ShouldSelectIt(t *testing.T) {
	profile := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(profile) })
	h := newHost(numbered(2), 0)
	h.press("down")

	lines := strings.Split(h.Window([]string{"one", "two"}, nil, 10, 4), "\n")

	assertEqual(t, "other row", lines[0], "one")
	assertEqual(t, "cursor row", lines[1], sdk.StyleSelected.Width(10).Render("two"))
}

func TestWindow_GivenBlocks_ShouldKeepWhatIsAboveTheCursorsRowInView(t *testing.T) {
	h := newHost(numbered(4), 2)
	rows := append(h.Rows(), "", "Extras:", "first", "second")
	blocks := []ui.Block{{Start: 0, End: 1}, {Start: 1, End: 2}, {Start: 2, End: 3}, {Start: 3, End: 4}, {Start: 5, End: 7}, {Start: 7, End: 8}}
	draw := func() string {
		lines := strings.Split(ansi.Strip(h.Window(rows, blocks, 40, 2)), "\n")
		for i, line := range lines {
			lines[i] = strings.TrimRight(line, "▲▼ ")
		}
		return strings.Join(lines, "|")
	}
	draw()

	for _, step := range []struct{ key, want string }{
		{"G", "first|second"},
		{"up", "Extras:|first"},
		{"up", "[ ] disk.n03 1G|"},
		{"down", "Extras:|first"},
		{"pgup", "[ ] disk.n03 1G|"},
		{"g", "[ ] disk.n00 1G|[ ] disk.n01 1G"},
	} {
		h.press(step.key)
		assertEqual(t, "window after "+step.key, draw(), step.want)
	}
}

func TestWindow_GivenFirstStopBelowOtherRows_ShouldShowTheTopOfTheList(t *testing.T) {
	h := newHost(nil, 3)
	rows := []string{"nothing matches", "", "Extras:", "first", "second", "third"}
	blocks := []ui.Block{{Start: 2, End: 4}, {Start: 4, End: 5}, {Start: 5, End: 6}}
	draw := func() string { return ansi.Strip(h.Window(rows, blocks, 40, 4)) }
	draw()
	h.press("G")
	assertEqual(t, "top in view at the end", strings.Contains(draw(), "nothing matches"), false)

	h.press("g")

	assertEqual(t, "top in view at the start", strings.Contains(draw(), "nothing matches"), true)
}

func TestMove_GivenSelectedRowTallerThanThePane_ShouldScrollInsideItFirst(t *testing.T) {
	tall := "disk." + strings.Repeat("a", 20) + strings.Repeat("b", 20) + strings.Repeat("c", 20) + strings.Repeat("d", 20)
	h := newHost(disks(tall, "disk.last"), 0)
	h.press("ctrl+w")
	draw := func() string { return h.draw(22, 2) }
	first := draw()
	assertEqual(t, "starts at the top", strings.Contains(first, "disk."), true)

	steps := 0
	for ; strings.HasPrefix(h.at(), "0/"); steps++ {
		h.press("down")
		draw()
		if steps > 10 {
			t.Fatal("down never leaves the tall row")
		}
	}
	// 84 cells in lines of 20 take 5 lines or more, of which 2 show.
	if steps < 4 {
		t.Errorf("down left the tall row after %d moves, before its end was in view", steps)
	}

	h.press("pgup")
	assertEqual(t, "a page up lands on the row's end", strings.Contains(draw(), "d 1G"), true)
	h.SetFilter("")
	assertEqual(t, "a rebuild shows the row's start", draw(), first)
}

func TestOpenFilter_GivenRowTallerThanThePane_ShouldMovePastItAtOnce(t *testing.T) {
	h := newHost(disks("disk."+strings.Repeat("a", 80), "disk.last"), 0)
	h.press("ctrl+w", "/")
	h.draw(22, 2)

	h.press("down")

	assertEqual(t, "cursor", h.at(), "1/2")
}

func TestPan_GivenWideRows_ShouldLastUntilResetScroll(t *testing.T) {
	h := newHost(disks("disk."+strings.Repeat("x", 30)+"end"), 0)
	start := h.draw(20, 2)

	h.press("right", "right")
	assertEqual(t, "panned", h.draw(20, 2) != start, true)
	h.press("left")
	h.SetItems(disks("disk."+strings.Repeat("x", 30)+"end"), 0)
	assertEqual(t, "panned after new items", h.draw(20, 2) != start, true)

	h.ResetScroll()
	assertEqual(t, "window", h.draw(20, 2), start)
}

func TestRows_GivenThousandsOfPinnedItems_ShouldShowAndMarkThemAll(t *testing.T) {
	items := numbered(5000)
	h := newHost(items, 0)
	pins := make([]string, len(items))
	for i, item := range items {
		pins[i] = item.name
	}
	h.pin(pins...)
	h.press("ctrl+p")

	assertEqual(t, "shown", len(h.Shown()), len(items))
	unpinned := func(row string) bool { return !strings.HasPrefix(row, "[*] ") }
	assertEqual(t, "has a row without a mark", slices.ContainsFunc(h.Rows(), unpinned), false)
}

func values(pathsAndValues ...string) []sdk.ResourceValue {
	var list []sdk.ResourceValue
	for i := 0; i < len(pathsAndValues); i += 2 {
		list = append(list, sdk.ResourceValue{Path: pathsAndValues[i], Folded: pathsAndValues[i+1]})
	}
	return list
}

func TestBrowser_GivenAValueMatch_ShouldListItAfterTheAddressMatches(t *testing.T) {
	for _, tt := range []struct {
		name, filter string
		tree         bool
		want         string
	}{
		{name: "flat", filter: "web", want: "aws_instance.web aws_instance.w_e_b aws_db.x aws_db.y"},
		{name: "tree keeps its order", filter: "web", tree: true, want: "aws_db.x aws_db.y aws_instance.w_e_b aws_instance.web"},
		{name: "upper case", filter: "WEB-1", want: "aws_db.x"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := newHost(disks("aws_db.x", "aws_instance.w_e_b", "aws_db.y", "aws_instance.web", "aws_db.z"), 0)
			h.values = map[string][]sdk.ResourceValue{
				"aws_db.x":           values("id", "web-1", "tags.env", "web-1"),
				"aws_instance.w_e_b": values("id", "web-2"),
				"aws_db.y":           values("arn", "db", "id", "my-web"),
				"aws_db.z":           values("id", "w-e-b"),
			}
			if tt.tree {
				h.press("ctrl+t")
			}

			h.SetFilter(tt.filter)

			assertEqual(t, "shown", h.shown(), tt.want)
			assertEqual(t, "path of a value match", h.MatchedPath(disk{name: "aws_db.x"}), "id")
			assertEqual(t, "path of an address match", h.MatchedPath(disk{name: "aws_instance.w_e_b"}), "")
			_, scored := h.Score("aws_db.x")
			assertEqual(t, "value match has a score", scored, false)
		})
	}
}

// visit moves the cursor over every row and returns the names of the selected items.
func (h *host) visit() string {
	var names []string
	h.press("g")
	for range h.Rows() {
		if item, ok := h.Selected(); ok {
			names = append(names, item.name)
		}
		h.press("down")
	}
	return strings.Join(names, " ")
}

func TestBrowser_GivenATree_WhenFiltered_ShouldKeepTheOrderOfItsRows(t *testing.T) {
	h := newHost(disks("module.b.aws_vpc.web", "aws_instance.web", "aws_instance.w_e_b", "module.a.aws_vpc.x", "aws_db.y", "module.a.aws_db.w_e_b", "aws_db.z"), 0)
	h.values = map[string][]sdk.ResourceValue{"aws_db.y": values("id", "my-web"), "module.a.aws_vpc.x": values("id", "web-1")}
	h.press("ctrl+t")
	assertEqual(t, "shown in the collapsed tree", h.shown(),
		"module.a.aws_db.w_e_b module.a.aws_vpc.x module.b.aws_vpc.web aws_db.y aws_db.z aws_instance.w_e_b aws_instance.web")
	h.press("]")
	rows := h.Rows()
	assertEqual(t, "selected without a filter", h.visit(), h.shown())

	h.SetFilter("web")

	assertEqual(t, "shown", h.shown(), "module.a.aws_db.w_e_b module.a.aws_vpc.x module.b.aws_vpc.web aws_db.y aws_instance.w_e_b aws_instance.web")
	assertEqual(t, "selected", h.visit(), h.shown())
	unmatched := func(row string) bool { return strings.Contains(row, "aws_db.z") }
	assertEqual(t, "rows", strings.Join(h.Rows(), "\n"), strings.Join(slices.DeleteFunc(rows, unmatched), "\n"))

	h.SetFilter("")
	h.press("ctrl+t")
	assertEqual(t, "shown in the flat list again", h.shown(),
		"module.b.aws_vpc.web aws_instance.web aws_instance.w_e_b module.a.aws_vpc.x aws_db.y module.a.aws_db.w_e_b aws_db.z")
}

// Terraform can keep an old object next to the current one, so an address is not unique.
func TestBrowser_GivenTwoItemsAtOneAddress_ShouldKeepTheirMatchesApart(t *testing.T) {
	first, second := disk{name: "disk.a", size: "1G"}, disk{name: "disk.a", size: "2G"}
	for _, tree := range []bool{false, true} {
		for _, items := range [][]disk{{first, second}, {second, first}} {
			t.Run(fmt.Sprintf("tree=%t/%s first", tree, items[0].size), func(t *testing.T) {
				h := newHost(items, 0)
				h.Values = func(d disk) []sdk.ResourceValue {
					if d == first {
						return values("id", "vol-1", "tag", "both")
					}
					return values("id", "vol-2", "name", "both")
				}
				if tree {
					h.press("ctrl+t")
				}

				h.SetFilter("vol-2")
				assertEqual(t, "shown", len(h.Shown()), 1)
				selected, _ := h.Selected()
				assertEqual(t, "selected", selected, second)
				assertEqual(t, "path of the match", h.MatchedPath(second), "id")
				assertEqual(t, "path of the other", h.MatchedPath(first), "")

				h.SetFilter("both")
				assertEqual(t, "shown for both", len(h.Shown()), 2)
				assertEqual(t, "path in the first", h.MatchedPath(first), "tag")
				assertEqual(t, "path in the second", h.MatchedPath(second), "name")
			})
		}
	}
}

func TestBrowser_GivenTwoCharacters_ShouldMatchNoValue(t *testing.T) {
	h := newHost(disks("disk.a"), 0)
	h.values = map[string][]sdk.ResourceValue{"disk.a": values("id", "xyz-éé")}
	for _, tt := range []struct{ filter, shown, path string }{
		{"xy", "", ""}, {"éé", "", ""}, {"xyz", "disk.a", "id"}, {"xy", "", ""}, {"", "disk.a", ""},
	} {
		h.SetFilter(tt.filter)
		assertEqual(t, tt.filter+": shown", h.shown(), tt.shown)
		assertEqual(t, tt.filter+": path", h.MatchedPath(disk{name: "disk.a"}), tt.path)
	}
}

func TestBrowser_GivenAFilterThePluginMatches_ShouldMatchNoValue(t *testing.T) {
	h := newHost(disks("disk.a"), 0)
	h.values = map[string][]sdk.ResourceValue{"disk.a": values("id", "+100g")}
	h.SetFilter("+100g")
	assertEqual(t, "shown", h.shown(), "")
}

func TestBrowser_GivenPinnedOnlyView_ShouldMatchValuesOfPinnedItemsOnly(t *testing.T) {
	h := newHost(disks("disk.a", "disk.b"), 0)
	h.values = map[string][]sdk.ResourceValue{"disk.a": values("id", "prod-1"), "disk.b": values("id", "prod-2")}
	h.pin("disk.b")
	h.press("ctrl+p")
	h.SetFilter("prod")
	assertEqual(t, "shown", h.shown(), "disk.b")
	assertEqual(t, "path", h.MatchedPath(disk{name: "disk.b"}), "id")
}

func BenchmarkBrowser_FilterByValue(b *testing.B) {
	items := make([]disk, 5000)
	byName := make(map[string][]sdk.ResourceValue, len(items))
	for i := range items {
		items[i].name = fmt.Sprintf("module.app%d.aws_iam_role.role%d", i%50, i)
		for j := range 50 {
			byName[items[i].name] = append(byName[items[i].name], sdk.ResourceValue{
				Path: fmt.Sprintf("attribute_%02d", j), Folded: fmt.Sprintf("arn:aws:iam::123456789012:role/service-%d-%d", i, j),
			})
		}
	}
	h := newHost(items, 0)
	h.values = byName
	for b.Loop() {
		h.SetFilter("arn:aws:iam::123456789012:role/service-4999-49")
	}
	if got, want := h.shown(), "module.app49.aws_iam_role.role4999"; got != want {
		b.Fatalf("shown = %q, want %q", got, want)
	}
}

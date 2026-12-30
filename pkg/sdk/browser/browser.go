// Package browser holds the list and the detail view of a plugin that shows
// terraform resources. The plugin supplies the items and draws their rows.
package browser

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/frames"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui"
	"github.com/lmarqs/terraform-ui/pkg/sdk/ui/tree"
)

// Options is what a plugin supplies to its Browser.
type Options[T any] struct {
	Plugin   *sdk.PluginBase                   // its log; its ID prefixes the log messages
	Pins     sdk.PinSet                        // the plugin calls PinsChanged after each change of them
	Stack    *sdk.Stack                        // where the filter and the plugin's palette open
	Address  func(T) string                    // the resource address of an item
	Row      func(item T, label string) string // an item after its pin marker; label is its address, or the last part of it in the tree
	Inspect  func() tea.Cmd                    // runs on Enter, except on a module row
	Match    func(filter string) func(T) bool  // optional: a non-nil result replaces the fuzzy match for that filter text
	Values   func(T) []sdk.ResourceValue       // optional: what a filter also searches, besides the address
	Withheld func() sdk.HintSet                // the hints of keys that do nothing now; nil without any
}

// Browser is a list of resources with a filter, a tree mode and a pinned-only view.
type Browser[T any] struct {
	Options[T]
	items       []T
	extra       int
	shown       []T
	filter      string
	scores      map[string]int
	pinnedOnly  bool
	treeMode    bool
	tree        *tree.Tree
	extraCursor int // the extra stop under the cursor, from 1; 0 while it is on a row of the tree
	panel       *ui.ContentPanel
	offset      int        // the top row, as RenderWindow returned it
	blocks      []ui.Block // the rows of each cursor stop, as last drawn
}

type entry[T any] struct {
	item    T
	address string
}

func (e entry[T]) Address() string { return e.address }

// New creates a browser without items.
func New[T any](opts Options[T]) *Browser[T] {
	panel := ui.NewContentPanel()
	panel.SelectedStyle = func(s string, w int) string {
		return sdk.StyleSelected.Width(w).Render(s)
	}
	return &Browser[T]{Options: opts, panel: panel, tree: tree.New(nil)}
}

// SetItems replaces the items under the current filter. extra counts the cursor stops
// after them, which the caller draws.
func (b *Browser[T]) SetItems(items []T, extra int) {
	b.items, b.extra = items, extra
	b.SetFilter(b.filter)
}

// Clear drops the items. A filter the user is typing in keeps its text; a closed one goes.
func (b *Browser[T]) Clear() {
	if !b.Filtering() {
		b.filter = ""
	}
	b.items, b.extra = nil, 0
	b.rebuild()
}

// ResetScroll undoes the horizontal pan and the scroll inside a tall row.
func (b *Browser[T]) ResetScroll() { b.panel.ResetScroll() }

// SetFilter filters the items and puts the cursor back on the first stop.
func (b *Browser[T]) SetFilter(filter string) {
	b.filter = filter
	b.rebuild()
	b.Plugin.Log.Debug(b.Plugin.ID()+".filter", "results", len(b.shown))
}

// Filter returns the filter text.
func (b *Browser[T]) Filter() string { return b.filter }

// Filtering reports whether the filter takes the keys.
func (b *Browser[T]) Filtering() bool {
	_, ok := b.Stack.Peek().(*frames.FilterFrame)
	return ok
}

// Shown returns the items that the filter and the pinned-only view leave. A fuzzy match
// puts the best one first and the items that match only by a value last. In tree mode the
// order is always that of the rows, with the items of a collapsed module in its place.
func (b *Browser[T]) Shown() []T { return b.shown }

// Score returns how well the address matches a fuzzy filter.
func (b *Browser[T]) Score(address string) (int, bool) {
	score, ok := b.scores[address]
	return score, ok
}

// MatchedPath returns the path of the first value of item that matches the filter, or ""
// when its address matches. It asks the item, because two can share an address.
func (b *Browser[T]) MatchedPath(item T) string {
	if _, scored := b.scores[b.Address(item)]; scored || b.scores == nil {
		return ""
	}
	return b.matchValue(item)
}

// TreeMode reports whether the rows are grouped by module.
func (b *Browser[T]) TreeMode() bool { return b.treeMode }

// LeavePinnedOnly ends the pinned-only view. It does not filter again: SetItems, Clear or
// Reveal follows.
func (b *Browser[T]) LeavePinnedOnly() { b.pinnedOnly = false }

// PinsChanged updates the pinned-only view and the palette of the pinned resources, which
// both end with the last pin. Any other view reads the pins when it draws.
func (b *Browser[T]) PinsChanged() {
	if _, open := b.Stack.Peek().(*frames.ActionFrame); open && !b.Pins.Pinned().HasAny() {
		b.Stack.Pop()
	}
	if b.pinnedOnly {
		b.setPinnedOnly(b.Pins.Pinned().HasAny())
	}
}

func (b *Browser[T]) setPinnedOnly(on bool) {
	b.pinnedOnly = on
	b.SetFilter(b.filter)
}

// Reveal gives every item, or every pinned one in the pinned-only view, its own row: it
// drops the filter and expands the tree. A filter the user is typing in stays.
func (b *Browser[T]) Reveal() {
	if !b.Filtering() {
		b.filter = ""
	}
	b.SetFilter(b.filter)
	if b.treeMode {
		b.tree.ExpandAll()
	}
}

// ShowsAll reports whether every address has a row of its own.
func (b *Browser[T]) ShowsAll(addresses []string) bool { return b.tree.ShowsAll(addresses) }

// Selected returns the item under the cursor. A module row and an extra stop have none.
func (b *Browser[T]) Selected() (item T, ok bool) {
	if node := b.CursorNode(); node != nil && node.Kind == tree.KindLeaf {
		return node.Item.(entry[T]).item, true
	}
	return item, false
}

// CursorNode returns the row under the cursor, or nil on an extra stop and in an empty list.
func (b *Browser[T]) CursorNode() *tree.Node {
	if b.extraCursor > 0 {
		return nil
	}
	return b.tree.CursorNode()
}

// Position returns the cursor's place, from 0, among the count rows and extra stops.
func (b *Browser[T]) Position() (pos, count int) {
	pos, count = b.tree.Cursor(), b.tree.VisibleCount()+b.extra
	if b.extraCursor > 0 {
		pos = b.tree.VisibleCount() + b.extraCursor - 1
	}
	return pos, count
}

// moveTo puts the cursor on the stop at pos. While it is on an extra one, the tree's
// cursor rests on the last row.
func (b *Browser[T]) moveTo(pos int) {
	b.tree.MoveTo(pos)
	b.extraCursor = min(b.extra, max(0, pos-b.tree.VisibleCount()+1))
}

func (b *Browser[T]) rebuild() {
	b.shown, b.scores = b.match()
	items := make([]tree.Item, len(b.shown))
	for i, item := range b.shown {
		items[i] = entry[T]{item, b.Address(item)}
	}
	if b.treeMode {
		b.tree = tree.New(items)
		b.shown = make([]T, len(items)) // match may have returned the caller's own slice
		for i, item := range b.tree.Items() {
			b.shown[i] = item.(entry[T]).item
		}
	} else {
		whole := func(address string) []string { return []string{address} }
		b.tree = tree.New(items, tree.WithSplitFunc(whole), tree.WithPreserveOrder())
	}
	b.moveTo(0)
	b.offset = 0
	b.panel.ResetItemScroll()
	if b.treeMode && b.filter != "" {
		b.tree.ExpandAll()
	}
}

func (b *Browser[T]) match() (shown []T, scores map[string]int) {
	source := b.items
	if b.pinnedOnly {
		pinned := b.Pins.Pinned().Lookup()
		source = keep(source, func(item T) bool { return pinned(b.Address(item)) })
	}
	if b.filter == "" {
		return source, nil
	}
	if b.Match != nil {
		if matches := b.Match(b.filter); matches != nil {
			return keep(source, matches), nil
		}
	}
	fuzzy := ui.NewFuzzyFilter(b.Address)
	fuzzy.SetItems(source)
	fuzzy.SetQuery(b.filter)
	matched := fuzzy.OriginalOrder()
	scores = make(map[string]int, len(matched))
	for i, item := range matched {
		scores[b.Address(item)] = fuzzy.ScoreAt(i)
	}
	byAddressOrValue, byValue := b.addValueMatches(source, scores)
	if b.treeMode {
		return byAddressOrValue, scores
	}
	return append(fuzzy.Results(), byValue...), scores
}

// addValueMatches returns, in the order of source, the items whose address has a score
// together with those that match only by a value, and the latter alone.
func (b *Browser[T]) addValueMatches(source []T, scores map[string]int) (all, byValue []T) {
	for _, item := range source {
		if _, scored := scores[b.Address(item)]; !scored {
			if b.matchValue(item) == "" {
				continue
			}
			byValue = append(byValue, item)
		}
		all = append(all, item)
	}
	return all, byValue
}

// minValueFilter is the shortest filter that searches values: a shorter one matches most.
const minValueFilter = 3

// matchValue returns the path of the first value of item that holds the filter text, or "".
func (b *Browser[T]) matchValue(item T) string {
	if b.Values == nil || utf8.RuneCountInString(b.filter) < minValueFilter {
		return ""
	}
	folded := strings.ToLower(b.filter)
	for _, value := range b.Values(item) {
		if strings.Contains(value.Folded, folded) {
			return value.Path
		}
	}
	return ""
}

func keep[T any](items []T, wanted func(T) bool) []T {
	var kept []T
	for _, item := range items {
		if wanted(item) {
			kept = append(kept, item)
		}
	}
	return kept
}

// HandleKey handles the keys of a loaded list and reports whether msg was one of them.
func (b *Browser[T]) HandleKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	if b.handleViewKey(msg) {
		return nil, true
	}
	if move := ui.MoveFor(msg); move != ui.MoveNone {
		pos, count := b.Position()
		b.moveTo(b.panel.Move(move, pos, count, b.blocks))
		return nil, true
	}
	switch msg.String() {
	case "enter", "i":
		return b.enter(), true
	case " ":
		return b.togglePin(), true
	case "ctrl+t":
		b.toggleTree()
	case "ctrl+u":
		return b.clearPins(), true
	case "/":
		b.openFilter()
	default:
		return nil, false
	}
	return nil, true
}

func (b *Browser[T]) handleViewKey(msg tea.KeyMsg) bool {
	switch msg.String() {
	case "]":
		if b.treeMode {
			b.tree.ExpandAll()
		}
	case "[":
		if b.treeMode {
			b.tree.CollapseAll()
		}
	case "ctrl+w", "right", "left":
		b.panel.HandleKey(msg)
	case "ctrl+p":
		// Without a pin the pinned-only view would hide every row.
		if b.Pins.Pinned().HasAny() {
			b.setPinnedOnly(!b.pinnedOnly)
		}
	default:
		return false
	}
	return true
}

func (b *Browser[T]) openFilter() {
	b.filter = ""
	b.rebuild()
	b.Stack.Push(frames.NewFilterFrame(frames.FilterOpts{
		OnFilter:   b.SetFilter,
		OnSelect:   b.enter,
		OnNavigate: b.step,
		OnPin:      b.togglePin,
		OnToggle:   b.toggleTree,
		OnKey:      b.handleViewKey,
		Hints: func() []sdk.KeyHint {
			return b.hints(b.rowHints() | b.pinnedOnlyHint() | sdk.HintSetBack)
		},
	}))
}

// step moves the open filter's cursor by one stop, past the rest of a tall row.
func (b *Browser[T]) step(dir int) {
	move := ui.MoveUp
	if dir > 0 {
		move = ui.MoveDown
	}
	pos, count := b.Position()
	b.moveTo(move.Apply(pos, count, 1))
}

func (b *Browser[T]) enter() tea.Cmd {
	if node := b.CursorNode(); node != nil && node.Kind == tree.KindBranch {
		b.tree.Toggle()
		return nil
	}
	return b.Inspect()
}

func (b *Browser[T]) toggleTree() {
	b.treeMode = !b.treeMode
	b.SetFilter(b.filter)
}

func (b *Browser[T]) togglePin() tea.Cmd {
	node := b.CursorNode()
	if node == nil {
		return nil
	}
	return togglePins(b.Plugin, b.Pins, b.tree.PinAddresses(node)...)
}

func togglePins(plugin *sdk.PluginBase, pins sdk.PinSet, addresses ...string) tea.Cmd {
	plugin.Log.Debug(plugin.ID()+".pin.toggle.request", "addresses", addresses)
	return pins.Toggle(addresses...)
}

func (b *Browser[T]) clearPins() tea.Cmd {
	b.Plugin.Log.Debug(b.Plugin.ID() + ".pin.clear-all.request")
	return b.Pins.Clear()
}

// Actions returns the actions of a loaded list: those the plugin offers, and the batch,
// which acts on the pins and so needs no row. An open filter has none: it takes their
// keys as text.
func (b *Browser[T]) Actions(offered ...ui.ActionChip) []ui.ActionChip {
	if b.Filtering() {
		return nil
	}
	if b.Pins.Pinned().HasAny() {
		offered = append(offered, ui.ActionChip{Key: "!", Label: "batch"})
	}
	return offered
}

// Hints returns the hints of a loaded list.
func (b *Browser[T]) Hints() []sdk.KeyHint {
	set := b.rowHints() | sdk.HintSetRefresh | sdk.HintSetQuit
	if len(b.items) > 0 {
		set |= sdk.HintSetFilter | sdk.HintSetTree
	}
	if b.Pins.Pinned().HasAny() {
		set |= sdk.HintSetClearPins
	}
	if pinnedOnly := b.pinnedOnlyHint(); pinnedOnly != 0 {
		// The two together do not fit an 80-column bar, and a user with a pin knows Space.
		set = set&^sdk.HintSetPin | pinnedOnly
	}
	return b.hints(set)
}

func (b *Browser[T]) hints(set sdk.HintSet) []sdk.KeyHint {
	if b.Withheld != nil {
		set &^= b.Withheld()
	}
	return set.Hints(sdk.HintSetOpts{TreeMode: b.treeMode, PinnedFilter: b.pinnedOnly})
}

func (b *Browser[T]) pinnedOnlyHint() sdk.HintSet {
	if len(b.items) == 0 || !b.Pins.Pinned().HasAny() {
		return 0
	}
	return sdk.HintSetPinnedFilter
}

func (b *Browser[T]) rowHints() sdk.HintSet {
	if b.CursorNode() == nil {
		return 0
	}
	set := sdk.HintSetInspect | sdk.HintSetPin
	isModule := func(n *tree.Node) bool { return n.Kind == tree.KindBranch }
	if b.treeMode && slices.ContainsFunc(b.tree.Nodes(), isModule) {
		set |= sdk.HintSetCollapse | sdk.HintSetExpand
	}
	return set
}

// OpenFilterLine draws the filter's input and a blank line while it takes the keys, else "".
func (b *Browser[T]) OpenFilterLine(width int) string {
	if !b.Filtering() {
		return ""
	}
	return ui.FitLine(sdk.StyleKey.Render("/ "), b.filter, "█"+b.pinnedMark(), width) + "\n\n"
}

// FilterLine draws what narrows the list and a blank line, or "" when nothing does.
func (b *Browser[T]) FilterLine(width int) string {
	if b.Filtering() || b.filter == "" && !b.pinnedOnly {
		return b.OpenFilterLine(width)
	}
	before := ""
	if b.filter != "" {
		before = sdk.StyleKey.Render("ᗊ: ")
	}
	return strings.TrimPrefix(ui.FitLine(before, b.filter, b.pinnedMark(), width), " ") + "\n\n"
}

func (b *Browser[T]) pinnedMark() string {
	if !b.pinnedOnly {
		return ""
	}
	return " " + sdk.StyleSuccess.Render("[pinned]")
}

// Rows draws a row for every item and module on view. The caller may append its own
// before Window.
func (b *Browser[T]) Rows() []string {
	marks, pinned := pinMarks(), b.Pins.Pinned().Lookup()
	if !b.treeMode {
		rows := make([]string, len(b.shown))
		for i, item := range b.shown {
			address, mark := b.Address(item), marks.None
			if pinned(address) {
				mark = marks.Full
			}
			rows[i] = mark + b.Row(item, address)
		}
		return rows
	}
	return b.tree.RenderRows(tree.RenderOpts{
		RenderLeaf: func(node *tree.Node, _ bool) string {
			return b.Row(node.Item.(entry[T]).item, node.Label)
		},
		RenderBranch: func(node *tree.Node, _ bool) string {
			indicator := "▶"
			if node.Expanded {
				indicator = "▼"
			}
			count := sdk.StyleFaint.Render(fmt.Sprintf(" (%d)", node.Count))
			return indicator + " " + sdk.StyleKey.Render(node.Label) + count
		},
		PinIndicators: marks,
		Pinned:        pinned,
	})
}

func pinMarks() *tree.PinIndicators {
	return &tree.PinIndicators{
		None:    "[ ] ",
		Full:    sdk.StyleSuccess.Render("[*] "),
		Partial: sdk.StyleUpdate.Render("[-] "),
	}
}

// Window draws the rows around the cursor. blocks holds the rows of each cursor stop, or
// is nil when each takes one.
func (b *Browser[T]) Window(rows []string, blocks []ui.Block, width, height int) string {
	b.blocks = blocks
	pos, _ := b.Position()
	cursor := ui.Block{Start: pos, End: pos + 1}
	if pos < len(blocks) {
		cursor = blocks[pos]
		// RenderWindow scrolls only to the cursor's row: bring back what is above it, the
		// rest of its block or, for the first stop, the top of the list.
		b.offset = min(b.offset, cursor.Start)
		if pos == 0 {
			b.offset = 0
		}
	}
	content, offset := b.panel.RenderWindow(ui.RenderWindowParams{
		Rows:         rows,
		Width:        width,
		Height:       height,
		Cursor:       cursor.End - 1,
		ScrollOffset: b.offset,
	})
	b.offset = offset
	return content
}

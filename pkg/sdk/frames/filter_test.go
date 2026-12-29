package frames

import (
	"fmt"
	"slices"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func keyMsg(key string) tea.Msg {
	if len(key) == 1 {
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	}
	switch key {
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEscape}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "backspace":
		return tea.KeyMsg{Type: tea.KeyBackspace}
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "pgup":
		return tea.KeyMsg{Type: tea.KeyPgUp}
	case "pgdown":
		return tea.KeyMsg{Type: tea.KeyPgDown}
	case "home":
		return tea.KeyMsg{Type: tea.KeyHome}
	case "end":
		return tea.KeyMsg{Type: tea.KeyEnd}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
}

func TestFilterFrame_AppendsPrintableKeys(t *testing.T) {
	var lastFilter string
	f := NewFilterFrame(FilterOpts{
		OnFilter: func(q string) { lastFilter = q },
	})

	tests := []struct {
		key      string
		expected string
	}{
		{"a", "a"},
		{"u", "au"},
		{"r", "aur"},
		{"o", "auro"},
		{"r", "auror"},
		{"a", "aurora"},
	}

	for _, tt := range tests {
		result, _ := f.Update(keyMsg(tt.key))
		if result == nil {
			t.Fatalf("frame should not pop on key %q", tt.key)
		}
		if f.Query != tt.expected {
			t.Fatalf("after %q: expected query %q, got %q", tt.key, tt.expected, f.Query)
		}
		if lastFilter != tt.expected {
			t.Fatalf("OnFilter not called with %q", tt.expected)
		}
	}
}

func TestFilterFrame_KeybindingKeysAreTextInput(t *testing.T) {
	var lastFilter string
	f := NewFilterFrame(FilterOpts{
		OnFilter: func(q string) { lastFilter = q },
	})

	// These are keybindings in normal mode but should be text in filter mode
	keybindingKeys := []string{"i", "d", "e", "r", "s", "q", "w", "u", "g", "G"}
	for _, key := range keybindingKeys {
		result, _ := f.Update(keyMsg(key))
		if result == nil {
			t.Fatalf("key %q should be text input, not cause pop", key)
		}
	}

	expected := "idersqwugG"
	if f.Query != expected {
		t.Fatalf("expected query %q, got %q", expected, f.Query)
	}
	if lastFilter != expected {
		t.Fatalf("OnFilter should track all keys, got %q", lastFilter)
	}
}

func TestFilterFrame_EscPops(t *testing.T) {
	f := NewFilterFrame(FilterOpts{})
	f.Query = "test"

	result, _ := f.Update(keyMsg("esc"))
	if result != nil {
		t.Fatal("esc should pop the filter frame (return nil)")
	}
}

func TestFilterFrame_EnterCallsOnSelect(t *testing.T) {
	called := false
	f := NewFilterFrame(FilterOpts{
		OnSelect: func() tea.Cmd {
			called = true
			return nil
		},
	})

	result, _ := f.Update(keyMsg("enter"))
	if result != sdk.Frame(f) {
		t.Fatal("enter should not pop the frame")
	}
	if !called {
		t.Fatal("enter should call OnSelect")
	}
}

func TestFilterFrame_Backspace(t *testing.T) {
	var lastFilter string
	f := NewFilterFrame(FilterOpts{
		OnFilter: func(q string) { lastFilter = q },
	})
	f.Query = "abc"

	result, _ := f.Update(keyMsg("backspace"))
	if result == nil {
		t.Fatal("backspace should not pop")
	}
	if f.Query != "ab" {
		t.Fatalf("expected query %q, got %q", "ab", f.Query)
	}
	if lastFilter != "ab" {
		t.Fatal("OnFilter should be called on backspace")
	}
}

func TestFilterFrame_EveryDeleteKey_ShouldRemoveTheLastCharacter(t *testing.T) {
	for _, key := range []tea.KeyType{tea.KeyBackspace, tea.KeyCtrlH, tea.KeyDelete} {
		f := NewFilterFrame(FilterOpts{})
		f.Query = "a"

		result, _ := f.Update(tea.KeyMsg{Type: key})

		if result != sdk.Frame(f) || f.Query != "" {
			t.Errorf("%s: frame = %v, query = %q; want the frame and an empty query", key, result, f.Query)
		}
	}
}

func TestFilterFrame_BackspaceOnEmpty(t *testing.T) {
	f := NewFilterFrame(FilterOpts{})
	f.Query = ""

	result, _ := f.Update(keyMsg("backspace"))
	if result == nil {
		t.Fatal("backspace on empty should not pop")
	}
	if f.Query != "" {
		t.Fatal("query should stay empty")
	}
}

func TestFilterFrame_Navigation(t *testing.T) {
	navDir := 0
	f := NewFilterFrame(FilterOpts{
		OnNavigate: func(dir int) { navDir = dir },
	})

	if result, _ := f.Update(keyMsg("down")); navDir != 1 || result != sdk.Frame(f) {
		t.Fatalf("down should navigate +1 and keep the frame, got %d, %v", navDir, result)
	}

	if result, _ := f.Update(keyMsg("up")); navDir != -1 || result != sdk.Frame(f) {
		t.Fatalf("up should navigate -1 and keep the frame, got %d, %v", navDir, result)
	}
}

func TestFilterFrame_SpaceIsTextInput(t *testing.T) {
	var lastFilter string
	f := NewFilterFrame(FilterOpts{
		OnFilter: func(q string) { lastFilter = q },
	})
	f.Query = "foo"

	result, _ := f.Update(keyMsg(" "))
	if result == nil {
		t.Fatal("space should be text input, not pop")
	}
	if f.Query != "foo " {
		t.Fatalf("expected %q, got %q", "foo ", f.Query)
	}
	if lastFilter != "foo " {
		t.Fatal("OnFilter should be called with space")
	}
}

func TestFilterFrame_Hints(t *testing.T) {
	f := NewFilterFrame(FilterOpts{})
	hints := f.Hints()
	if len(hints) != 2 {
		t.Fatalf("expected 2 hints, got %d", len(hints))
	}
	found := map[string]bool{}
	for _, h := range hints {
		found[h.Key] = true
	}
	if !found["Esc"] || !found["Enter"] {
		t.Fatalf("expected Esc and Enter hints, got %v", hints)
	}
}

func TestFilterFrame_ID(t *testing.T) {
	f := NewFilterFrame(FilterOpts{})
	if f.ID() != "filter" {
		t.Fatalf("expected ID 'filter', got %q", f.ID())
	}
}

func TestFilterFrame_View(t *testing.T) {
	f := NewFilterFrame(FilterOpts{})
	f.Query = "test"
	view := f.View(80, 24)
	if view != "/ test█" {
		t.Fatalf("expected '/ test█', got %q", view)
	}
}

func TestFilterFrame_CtrlT_WithOnToggle(t *testing.T) {
	toggled := false
	f := NewFilterFrame(FilterOpts{
		OnToggle: func() { toggled = true },
	})

	result, cmd := f.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	if result == nil {
		t.Fatal("ctrl+t should not pop frame")
	}
	if cmd != nil {
		t.Fatal("ctrl+t should not produce cmd")
	}
	if !toggled {
		t.Fatal("ctrl+t should call onToggle")
	}
}

func TestFilterFrame_CtrlT_WithNilOnToggle(t *testing.T) {
	f := NewFilterFrame(FilterOpts{
		OnToggle: nil,
	})

	result, cmd := f.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	if result == nil {
		t.Fatal("ctrl+t with nil onToggle should not pop frame")
	}
	if cmd != nil {
		t.Fatal("ctrl+t with nil onToggle should not produce cmd")
	}
}

func TestFilterFrame_EnterWithNilOnSelect(t *testing.T) {
	f := NewFilterFrame(FilterOpts{
		OnSelect: nil,
	})

	result, cmd := f.Update(keyMsg("enter"))
	if result == nil {
		t.Fatal("enter with nil OnSelect should not pop frame")
	}
	if cmd != nil {
		t.Fatal("enter with nil OnSelect should not produce cmd")
	}
}

func TestFilterFrame_NavigationWithNilOnNavigate(t *testing.T) {
	f := NewFilterFrame(FilterOpts{
		OnNavigate: nil,
	})

	result, cmd := f.Update(keyMsg("down"))
	if result == nil {
		t.Fatal("down with nil onNavigate should not pop")
	}
	if cmd != nil {
		t.Fatal("down with nil onNavigate should not produce cmd")
	}

	result, cmd = f.Update(keyMsg("up"))
	if result == nil {
		t.Fatal("up with nil onNavigate should not pop")
	}
	if cmd != nil {
		t.Fatal("up with nil onNavigate should not produce cmd")
	}
}

func TestFilterFrame_SpaceWithOnPin(t *testing.T) {
	pinCalled := false
	f := NewFilterFrame(FilterOpts{
		OnPin: func() tea.Cmd {
			pinCalled = true
			return func() tea.Msg { return "pinned" }
		},
	})

	result, cmd := f.Update(keyMsg(" "))
	if cmd == nil || cmd() != "pinned" {
		t.Fatal("space should return the command of OnPin")
	}
	if result == nil {
		t.Fatal("space with OnPin should not pop frame")
	}
	if !pinCalled {
		t.Fatal("space should call OnPin when set")
	}
	if f.Query != "" {
		t.Fatal("space with OnPin should not add to query")
	}
}

func TestFilterFrame_TypeWithNilOnFilter(t *testing.T) {
	f := NewFilterFrame(FilterOpts{
		OnFilter: nil,
	})

	result, _ := f.Update(keyMsg("a"))
	if result == nil {
		t.Fatal("typing with nil onFilter should not pop")
	}
	if f.Query != "a" {
		t.Fatalf("expected query 'a', got %q", f.Query)
	}
}

func TestFilterFrame_BackspaceWithNilOnFilter(t *testing.T) {
	f := NewFilterFrame(FilterOpts{
		OnFilter: nil,
	})
	f.Query = "abc"

	result, _ := f.Update(keyMsg("backspace"))
	if result == nil {
		t.Fatal("backspace with nil onFilter should not pop")
	}
	if f.Query != "ab" {
		t.Fatalf("expected query 'ab', got %q", f.Query)
	}
}

func TestFilterFrame_SpaceWithNilOnFilter(t *testing.T) {
	f := NewFilterFrame(FilterOpts{
		OnFilter: nil,
	})
	f.Query = "foo"

	result, _ := f.Update(keyMsg(" "))
	if result == nil {
		t.Fatal("space with nil onFilter should not pop")
	}
	if f.Query != "foo " {
		t.Fatalf("expected 'foo ', got %q", f.Query)
	}
}

func TestFilterFrame_NonKeyMsgIgnored(t *testing.T) {
	f := NewFilterFrame(FilterOpts{})

	result, cmd := f.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if result != f {
		t.Fatal("non-key msg should return same frame")
	}
	if cmd != nil {
		t.Fatal("non-key msg should not produce cmd")
	}
}

func TestFilterFrame_NonFilterCharsIgnored(t *testing.T) {
	f := NewFilterFrame(FilterOpts{})

	// Tab produces a multi-char string representation, so it won't be a single char
	result, _ := f.Update(tea.KeyMsg{Type: tea.KeyTab})
	if result == nil {
		t.Fatal("tab should not pop frame")
	}
	if f.Query != "" {
		t.Fatalf("tab should not add to query, got %q", f.Query)
	}
}

// Verify FilterFrame satisfies the Frame interface at compile time.
var _ sdk.Frame = (*FilterFrame)(nil)

func TestFilterFrame_ActionSymbolCharsAreTextInput(t *testing.T) {
	f := NewFilterFrame(FilterOpts{})

	for _, key := range []string{"-", "/", "+", "~"} {
		f.Update(keyMsg(key))
	}

	if f.Query != "-/+~" {
		t.Fatalf("expected query %q, got %q", "-/+~", f.Query)
	}
}

func TestFilterFrame_NonFilterCharsAreIgnored(t *testing.T) {
	f := NewFilterFrame(FilterOpts{})

	for _, key := range []string{"!", "#", "$", "%", "^", "&", "*", "(", ")", "=", ";", "'", ",", "<", ">", "?", "\\", "|", "{", "}", "`", "\""} {
		f.Update(keyMsg(key))
	}

	if f.Query != "" {
		t.Fatalf("expected an empty query, got %q", f.Query)
	}
}

func TestFilterFrame_TextEvents(t *testing.T) {
	tests := []struct {
		name      string
		msg       tea.KeyMsg
		wantQuery string
		wantCalls int
	}{
		{"pasted address", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("aws_instance.web-3"), Paste: true}, "fooaws_instance.web-3", 1},
		{"pasted action symbols", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("-/+"), Paste: true}, "foo-/+", 1},
		{"grouped runes in one event", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("-/+")}, "foo-/+", 1},
		{"disallowed runes are dropped", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a.b[0] c"), Paste: true}, "fooa.b0c", 1},
		{"only disallowed runes leave the query alone", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("[]!"), Paste: true}, "foo", 0},
		{"a pasted space is not the pin shortcut", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(" "), Paste: true}, "foo", 0},
		{"alt-modified runes are not text", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("ab"), Alt: true}, "foo", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls, pins := 0, 0
			var last string
			f := NewFilterFrame(FilterOpts{
				OnFilter: func(q string) { calls++; last = q },
				OnPin:    func() tea.Cmd { pins++; return nil },
			})
			f.Query = "foo"

			result, _ := f.Update(tt.msg)
			if result == nil {
				t.Fatal("text should not pop the frame")
			}
			if f.Query != tt.wantQuery {
				t.Fatalf("query = %q, want %q", f.Query, tt.wantQuery)
			}
			if calls != tt.wantCalls || (calls > 0 && last != tt.wantQuery) {
				t.Fatalf("OnFilter called %d times, last %q; want %d times, last %q", calls, last, tt.wantCalls, tt.wantQuery)
			}
			if pins != 0 {
				t.Fatalf("pasted text must not call OnPin, called %d times", pins)
			}
		})
	}
}

func TestFilterFrame_TextEqualToAShortcutNameIsText(t *testing.T) {
	for _, text := range []string{"enter", "esc", "up", "down", "backspace", "ctrl+t"} {
		t.Run(text, func(t *testing.T) {
			selected, toggled, navigated := false, false, false
			f := NewFilterFrame(FilterOpts{
				OnSelect:   func() tea.Cmd { selected = true; return nil },
				OnToggle:   func() { toggled = true },
				OnNavigate: func(int) { navigated = true },
			})

			result, _ := f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text), Paste: true})
			if result == nil {
				t.Fatalf("pasting %q popped the frame", text)
			}
			if selected || toggled || navigated {
				t.Fatalf("pasting %q ran a shortcut: select=%v toggle=%v navigate=%v", text, selected, toggled, navigated)
			}
			if f.Query != text {
				t.Fatalf("query = %q, want %q", f.Query, text)
			}
		})
	}
}

func TestFilterFrame_GivenOnKey_ShouldOfferItTheKeyBeforeItsOwn(t *testing.T) {
	tests := []struct {
		name        string
		handled     bool
		wantToggled bool
	}{
		{"handled key is not handled again", true, false},
		{"unhandled key reaches the frame", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			toggled := false
			f := NewFilterFrame(FilterOpts{
				OnKey:    func(msg tea.KeyMsg) bool { got = append(got, msg.String()); return tt.handled },
				OnToggle: func() { toggled = true },
			})

			result, cmd := f.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
			if result != sdk.Frame(f) || cmd != nil {
				t.Fatalf("Update = (%v, %v), want the frame and no cmd", result, cmd != nil)
			}
			if len(got) != 1 || got[0] != "ctrl+t" {
				t.Fatalf("OnKey got %q, want [ctrl+t]", got)
			}
			if toggled != tt.wantToggled {
				t.Fatalf("toggled = %v, want %v", toggled, tt.wantToggled)
			}
		})
	}
}

func TestFilterFrame_GivenOnKey_WhenACharacterIsTyped_ShouldAppendItUnlessHandled(t *testing.T) {
	for handled, want := range map[bool]string{false: "a", true: ""} {
		t.Run(fmt.Sprintf("handled=%t", handled), func(t *testing.T) {
			var got []string
			f := NewFilterFrame(FilterOpts{
				OnKey: func(msg tea.KeyMsg) bool { got = append(got, msg.String()); return handled },
			})

			f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})

			if len(got) != 1 || got[0] != "a" {
				t.Errorf("OnKey got %q, want [a]", got)
			}
			if f.Query != want {
				t.Errorf("query = %q, want %q", f.Query, want)
			}
		})
	}
}

func TestFilterFrame_GivenOnKey_WhenTextArrives_ShouldAppendItWithoutCallingOnKey(t *testing.T) {
	tests := []struct {
		name string
		msg  tea.KeyMsg
	}{
		{"pasted text", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a]"), Paste: true}},
		{"several runes in one event", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a]")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			f := NewFilterFrame(FilterOpts{OnKey: func(tea.KeyMsg) bool { calls++; return true }})

			f.Update(tt.msg)

			if calls != 0 {
				t.Fatalf("OnKey called %d times for text, want 0", calls)
			}
			if f.Query != "a" {
				t.Fatalf("query = %q, want %q", f.Query, "a")
			}
		})
	}
}

func TestFilterFrame_GivenHintsOption_ShouldShowItsHints(t *testing.T) {
	tests := []struct {
		name  string
		hints func() []sdk.KeyHint
		want  []sdk.KeyHint
	}{
		{"unset keeps the frame's own", nil, (sdk.HintSetSelect | sdk.HintSetCancel).Hints()},
		{"set replaces them", func() []sdk.KeyHint { return []sdk.KeyHint{sdk.HintQuit} }, []sdk.KeyHint{sdk.HintQuit}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := NewFilterFrame(FilterOpts{Hints: tt.hints})

			if got := f.Hints(); !slices.Equal(got, tt.want) {
				t.Fatalf("Hints() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsTextInput(t *testing.T) {
	tests := []struct {
		name string
		msg  tea.KeyMsg
		want bool
	}{
		{"single typed rune", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")}, false},
		{"several runes in one event", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("ab")}, true},
		{"paste of one rune", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a"), Paste: true}, true},
		{"alt with several runes", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("ab"), Alt: true}, false},
		{"named key", tea.KeyMsg{Type: tea.KeyEnter}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsTextInput(tt.msg); got != tt.want {
				t.Fatalf("IsTextInput(%+v) = %v, want %v", tt.msg, got, tt.want)
			}
		})
	}
}

func TestFilterFrame_GivenAnARN_ShouldKeepEveryCharacter(t *testing.T) {
	for _, text := range []string{"arn:aws:iam::123456789012:role/app", "ops@example.com"} {
		t.Run(text, func(t *testing.T) {
			pasted, typed := NewFilterFrame(FilterOpts{}), NewFilterFrame(FilterOpts{})

			pasted.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text), Paste: true})
			for _, r := range text {
				typed.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
			}

			if pasted.Query != text || typed.Query != text {
				t.Errorf("pasted = %q, typed = %q, want %q", pasted.Query, typed.Query, text)
			}
		})
	}
}

func TestFilterFrame_GivenAccepts_ShouldTakeThoseCharactersOnly(t *testing.T) {
	digits := FilterOpts{Accepts: func(r rune) bool { return r >= '0' && r <= '9' || r == '=' }}
	for name, msgs := range map[string][]tea.Msg{
		"typed":  {keyMsg("a"), keyMsg("1"), keyMsg("="), keyMsg("_"), keyMsg("2")},
		"pasted": {tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a1=_2"), Paste: true}},
	} {
		t.Run(name, func(t *testing.T) {
			f := NewFilterFrame(digits)
			for _, msg := range msgs {
				f.Update(msg)
			}
			if f.Query != "1=2" {
				t.Errorf("Query = %q, want %q", f.Query, "1=2")
			}
		})
	}
}

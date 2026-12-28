package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestShortForm_ShouldDrawTheFieldTheCursorIsOn(t *testing.T) {
	// A data field's label is padded, which tells "backend" from "backend-config".
	fields := []string{
		"upgrade ", "reconfigure ", "backend ", "get ", "force-copy ",
		"from-module ", "plugin-dir ", "backend-config ", "Run terraform init",
	}
	for name, open := range map[string]func(t *testing.T) *appDriver{
		"full": func(t *testing.T) *appDriver {
			d := newRoutedApp(t, listService(), "")
			d.visit("init")
			return d
		},
		"standalone": newStandaloneInit,
	} {
		// A terminal of one row is left to the status bar: viewWithoutChrome draws
		// no row of the view there.
		for height := 2; height <= 14; height++ {
			t.Run(fmt.Sprintf("%s/%d", name, height), func(t *testing.T) {
				d := open(t)
				d.send(tea.WindowSizeMsg{Width: 80, Height: height})
				check := func(at int) {
					t.Helper()
					// BubbleTea drops the top rows of a view taller than the terminal.
					rows := strings.Split(d.screen(), "\n")
					rows = rows[max(0, len(rows)-height):]
					if !slices.ContainsFunc(rows, func(row string) bool { return strings.Contains(row, "▸ "+fields[at]) }) {
						t.Fatalf("cursor on %q is not on the terminal:\n%s", fields[at], strings.Join(rows, "\n"))
					}
				}
				check(0)
				for at := 1; at < len(fields); at++ {
					d.key('j')
					check(at)
				}
				for at := len(fields) - 2; at >= 0; at-- {
					d.key('k')
					check(at)
				}
			})
		}
	}
}

func TestShortForm_GivenANarrowPaneOfOneRow_WhenSpacePressed_ShouldShowTheCheckboxChange(t *testing.T) {
	for name, tc := range map[string]struct {
		open          func(t *testing.T) *appDriver
		width, height int
	}{
		"full": {func(t *testing.T) *appDriver {
			d := newRoutedApp(t, listService(), "")
			d.visit("init")
			return d
		}, 23, 7},
		"standalone": {newStandaloneInit, 21, 5},
	} {
		t.Run(name, func(t *testing.T) {
			d := tc.open(t)
			d.send(tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
			for _, field := range []struct{ label, before, after string }{
				{"upgrade", "[ ]", "[x]"},
				{"reconfigure", "[ ]", "[x]"},
				{"backend", "[x]", "[ ]"},
				{"get", "[x]", "[ ]"},
				{"force-copy", "[ ]", "[x]"},
			} {
				for _, state := range []string{field.before, field.after} {
					if !slices.ContainsFunc(strings.Split(d.screen(), "\n"), func(row string) bool {
						return strings.Contains(row, "▸ "+field.label+" ") && strings.Contains(row, state)
					}) {
						t.Errorf("want %s %s:\n%s", field.label, state, d.screen())
					}
					if state == field.before {
						d.key(' ')
					}
				}
				d.key('j')
			}
		})
	}
}

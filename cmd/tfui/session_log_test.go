package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/logging"
	"github.com/lmarqs/terraform-ui/internal/macro"
	"github.com/lmarqs/terraform-ui/internal/ui"
)

// pressedKeys returns the keys the debug log records, in order.
func pressedKeys(t *testing.T, log string) string {
	t.Helper()
	var keys []string
	for _, line := range strings.Split(strings.TrimSpace(log), "\n") {
		var entry struct{ Msg, Key string }
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		if entry.Msg == "key.press" {
			keys = append(keys, entry.Key)
		}
	}
	return strings.Join(keys, " ")
}

func TestDebugLog_WhenTheUserTypesInAnyTextInput_ShouldHoldOnlyTheShortcuts(t *testing.T) {
	fixtures := filepath.Join("..", "..", "tests", "fixtures")
	const typed = "9x9"
	for _, tc := range []struct {
		name string
		open []string // the shortcuts that open the input
		want string
	}{
		{"console", []string{"~"}, "~"},
		{"plan filter", []string{"p", "/"}, "p /"},
		{"state filter", []string{"s", "/"}, "s /"},
		{"output filter", []string{"o", "/"}, "o /"},
		{"init form", []string{"i", "down", "down", "down", "down", "down", "space"}, "i down down down down down  "},
		{"move prompt", []string{"s", "m"}, "s m"},
		{"command line", []string{":"}, ":"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			logging.Init(true, "test", "", "", dir)
			t.Cleanup(func() { logging.Init(false, "", "", "", "") })
			session := &Session{
				cfg:     config.Config{Dir: t.TempDir(), PreloadedData: true},
				sources: PreseedSources{Plan: filepath.Join(fixtures, "plan.json"), State: filepath.Join(fixtures, "state.json")},
				macro:   MacroSpec{TapeURI: "unused"},
			}
			svc, _, err := session.buildService()
			if err != nil {
				t.Fatal(err)
			}
			driver := macro.NewDriver(ui.NewApp(session.cfg, svc, buildRegistry(svc, session.cfg, nil), nil), 80, 24)
			driver.Init()
			for _, key := range tc.open {
				driver.SendKey(key)
			}

			for _, key := range typed {
				driver.SendKey(string(key))
			}

			if err := driver.WaitUntil(context.Background(), func(view string) bool {
				return strings.Contains(view, typed)
			}, time.Second); err != nil {
				t.Fatalf("the input does not show %q:\n%s", typed, driver.View())
			}
			log, err := os.ReadFile(filepath.Join(dir, "session.log"))
			if err != nil {
				t.Fatal(err)
			}
			if got := pressedKeys(t, string(log)); got != tc.want {
				t.Errorf("logged keys = %q, want %q", got, tc.want)
			}
		})
	}
}

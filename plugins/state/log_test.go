package state

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

const typedDest = "aws_instance.zebra"

func newLoggedPlugin(svc *sdktest.MockService) (*Plugin, *bytes.Buffer) {
	log := &bytes.Buffer{}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	h.Deps.Logger = slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	p.Init(h.Deps)
	return p, log
}

// deliver runs cmd and hands the plugin its result, and so on until none is left.
// Of a batch only the first command runs: the others drive the timer.
func deliver(p *Plugin, cmd tea.Cmd) {
	for cmd != nil {
		_, cmd = p.Update(firstResult(cmd))
	}
}

// moveByPrompt answers the move prompt with dest, confirms and delivers every result.
func moveByPrompt(p *Plugin, dest string) {
	input := p.requestMove("aws_instance.web", false)().(sdk.RequestInputMsg)
	confirm := input.Request.Callback(dest)().(sdk.RequestInputMsg)
	deliver(p, confirm.Request.Callback("y"))
}

func moveByCLI(p *Plugin, dest string) {
	deliver(p, p.Activate(Input{Subcommand: "mv", Targets: []string{"aws_instance.web", dest}}))
}

func assertLogged(t *testing.T, log string, events []string, typed string) {
	t.Helper()
	for _, event := range events {
		if !strings.Contains(log, "msg="+event+" ") && !strings.Contains(log, "msg="+event+"\n") {
			t.Errorf("log lacks event %q:\n%s", event, log)
		}
	}
	if strings.Contains(log, typed) {
		t.Errorf("log holds the typed text %q:\n%s", typed, log)
	}
}

func TestLog_WhenFilterTyped_ShouldLeaveOutTheText(t *testing.T) {
	p, log := newLoggedPlugin(&sdktest.MockService{})
	p.Update(StateListMsg{Resources: []sdk.Resource{{Address: "aws_instance.web"}}})
	for _, key := range []string{"/", "z", "e", "b", "r", "a"} {
		p.Update(keyMsg(key))
	}
	if p.Filter() != "zebra" {
		t.Fatalf("Filter() = %q, want the typed text", p.Filter())
	}

	assertLogged(t, log.String(), []string{"state.filter"}, "zebra")
	if strings.Contains(log.String(), "filter=") {
		t.Errorf("log has a filter field:\n%s", log)
	}
	if !strings.Contains(log.String(), "msg=state.filter results=0") {
		t.Errorf("state.filter lost its results:\n%s", log)
	}
}

func TestLog_WhenResourceMoved_ShouldLeaveOutTheDestination(t *testing.T) {
	quoting := func(_ context.Context, _, dest string) error {
		return fmt.Errorf("Invalid target address %s", dest)
	}
	tests := []struct {
		name    string
		move    func(*Plugin, string)
		moveErr func(context.Context, string, string) error
		events  []string
	}{
		{"prompt", moveByPrompt, nil, []string{"state.move.success", "state.moved"}},
		{"failed prompt", moveByPrompt, quoting, []string{"state.move.error", "state.load.error"}},
		{"command line", moveByCLI, nil, []string{"state.mv.success"}},
		{"failed command line", moveByCLI, quoting, []string{"state.mv.error"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, log := newLoggedPlugin(&sdktest.MockService{StateMoveFn: tt.moveErr})

			tt.move(p, typedDest)

			assertLogged(t, log.String(), tt.events, typedDest)
			if !strings.Contains(log.String(), "source=aws_instance.web") {
				t.Errorf("log lacks the source:\n%s", log)
			}
			if tt.moveErr == nil {
				return
			}
			want := "Invalid target address " + typedDest
			if view := p.View(120, 20); !strings.Contains(view, want) {
				t.Errorf("View() lacks %q:\n%s", want, view)
			}
			if got := string(p.Stderr()); got != want+"\n" {
				t.Errorf("Stderr() = %q, want %q", got, want+"\n")
			}
		})
	}
}

func TestLog_WhenListLoadFails_ShouldKeepTheError(t *testing.T) {
	svc := &sdktest.MockService{StateListFn: func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
		return nil, errors.New("backend unreachable")
	}}
	p, log := newLoggedPlugin(svc)
	moveByPrompt(p, typedDest)
	log.Reset()

	deliver(p, p.Refresh())

	if !strings.Contains(log.String(), `msg=state.load.error error="backend unreachable"`) {
		t.Errorf("state.load.error lost the load's error:\n%s", log)
	}
}

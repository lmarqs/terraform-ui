package ui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
	tfuioutput "github.com/lmarqs/terraform-ui/plugins/output"
	tfuistate "github.com/lmarqs/terraform-ui/plugins/state"
)

// open runs the command that opens a view and returns what the view starts.
func (d *appDriver) open(id string) tea.Cmd {
	for _, r := range ":" + id {
		d.key(r)
	}
	return d.press(tea.KeyEnter)
}

// exits are the ways out of a view that loads.
var exits = map[string]func(d *appDriver){
	"q":        func(d *appDriver) { d.key('q') },
	"esc":      func(d *appDriver) { d.follow(d.press(tea.KeyEsc)) },
	"C":        func(d *appDriver) { d.key('C') },
	":context": func(d *appDriver) { d.open("context") },
}

// leaveAndReturn leaves a view while request runs and opens it again. The request
// has its result before the user leaves (queued) or sees the cancellation, and the
// App gets it while the user is away or once the view is open again (late).
func leaveAndReturn(t *testing.T, test func(t *testing.T, leave func(d *appDriver, id string, request tea.Cmd) (entry tea.Cmd))) {
	for name, exit := range exits {
		for _, queued := range []bool{true, false} {
			for _, late := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/queued=%t/late=%t", name, queued, late), func(t *testing.T) {
					test(t, func(d *appDriver, id string, request tea.Cmd) tea.Cmd {
						var result tea.Msg
						if queued {
							result = firstResult(request)
						}
						exit(d)
						if !queued {
							result = firstResult(request)
						}
						if !late {
							d.send(result)
						}
						entry := d.open(id)
						if late {
							d.send(result)
						}
						return entry
					})
				})
			}
		}
	}
}

func TestApp_GivenAnInspectionLoads_WhenTheUserLeavesAndReturns_ShouldShowTheList(t *testing.T) {
	leaveAndReturn(t, func(t *testing.T, leave func(*appDriver, string, tea.Cmd) tea.Cmd) {
		d, p := newListApp(t, stateView, false)
		p.(*tfuistate.Plugin).Svc = &sdktest.MockService{ShowFn: func(ctx context.Context, _ sdk.InstanceKey, _ string) (sdk.ResourceDetail, error) {
			return sdk.ResourceDetail{Text: "abandoned details"}, ctx.Err()
		}}
		d.key('j')

		leave(d, "state", d.press(tea.KeyEnter))

		view := ansi.Strip(p.View(120, 24))
		if strings.Contains(view, "abandoned details") || !strings.Contains(view, "aws_instance.web") || !strings.Contains(view, "aws_s3_bucket.data") {
			t.Errorf("view = %q, want the list", view)
		}
		d.key('k')
		if cmd := d.key('d'); cmd != nil {
			d.follow(cmd)
		}
		if prompt := shownPrompt(&d.app.input); !strings.Contains(prompt, "aws_instance.web") {
			t.Errorf("d prompts %q, want the row under the cursor", prompt)
		}
	})
}

func TestApp_GivenTheListLoads_WhenTheUserLeavesAndReturns_ShouldLoadItAgain(t *testing.T) {
	for _, v := range []viewCase{stateView, outputView} {
		t.Run(v.id, func(t *testing.T) {
			leaveAndReturn(t, func(t *testing.T, leave func(*appDriver, string, tea.Cmd) tea.Cmd) {
				d, p := newListApp(t, v, false)
				names := []string{"first", "second"}
				next := func() string {
					name := names[0]
					names = names[1:]
					return name
				}
				svc := &sdktest.MockService{
					StateListFn: func(ctx context.Context, _ ...sdk.StateListOption) ([]sdk.Resource, error) {
						return resources(next()), ctx.Err()
					},
					OutputFn: func(ctx context.Context) (map[string]sdk.OutputValue, error) {
						name := next()
						return map[string]sdk.OutputValue{name: {Name: name}}, ctx.Err()
					},
				}
				switch p := p.(type) {
				case *tfuistate.Plugin:
					p.Svc = svc
				case *tfuioutput.Plugin:
					p.Svc = svc
				}

				entry := leave(d, v.id, d.press(tea.KeyCtrlR))
				if entry == nil {
					t.Fatalf("opening the view again loads nothing: %q", p.View(120, 24))
				}
				d.follow(entry)

				if view := ansi.Strip(p.View(120, 24)); !strings.Contains(view, "second") || strings.Contains(view, "first") {
					t.Errorf("view = %q, want the list the second entry loaded", view)
				}
			})
		})
	}
}

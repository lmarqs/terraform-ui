package ui

import (
	"context"
	"fmt"
	"slices"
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
// has its result before the user leaves (queued) or after, and the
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

func TestApp_GivenAnInspectionLoads_WhenTheUserLeavesAndReturns_ShouldShowTheDetails(t *testing.T) {
	leaveAndReturn(t, func(t *testing.T, leave func(*appDriver, string, tea.Cmd) tea.Cmd) {
		d, p := newListApp(t, stateView, false)
		p.(*tfuistate.Plugin).Svc = &sdktest.MockService{ShowFn: func(ctx context.Context, _ sdk.InstanceKey) (sdk.ResourceDetail, error) {
			return sdk.ResourceDetail{Text: "its details"}, ctx.Err()
		}}
		d.key('j')

		leave(d, "state", d.press(tea.KeyEnter))

		if view := ansi.Strip(p.View(120, 24)); !strings.Contains(view, "aws_s3_bucket.data") || !strings.Contains(view, "its details") {
			t.Errorf("view = %q, want the details", view)
		}
	})
}

func TestApp_GivenTheListLoads_WhenTheUserLeavesAndReturns_ShouldShowItAndLoadOnce(t *testing.T) {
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

				leave(d, v.id, d.press(tea.KeyCtrlR))

				if view := ansi.Strip(p.View(120, 24)); !strings.Contains(view, "first") || len(names) != 1 {
					t.Errorf("view = %q after %d loads, want the first and only one", view, 2-len(names))
				}
			})
		})
	}
}

func TestApp_GivenVersionLoads_WhenTheUserLeavesAndReturns_ShouldAskTerraformOnce(t *testing.T) {
	svc, asked := listService(), 0
	svc.VersionFn = func(context.Context) (*sdk.VersionInfo, error) {
		asked++
		return &sdk.VersionInfo{TerraformVersion: "1.13.5"}, nil
	}
	d := newRoutedApp(t, svc, "")
	version := d.open("version")
	d.key('q')

	d.drain(d.open("version"))
	d.drain(version)

	if screen := d.screen(); asked != 1 || !strings.Contains(screen, "1.13.5") {
		t.Errorf("terraform ran %d times, screen =\n%s\nwant once and its version", asked, screen)
	}
}

func TestState_GivenTwoRemovalsThatEndTogether_WhenTheirEventsArrive_ShouldLoadTheListAfterBoth(t *testing.T) {
	addresses := []string{"aws_instance.a", "aws_instance.b", "aws_instance.c"}
	svc := listService()
	svc.StateListFn = func(context.Context, ...sdk.StateListOption) ([]sdk.Resource, error) {
		return resources(addresses...), nil
	}
	svc.StateRmFn = func(_ context.Context, removed ...string) error {
		addresses = slices.DeleteFunc(addresses, func(a string) bool { return slices.Contains(removed, a) })
		return nil
	}
	d := newRoutedApp(t, svc, "")
	first := fromState('d')(d)
	d.key('j')
	d.drain(d.key('d'))
	second := d.key('y')

	_, event1 := d.app.Update(firstResult(first))
	_, event2 := d.app.Update(firstResult(second))
	load1 := d.send(event1())
	load2 := d.send(event2())
	d.drain(load1)
	d.drain(load2)

	screen := d.screen()
	if strings.Contains(screen, "aws_instance.a") || strings.Contains(screen, "aws_instance.b") || !strings.Contains(screen, "aws_instance.c") {
		t.Errorf("screen =\n%s\nwant only the resource that is left", screen)
	}
}

package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// pinRoutes are the ways the last pin goes. They run on a pinned-only list that
// shows aws_instance.web, the only pin.
var pinRoutes = []struct {
	name       string
	withFilter bool // the route works while the filter is open
	unpin      func(d *appDriver)
}{
	{"unpin", true, func(d *appDriver) { d.follow(d.press(tea.KeySpace)) }},
	{"unpin all", false, func(d *appDriver) { d.follow(d.press(tea.KeyCtrlU)) }},
	{"prune", true, func(d *appDriver) {
		d.send(sdk.PlanCompletedEvent{Context: d.app.holder.current, Summary: changes("aws_s3_bucket.data"), Request: issueRun(&d.app)})
	}},
	{"context switch", true, func(d *appDriver) { d.switchContext(d.app.svc) }},
}

func TestApp_GivenPinnedOnly_WhenTheLastPinGoes_ShouldListEveryRowAfterTheNextLoad(t *testing.T) {
	for _, v := range []viewCase{planView, stateView} {
		for _, route := range pinRoutes {
			for _, standalone := range []bool{false, true} {
				for _, filter := range []string{"", "/aws"} {
					if filter != "" && !route.withFilter {
						continue
					}
					t.Run(fmt.Sprintf("%s/%s/filter=%s/standalone=%t", v.id, route.name, filter, standalone), func(t *testing.T) {
						d, p := newListApp(t, v, standalone)
						d.pin("aws_instance.web")
						d.press(tea.KeyCtrlP)
						if view := p.View(120, 24); !strings.Contains(view, "[pinned]") || strings.Contains(view, "aws_s3_bucket.data") {
							t.Fatalf("setup: view = %q, want the pinned row alone", view)
						}
						for _, r := range filter {
							d.key(r)
						}

						route.unpin(d)
						if d.app.holder.current.Pins.HasAny() {
							t.Fatal("setup: a pin is left")
						}
						d.send(v.loaded)

						view := p.View(120, 24)
						if strings.Contains(view, "[pinned]") || !strings.Contains(view, "aws_instance.web") || !strings.Contains(view, "aws_s3_bucket.data") {
							t.Errorf("view = %q, want every row and no pinned-only mark", view)
						}
						if filter != "" && v.id == "state" && (!p.Filtering() || p.Filter() != "aws") {
							t.Errorf("Filtering() = %t, Filter() = %q; want the open filter to keep its text", p.Filtering(), p.Filter())
						}
					})
				}
			}
		}
	}
}

// Without a pin, the pinned-only view would hide every row, also from a cached view
// that Home and back opens again without a load.
func TestApp_GivenNothingPinned_WhenCtrlPPressed_ShouldKeepEveryRow(t *testing.T) {
	for _, v := range []viewCase{planView, stateView} {
		for _, standalone := range []bool{false, true} {
			for _, filter := range []string{"", "/a"} {
				t.Run(fmt.Sprintf("%s/filter=%s/standalone=%t", v.id, filter, standalone), func(t *testing.T) {
					d, p := newListApp(t, v, standalone)
					for _, r := range filter {
						d.key(r)
					}
					d.press(tea.KeyDown)
					before := d.app.View()

					d.press(tea.KeyCtrlP)

					if after := d.app.View(); after != before {
						t.Errorf("ctrl+p changed the screen to\n%s\nfrom\n%s", after, before)
					}
					if standalone {
						return
					}
					if filter != "" {
						d.press(tea.KeyEsc)
					}
					d.key('q')
					d.open(v.id)
					if view := p.View(120, 24); strings.Contains(view, "[pinned]") || !strings.Contains(view, "aws_instance.web") || !strings.Contains(view, "aws_s3_bucket.data") {
						t.Errorf("view = %q after Home and back, want every row", view)
					}
				})
			}
		}
	}
}

func TestApp_GivenPinnedOnly_WhenAPinIsLeft_ShouldKeepListingOnlyPins(t *testing.T) {
	for _, v := range []viewCase{planView, stateView} {
		for _, standalone := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/standalone=%t", v.id, standalone), func(t *testing.T) {
				d, p := newListApp(t, v, standalone)
				d.pin("aws_instance.web", "aws_s3_bucket.data")
				d.press(tea.KeyCtrlP)

				d.pin("aws_s3_bucket.data")
				d.send(v.loaded)

				if view := p.View(120, 24); !strings.Contains(view, "[pinned]") || !strings.Contains(view, "aws_instance.web") || strings.Contains(view, "aws_s3_bucket.data") {
					t.Errorf("view = %q, want the pinned row alone", view)
				}
			})
		}
	}
}

func TestApp_GivenPinnedOnly_WhenUnpinAllIsRefused_ShouldKeepListingOnlyPins(t *testing.T) {
	d := newRoutedApp(t, listService(), "")
	d.visit("state")
	d.drain(d.press(tea.KeySpace))
	d.press(tea.KeyCtrlP)
	d.follow(d.key('d'))
	d.key('y') // the removal starts and its result is not delivered

	d.follow(d.press(tea.KeyCtrlU))

	if d.app.commandError == "" || !d.app.holder.current.Pins.Contains(web) {
		t.Fatalf("setup: error = %q, pins = %v; want a refused unpin", d.app.commandError, d.app.holder.current.Pins)
	}
	state, _ := d.app.registry.ByID("state")
	if view := state.View(120, 24); !strings.Contains(view, "[pinned]") || strings.Contains(view, "aws_s3_bucket.data") {
		t.Errorf("view = %q, want the pinned row alone", view)
	}
}

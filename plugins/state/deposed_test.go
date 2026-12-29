package state

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

var (
	currentObject = sdk.Resource{Address: database, Type: "aws_db_instance", Tainted: true, Values: []sdk.ResourceValue{{Path: "id", Folded: "new-1"}, {Path: "tag", Folded: "shared"}}}
	deposedObject = sdk.Resource{Address: database, Type: "aws_db_instance", Deposed: "0000000a", Values: []sdk.ResourceValue{{Path: "id", Folded: "old-1"}, {Path: "name", Folded: "shared"}}}
)

// showObject answers Show with the id and, when revealed, the password of the object.
func showObject(_ context.Context, key sdk.InstanceKey, reveal string) (sdk.ResourceDetail, error) {
	object, ok := map[sdk.InstanceKey][2]string{
		currentObject.InstanceKey(): {"new-1", "hunter2"},
		deposedObject.InstanceKey(): {"old-1", "hunter3"},
	}[key]
	if !ok {
		return sdk.ResourceDetail{}, errors.New("no such object")
	}
	password := "(sensitive)"
	if reveal == "password" {
		password = object[1]
	}
	text := fmt.Sprintf("{\n  \"values\": {\n    \"id\": %q,\n    \"password\": %q\n  }\n}", object[0], password)
	return sdk.ResourceDetail{Text: text, Sensitive: []string{"password"}}, nil
}

func newTwoObjectsPlugin(objects []sdk.Resource, tree bool) *Plugin {
	p := newTestPlugin(objects)
	p.Svc = &sdktest.MockService{ShowFn: showObject}
	if tree {
		p.stack.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	}
	return p
}

func TestTwoObjectsAtOneAddress_ShouldKeepRowDetailAndRevealedValueTogether(t *testing.T) {
	for _, tree := range []bool{false, true} {
		for _, objects := range [][]sdk.Resource{{currentObject, deposedObject}, {deposedObject, currentObject}} {
			for _, tc := range []struct {
				filter, id, password, otherPassword string
				deposed                             bool
			}{
				{filter: "new-1", id: "new-1", password: "hunter2", otherPassword: "hunter3"},
				{filter: "old-1", id: "old-1", password: "hunter3", otherPassword: "hunter2", deposed: true},
			} {
				t.Run(fmt.Sprintf("tree=%t/deposed first=%t/%s", tree, objects[0].Deposed != "", tc.filter), func(t *testing.T) {
					p := newTwoObjectsPlugin(objects, tree)

					p.list.SetFilter(tc.filter)

					view := detailView(p)
					if got := strings.Contains(view, "(deposed 0000000a)"); got != tc.deposed || strings.Count(view, "(matches id)") != 1 {
						t.Errorf("list =\n%s\nwant one match, deposed = %t", view, tc.deposed)
					}
					deliver(p, p.InspectSelected())
					view = detailView(p)
					title := strings.Split(view, "\n")[0]
					if !strings.Contains(view, tc.id) || strings.Contains(title, "(deposed 0000000a)") != tc.deposed {
						t.Errorf("details =\n%s\nwant those of %s, deposed = %t", view, tc.id, tc.deposed)
					}
					if strings.Contains(title, "[tainted]") == tc.deposed {
						t.Errorf("title = %q, want only the current object tainted", title)
					}
					deliver(p, p.stack.Update(revealKey))
					if view = detailView(p); !strings.Contains(view, tc.password) || strings.Contains(view, tc.otherPassword) {
						t.Errorf("details =\n%s\nwant %s revealed", view, tc.password)
					}
				})
			}
		}
	}
}

func TestTwoObjectsAtOneAddress_WhenBothMatch_ShouldNameThePathOfEach(t *testing.T) {
	for _, objects := range [][]sdk.Resource{{currentObject, deposedObject}, {deposedObject, currentObject}} {
		p := newTwoObjectsPlugin(objects, false)

		p.list.SetFilter("shared")

		for _, row := range p.list.Rows() {
			want := "(matches tag)"
			if strings.Contains(row, "(deposed 0000000a)") {
				want = "(matches name)"
			}
			if !strings.Contains(row, want) {
				t.Errorf("row = %q, want %s", ansi.Strip(row), want)
			}
		}
	}
}

func TestReveal_GivenAnAnswerAboutTheOtherObjectAtTheAddress_ShouldDropIt(t *testing.T) {
	p := newTwoObjectsPlugin([]sdk.Resource{currentObject, deposedObject}, false)
	deliver(p, p.InspectSelected())
	p.stack.Update(revealKey)
	other, _ := showObject(context.Background(), deposedObject.InstanceKey(), "password")

	p.Update(ResourceDetailMsg{Address: database, Deposed: deposedObject.Deposed, Reveal: "password", Detail: other.Text, read: p.reads})

	if view := detailView(p); strings.Contains(view, "hunter3") {
		t.Errorf("details =\n%s\nwant no value of the other object", view)
	}
}

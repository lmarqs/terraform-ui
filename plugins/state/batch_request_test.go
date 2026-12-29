package state

import (
	"fmt"
	"slices"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func pressBatch(p *Plugin, key rune) tea.Msg {
	p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})
	if cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}}); cmd != nil {
		return cmd()
	}
	return nil
}

func twentyInAModule() (resources []sdk.Resource, addresses []string) {
	for i := range 20 {
		address := fmt.Sprintf("module.app.aws_x.a[%d]", i)
		resources = append(resources, sdk.Resource{Address: address})
		addresses = append(addresses, address)
	}
	return resources, addresses
}

func TestStatePalette_GivenTargetsTheListDoesNotShow_ShouldAskAtOnce(t *testing.T) {
	resources, listed := twentyInAModule()
	unlisted := []string{"aws_x.gone[0]", "aws_x.gone[1]"}
	want := slices.Concat(unlisted, listed)
	for _, key := range "dtT" {
		p, _ := newTrackingPlugin(&sdktest.MockService{}, resources)
		p.pins.Toggle(want...)
		p.Update(keyMsg("ctrl+t"))
		p.list.SetFilter("a[7]")

		switch msg := pressBatch(p, key).(type) {
		case sdk.RequestInputMsg:
			assertQuestion(t, msg.Request, "Remove 22 resources from state?", want...)
		case sdk.TaintRequestMsg:
			if !slices.Equal(msg.Addresses, want) {
				t.Errorf("request = %+v, want %q", msg, want)
			}
		case sdk.UntaintRequestMsg:
			if !slices.Equal(msg.Addresses, want) {
				t.Errorf("request = %+v, want %q", msg, want)
			}
		default:
			t.Errorf("%c answered %#v", key, msg)
		}
		if p.list.Filter() != "a[7]" || p.list.ShowsAll(listed) {
			t.Errorf("%c changed what the list shows", key)
		}
	}
}

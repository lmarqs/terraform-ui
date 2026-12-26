package state

import (
	"fmt"
	"slices"
	"strings"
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

func TestStatePalette_GivenTargetsInACollapsedModule_ShouldExpandItAndAskNothing(t *testing.T) {
	resources, addresses := twentyInAModule()
	for _, key := range "dtT" {
		p, h := newTrackingPlugin(&sdktest.MockService{}, resources)
		h.Ctx.Pins = addresses
		p.treeMode = true
		p.rebuildTree()

		if msg := pressBatch(p, key); msg != nil {
			t.Errorf("%c answered %#v while the module hides the targets", key, msg)
		}
		if !p.tree.ShowsAll(addresses) {
			t.Errorf("%c left targets without a row", key)
		}
		if msg := pressBatch(p, key); msg == nil {
			t.Errorf("a second %c asks nothing", key)
		}
	}
}

func TestStatePalette_GivenMoreUnlistedPinsThanAPromptNames_ShouldRefuse(t *testing.T) {
	p, h := newTrackingPlugin(&sdktest.MockService{}, []sdk.Resource{{Address: "aws_x.web[0]"}})
	_, unlisted := twentyInAModule()
	h.Ctx.Pins = slices.Concat(sdk.Pins{"aws_x.web[0]"}, unlisted)
	for key, changed := range map[rune]string{'d': "removed", 't': "tainted", 'T': "untainted"} {
		refused, ok := pressBatch(p, key).(sdk.ActionRefusedMsg)
		if want := "Nothing " + changed + ": 20 pins match nothing in the list"; !ok || !strings.HasPrefix(refused.Reason, want) {
			t.Errorf("%c answered %+v, want %q", key, refused, want)
		}
	}
}

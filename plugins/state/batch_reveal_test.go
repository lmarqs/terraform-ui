package state

import (
	"errors"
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

func sixInAModule() (resources []sdk.Resource, addresses []string) {
	for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
		address := "module.app.aws_x." + name
		resources = append(resources, sdk.Resource{Address: address})
		addresses = append(addresses, address)
	}
	return resources, addresses
}

func TestStatePalette_GivenTargetsInACollapsedModule_ShouldExpandItAndAskNothing(t *testing.T) {
	resources, addresses := sixInAModule()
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

func TestStatePalette_GivenAnErrorScreen_ShouldReloadTheList(t *testing.T) {
	resources, addresses := sixInAModule()
	for _, key := range "dtT" {
		p, h := newTrackingPlugin(&sdktest.MockService{}, resources)
		h.Ctx.Pins = addresses
		p.Update(StateListMsg{Err: errors.New("refused")})

		pressBatch(p, key)

		if p.status != sdk.StatusLoading {
			t.Errorf("status after %c = %v, want the list loading", key, p.status)
		}
		if p.stack.Peek().ID() != "list" {
			t.Errorf("%c left %q on top, want the list", key, p.stack.Peek().ID())
		}
	}
}

func TestStatePalette_GivenMoreUnlistedPinsThanAPromptNames_ShouldRefuse(t *testing.T) {
	p, h := newTrackingPlugin(&sdktest.MockService{}, []sdk.Resource{{Address: "aws_x.web[0]"}})
	h.Ctx.Pins = slices.Concat(sdk.Pins{"aws_x.web[0]"}, sdk.Pins{"aws_y.a[0]", "aws_y.a[1]", "aws_y.a[2]", "aws_y.a[3]", "aws_y.a[4]", "aws_y.a[5]"})
	for key, changed := range map[rune]string{'d': "removed", 't': "tainted", 'T': "untainted"} {
		refused, ok := pressBatch(p, key).(sdk.ActionRefusedMsg)
		if want := "Nothing " + changed + ": 6 pins match nothing in the list"; !ok || !strings.HasPrefix(refused.Reason, want) {
			t.Errorf("%c answered %+v, want %q", key, refused, want)
		}
	}
}

func TestListFrame_GivenALoadingScreen_ShouldIgnoreTheKeysThatActOnRows(t *testing.T) {
	p, h := newTestPluginWithHarness(nil)
	h.Ctx.Pins = sdk.Pins{"aws_x.a"}
	p.Update(StateListMsg{Resources: []sdk.Resource{{Address: "aws_x.a"}}})
	p.stack.Update(tea.KeyMsg{Type: tea.KeyEnter})

	for _, key := range "i demtTn!" {
		if cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}}); cmd != nil || p.stack.Peek().ID() != "list" {
			t.Errorf("%q acted while the list is off the screen", key)
		}
	}
	p.reset()
	if cmd := pressBatch(p, 't'); cmd != nil {
		t.Errorf("the palette answered %#v before the list was loaded", cmd)
	}
	if cmd := p.stack.Update(tea.KeyMsg{Type: tea.KeyEsc}); cmd == nil {
		t.Error("esc no longer leaves the loading screen")
	}
}

package browser_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/browser"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func newDetail() (*browser.Detail, *sdktest.PluginDepsHarness, *bytes.Buffer) {
	deps, log := sdktest.NewDeps(&sdktest.MockService{}), &bytes.Buffer{}
	deps.Deps.Logger = debugLogger(log)
	base := sdk.NewPluginBase("disks", "Disks", "Lists disks")
	base.InitBase(deps.Deps)
	return browser.NewDetail(&base), deps, log
}

func text(count int) string {
	lines := make([]string, count)
	for i := range lines {
		lines[i] = fmt.Sprintf("line%d", i+1)
	}
	return strings.Join(lines, "\n")
}

func title(d *browser.Detail) string {
	title, _ := d.Render("", 40, 4)
	return title
}

func TestDetailRender_GivenResource_ShouldPutTheMarksAfterItsAddress(t *testing.T) {
	tests := []struct {
		name   string
		marks  string
		pinned bool
		lines  int
		width  int
		want   string
	}{
		{name: "address", lines: 4, width: 40, want: "disk.web"},
		{name: "pinned", pinned: true, lines: 4, width: 40, want: "disk.web [pinned]"},
		{name: "scrolls", lines: 10, width: 40, want: "disk.web [1/7]"},
		{name: "every mark", marks: " [full]", pinned: true, lines: 10, width: 40, want: "disk.web [full] [pinned] [1/7]"},
		{name: "narrow", pinned: true, lines: 4, width: 14, want: "….web [pinned]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, deps, _ := newDetail()
			if tt.pinned {
				deps.Ctx.Pins = sdk.Pins{"disk.web"}
			}
			d.Open("disk.web", text(tt.lines))

			title, body := d.Render(tt.marks, tt.width, 4)

			assertEqual(t, "title", title, tt.want)
			assertEqual(t, "rows", strings.Count(body, "\n")+1, 4)
			assertEqual(t, "starts at the top", strings.HasPrefix(body, "line1"), true)
		})
	}
}

func TestDetailHandleKey_GivenMoves_ShouldScrollWithinTheText(t *testing.T) {
	d, _, _ := newDetail()
	d.Open("disk.web", text(10))
	title(d)
	for _, step := range []struct{ key, want string }{
		{"down", "[2/7]"}, {"pgdown", "[6/7]"}, {"down", "[7/7]"}, {"down", "[7/7]"}, {"up", "[6/7]"}, {"g", "[1/7]"}, {"G", "[7/7]"},
	} {
		_, handled := d.HandleKey(key(step.key))
		assertEqual(t, step.key+" handled", handled, true)
		assertEqual(t, "title after "+step.key, title(d), "disk.web "+step.want)
	}
}

func TestDetailSetText_GivenScroll_ShouldKeepItAndOpenShouldNot(t *testing.T) {
	d, _, _ := newDetail()
	d.Open("disk.web", text(10))
	title(d)
	d.HandleKey(key("down"))

	d.SetText(text(12))
	assertEqual(t, "title after new text", title(d), "disk.web [2/9]")

	d.Open("disk.db", text(10))
	assertEqual(t, "title after another resource", title(d), "disk.db [1/7]")
}

func TestDetailHandleKey_GivenPanAndWrap_ShouldMoveSidewaysAndReturnToTheTop(t *testing.T) {
	d, _, _ := newDetail()
	d.Open("disk.web", "abcdefghijKLMNOPQRST"+strings.Repeat(".", 30)+"\n"+text(9))
	for _, step := range []struct{ key, starts, title string }{
		{"right", "KLMNOPQRST", "[1/7]"},
		{"left", "abcdefghij", "[1/7]"},
		{"down", "line1", "[2/7]"},
		{"ctrl+w", "abcdefghij", "[1/9]"},
	} {
		_, handled := d.HandleKey(key(step.key))
		title, body := d.Render("", 22, 4)
		assertEqual(t, step.key+" handled", handled, true)
		assertEqual(t, "title after "+step.key, title, "disk.web "+step.title)
		assertEqual(t, "text after "+step.key+" starts with "+step.starts, strings.HasPrefix(body, step.starts), true)
	}
}

func TestDetailOpen_GivenPannedText_ShouldStartAtTheLeft(t *testing.T) {
	d, _, _ := newDetail()
	d.Open("disk.web", "start"+strings.Repeat(" ", 40)+"end")
	d.HandleKey(key("right"))
	_, panned := d.Render("", 20, 4)
	assertEqual(t, "panned", strings.HasPrefix(panned, "start"), false)

	d.Open("disk.web", "start"+strings.Repeat(" ", 40)+"end")

	_, body := d.Render("", 20, 4)
	assertEqual(t, "at the left", strings.HasPrefix(body, "start"), true)
}

func TestDetailHandleKey_GivenSpace_ShouldTogglePin(t *testing.T) {
	d, deps, log := newDetail()
	d.Open("disk.web", "text")

	cmd, handled := d.HandleKey(key("space"))
	cmd()

	assertEqual(t, "handled", handled, true)
	assertEqual(t, "pins requested", strings.Join(deps.PinRequests, " "), "disk.web")
	assertEqual(t, "log", strings.Contains(log.String(), "msg=disks.pin.toggle.request addresses=[disk.web]"), true)
}

func TestDetailHandleKey_GivenAKeyOfThePlugin_ShouldLeaveIt(t *testing.T) {
	d, _, _ := newDetail()
	d.Open("disk.web", "text")
	for _, name := range []string{"esc", "e", "enter", "/"} {
		if cmd, handled := d.HandleKey(key(name)); handled || cmd != nil {
			t.Errorf("%s should be left to the plugin", name)
		}
	}
}

func TestDetailClose_ShouldForgetTheResource(t *testing.T) {
	d, _, _ := newDetail()
	d.Open("disk.web", "text")
	assertEqual(t, "address", d.Address(), "disk.web")

	d.Close()

	assertEqual(t, "address when closed", d.Address(), "")
}

func TestDetailHints_GivenView_ShouldNameTheKeysThatAct(t *testing.T) {
	d, deps, _ := newDetail()
	d.Open("disk.web", "text")
	assertEqual(t, "hints", hintKeys(d.Hints(0)), "Space pin, ^w wrap(off), Esc back")

	deps.Ctx.Pins = sdk.Pins{"disk.web"}
	d.HandleKey(key("ctrl+w"))
	assertEqual(t, "hints when pinned and wrapped", hintKeys(d.Hints(sdk.HintSetPin)), "^w wrap(on), Esc back,  [pinned]")
}

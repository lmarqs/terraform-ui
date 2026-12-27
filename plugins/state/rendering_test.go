package state

import (
	"fmt"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func TestRenderResources_WhenFilteringWithPinnedOnly_ShouldShowBothIndicators(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{{Address: "a"}, {Address: "b"}}

	p.list.SetItems(p.resources, 0)
	p.GetCtx().Pins = sdk.Pins{"a"}
	p.Update(keyMsg("ctrl+p"))
	p.Update(keyMsg("/"))
	p.Update(keyMsg("test"))

	view := p.View(80, 24)
	if !strings.Contains(view, "/ test█ [pinned]") {
		t.Error("expected filter text and [pinned] indicator in filter mode with pinnedOnly")
	}
}

func TestRenderResources_WhenFilterInactiveWithPinnedOnly_ShouldShowPinnedLabel(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{{Address: "a"}}

	p.list.SetItems(p.resources, 0)
	p.GetCtx().Pins = sdk.Pins{"a"}
	p.Update(keyMsg("ctrl+p"))

	view := p.View(80, 24)
	if !strings.Contains(view, "[pinned]") {
		t.Error("expected [pinned] indicator when pinnedOnly is active")
	}
}

func TestRenderDetail_WhenWrapped_ShouldWrapLongLines(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	showDetail(p)
	p.detail.Open("aws_instance.web", strings.Repeat("x", 200))
	p.detail.HandleKey(keyMsg("ctrl+w")) // toggle wrap on

	view := p.renderDetail(80, 20)
	lines := strings.Split(view, "\n")
	// With wrapping at contentWidth=74, 200 chars = 3 wrapped lines
	// Plus 2 header lines = at least 5
	if len(lines) < 4 {
		t.Errorf("expected wrapped detail to have multiple lines, got %d", len(lines))
	}
}

func TestRenderDetail_WhenHScrolled_ShouldShiftContent(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	showDetail(p)
	p.detail.Open("aws_instance.web", "ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	// HandleKey(Right) increments hScroll by 10; we need hscroll=10 (closest to 5)
	p.detail.HandleKey(keyMsg("right"))

	view := p.renderDetail(20, 20)
	if strings.Contains(view, "ABCDE") {
		t.Error("expected first chars to be hidden with hscroll")
	}
	if !strings.Contains(view, "KLMNO") {
		t.Error("expected shifted content to be visible")
	}
}

func TestRenderDetail_WhenScrolled_ShouldShowScrollIndicator(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	showDetail(p)
	lines := make([]string, 50)
	for i := range lines {
		lines[i] = "line content"
	}
	p.detail.Open("aws_instance.web", strings.Join(lines, "\n"))
	for range 5 {
		p.detail.HandleKey(keyMsg("down"))
	}

	view := p.renderDetail(80, 20)
	if !strings.Contains(view, "[6/35]") {
		t.Error("expected scroll indicator in detail view with overflow")
	}
}

func TestRenderDetail_WhenPinned_ShouldShowPinnedIndicator(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	h := sdktest.NewDeps(svc)
	p.Init(h.Deps)
	showDetail(p)
	p.detail.Open("aws_instance.web", `{"id": "123"}`)
	h.Ctx.Pins = []string{"aws_instance.web"}

	view := p.renderDetail(80, 20)
	if !strings.Contains(view, "[pinned]") {
		t.Error("expected [pinned] indicator in detail view")
	}
}

func TestRenderDetail_WhenSmallHeight_ShouldDrawOnlyWhatFits(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	showDetail(p)
	lines := make([]string, 20)
	for i := range lines {
		lines[i] = "content"
	}
	p.detail.Open("aws_instance.web", strings.Join(lines, "\n"))

	view := p.renderDetail(80, 3)
	outputLines := strings.Split(view, "\n")
	if len(outputLines) != 3 || !strings.Contains(outputLines[2], "content") {
		t.Errorf("want the address, a blank line and one line of detail, got %q", outputLines)
	}
}

func TestRenderDetail_WhenContentWidthTooSmall_ShouldUseMinimum(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	showDetail(p)
	p.detail.Open("a", strings.Repeat("y", 100))
	// default: no wrap

	// Width 10 forces contentWidth = max(10-6, 40) = 40
	view := p.renderDetail(10, 20)
	if view == "" {
		t.Error("expected non-empty view with small width")
	}
}

func TestRow_ShouldAlwaysIncludePinMark(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	p.list.SetItems([]sdk.Resource{{Address: "short", Type: "t"}}, 0)
	row := p.list.Rows()[0]
	if !strings.Contains(row, "[ ] ") {
		t.Errorf("expected pin mark in row, got %q", row)
	}
}

func TestRenderResources_TreeMode_WithFilterScores(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.Update(keyMsg("ctrl+t"))
	p.resources = []sdk.Resource{
		{Address: "module.a.aws_instance.web", Type: "aws_instance"},
		{Address: "module.a.aws_s3_bucket.data", Type: "aws_s3_bucket"},
	}
	p.list.SetItems(p.resources, 0)
	p.list.SetFilter("web")

	view := p.View(80, 24)
	score, ok := p.list.Score("module.a.aws_instance.web")
	if !ok || !strings.Contains(view, fmt.Sprintf("aws_instance [%d]", score)) {
		t.Errorf("expected the score %d in tree mode, got:\n%s", score, view)
	}
}

func TestRenderResources_TreeMode_WithHScroll(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.Update(keyMsg("ctrl+t"))
	p.resources = []sdk.Resource{
		{Address: "module.a.aws_instance.web", Type: "aws_instance"},
	}
	p.list.SetItems(p.resources, 0)
	p.Update(keyMsg("]"))
	p.Update(keyMsg("right")) // hscroll += 10

	view := p.View(80, 24)
	if view == "" {
		t.Error("expected non-empty view in tree mode with hscroll")
	}
}

func TestRenderResources_TreeMode_WithListHScrollExceedingContent(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.Update(keyMsg("ctrl+t"))
	p.resources = []sdk.Resource{
		{Address: "module.a.aws_instance.web", Type: "aws_instance"},
	}
	p.list.SetItems(p.resources, 0)
	p.Update(keyMsg("]"))
	// Scroll right many times to simulate excessive hscroll
	for i := 0; i < 100; i++ {
		p.Update(keyMsg("right"))
	}

	view := p.View(80, 24)
	if view == "" {
		t.Error("expected non-empty view even with excessive hscroll")
	}
}

func TestRenderResources_TreeMode_WithListWrap_ShouldNotTruncate(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.Update(keyMsg("ctrl+t"))
	p.Update(keyMsg("ctrl+w")) // toggle wrap on
	p.resources = []sdk.Resource{
		{Address: "module.a.aws_instance.web_server_with_a_very_long_name", Type: "aws_instance"},
	}
	p.list.SetItems(p.resources, 0)
	p.Update(keyMsg("]"))

	view := p.View(40, 24)
	// The 40-cell line breaks inside the name, so read the lines back to back.
	if !strings.Contains(strings.ReplaceAll(view, "\n", ""), "very_long_name") {
		t.Error("expected full content visible in tree mode with wrap enabled")
	}
}

func TestRenderDetail_WhenHScrollExceedsLineLength_ShouldShowTheLine(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	showDetail(p)
	p.detail.Open("a", "short\nline")
	// Scroll right many times to simulate excessive hscroll
	for i := 0; i < 10; i++ {
		p.detail.HandleKey(keyMsg("right"))
	}

	view := p.renderDetail(80, 20)
	if !strings.Contains(view, "short") || !strings.Contains(view, "line") {
		t.Errorf("expected lines shorter than the pan offset to stay visible, got %q", view)
	}
}

func TestRenderDetail_WhenLineTruncatedByContentWidth_ShouldTruncate(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	showDetail(p)
	p.detail.Open("a", strings.Repeat("x", 200))
	// default: no hscroll, no wrap

	width := 50
	view := p.renderDetail(width, 20)
	lines := strings.Split(view, "\n")
	// Skip header lines (address + blank), check content is truncated to panel width
	if len(lines) > 2 {
		contentLine := lines[2]
		if len(contentLine) > width {
			t.Errorf("expected line truncated to width=%d, got length %d", width, len(contentLine))
		}
	}
}

func TestRenderResources_WhenHeightVerySmall_ShouldClampMinVisible(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{{Address: "a"}, {Address: "b"}, {Address: "c"}}
	p.list.SetItems(p.resources, 0)

	// Height = 1, no filter means maxVisible = 1-0 = 1, clamped to 3
	view := p.View(80, 1)
	if view == "" {
		t.Error("expected non-empty view with very small height")
	}
}

func TestRenderDetail_WhenTainted_ShouldShowTaintedIndicator(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	showDetail(p)
	p.detail.Open("aws_instance.web", `{"id": "123"}`)
	p.resources = []sdk.Resource{{Address: "aws_instance.web", Tainted: true}}

	view := p.renderDetail(80, 20)
	if !strings.Contains(view, "[tainted]") {
		t.Error("expected [tainted] indicator in detail view for tainted resource")
	}
}

func TestRow_WhenTainted_ShouldShowTaintedBadge(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	p.list.SetItems([]sdk.Resource{{Address: "aws_instance.web", Type: "aws_instance", Tainted: true}}, 0)
	row := p.list.Rows()[0]
	if !strings.Contains(row, "[tainted]") {
		t.Error("expected [tainted] in the row of a tainted resource")
	}
}

func TestRow_ShouldIncludeFullAddress(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)

	longAddr := strings.Repeat("x", 200)
	p.list.SetItems([]sdk.Resource{{Address: longAddr, Type: "t"}}, 0)
	row := p.list.Rows()[0]
	if !strings.Contains(row, longAddr) {
		t.Error("expected full address in row (truncation handled by panel)")
	}
}

func TestRenderDetail_WhenScrollExceedsMax_ShouldClamp(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	showDetail(p)
	lines := make([]string, 5)
	for i := range lines {
		lines[i] = "content"
	}
	p.detail.Open("a", strings.Join(lines, "\n"))
	for range 100 {
		p.detail.HandleKey(keyMsg("down"))
	}

	view := p.renderDetail(80, 20)
	if strings.Count(view, "content") != 5 {
		t.Errorf("expected every line in view with excessive scroll, got:\n%s", view)
	}
}

func TestRenderResources_WhenPinnedOnlyWithoutFilter_ShouldNotAddFilterHeight(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.resources = []sdk.Resource{{Address: "a"}, {Address: "b"}, {Address: "c"}}

	p.list.SetItems(p.resources, 0)
	p.GetCtx().Pins = sdk.Pins{"a"}
	p.Update(keyMsg("ctrl+p"))

	view := p.View(80, 24)
	if !strings.Contains(view, "[pinned]") {
		t.Error("expected [pinned] indicator when pinnedOnly but no filter text")
	}
}

func TestRenderResources_TreeMode_WithTaintedResource_ShouldShowBadge(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.Init(sdktest.NewDeps(svc).Deps)
	p.status = sdk.StatusDone
	p.Update(keyMsg("ctrl+t"))
	p.resources = []sdk.Resource{
		{Address: "module.a.aws_instance.web", Type: "aws_instance", Tainted: true},
	}
	p.list.SetItems(p.resources, 0)
	p.Update(keyMsg("]"))

	view := p.View(80, 24)
	if !strings.Contains(view, "tainted") {
		t.Error("tree mode view should show [tainted] badge for tainted resource")
	}
}

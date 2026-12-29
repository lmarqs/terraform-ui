package state

import (
	"fmt"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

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

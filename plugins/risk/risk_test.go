package risk

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
	"github.com/lmarqs/terraform-ui/pkg/sdk/sdktest"
)

func TestPlugin_Lifecycle(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)

	if p.ID() != "risk" {
		t.Errorf("ID() = %q, want %q", p.ID(), "risk")
	}
	if p.Name() != "Risk Analysis" {
		t.Errorf("Name() = %q, want %q", p.Name(), "Risk Analysis")
	}
	if p.Description() == "" {
		t.Error("Description() should not be empty")
	}
	if err := p.Configure(map[string]interface{}{}); err != nil {
		t.Errorf("Configure() = %v, want nil", err)
	}
	if cmd := p.Init(&sdk.PluginDeps{Service: svc}); cmd != nil {
		t.Error("Init() should return nil cmd")
	}
	if p.Ready() {
		t.Error("Ready() should be false before analysis")
	}
}

func TestOverall_GivenAssessment_ShouldReturnItsOverallLevel(t *testing.T) {
	high := sdk.RiskHigh
	for _, tt := range []struct {
		name       string
		assessment sdk.PolicyAssessment
		want       sdk.RiskLevel
	}{
		{"complete", sdk.PolicyAssessment{Status: sdk.AssessmentComplete, OverallLevel: &high}, sdk.RiskHigh},
		{"without overall level", sdk.PolicyAssessment{Status: sdk.AssessmentPartial}, sdk.RiskNone},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := New(&sdktest.MockService{}).(*Plugin)
			p.assessment = &tt.assessment
			if got := p.overall(); got != tt.want {
				t.Errorf("overall() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestUpdate_WhenUnknownMsg_ShouldReturnSelfWithNoCmd(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc)

	type unknownMsg struct{}
	result, cmd := p.Update(unknownMsg{})
	if cmd != nil {
		t.Errorf("Update(unknownMsg) cmd = %v, want nil", cmd)
	}
	if result != p {
		t.Error("Update(unknownMsg) returned different plugin reference")
	}
}

func TestView_WhenInvalidStatus_ShouldReturnEmptyString(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.outcome.kind = outcomeKind(99)

	view := p.View(80, 24)
	if view != "" {
		t.Errorf("View(invalid status) = %q, want empty", view)
	}
}

func TestAnalyze_WhenCalledAgain_ShouldRebuildRatherThanAppend(t *testing.T) {
	p := newAnalyzedPlugin(t, lifecycleSummary("aws_instance.web"))

	p.analyze(p.summary, p.assessment.Rows())

	if len(p.groups) != 1 || len(p.items) != 1 {
		t.Errorf("after a second analyze: %d groups, %d items; want 1 group, 1 item", len(p.groups), len(p.items))
	}
}

func TestKeys_GivenNoRow_ShouldDoNothing(t *testing.T) {
	for _, tc := range []struct {
		name  string
		kind  outcomeKind
		hints sdk.HintSet
	}{
		{"idle", outcomeIdle, sdk.HintSetQuit},
		{"loading", outcomeLoading, sdk.HintSetBack},
		{"done", outcomeDone, sdk.HintSetQuit},
		{"error", outcomeUnusable, sdk.HintSetRetry | sdk.HintSetBack},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := newLifecyclePlugin(t, &sdktest.MockService{})
			p.outcome.kind = tc.kind
			before := p.View(80, 18)

			for _, key := range []tea.KeyMsg{keyShift, keyG, keyRight, keyWrap, {Type: tea.KeyEnter}} {
				if _, cmd := p.Update(key); cmd != nil {
					t.Errorf("%s returned a command", key)
				}
				if top := p.Stack().Peek().ID(); top != "list" {
					t.Errorf("after %s: top frame = %q, want the list", key, top)
				}
				if got := p.Stack().View(80, 18); got != before {
					t.Errorf("after %s: View() = %q, want %q", key, got, before)
				}
				if pos, total := p.CursorPosition(); pos != 0 || total != 0 || p.Selected() != 0 {
					t.Errorf("after %s: CursorPosition() = (%d, %d), selected = %d, want none", key, pos, total, p.Selected())
				}
				if got, want := p.Hints(), tc.hints.Hints(); !slices.Equal(got, want) {
					t.Errorf("after %s: Hints() = %v, want %v", key, got, want)
				}
			}
		})
	}
}

func TestView_GivenEveryLevel_ShouldGroupTheChangesFromTheHighest(t *testing.T) {
	p := newAnalyzedPlugin(t, &sdk.PlanSummary{Changes: []sdk.PlanChange{
		{Resource: sdk.Resource{Address: "a.low"}, Action: sdk.ActionCreate, Risk: sdk.RiskLow},
		{Resource: sdk.Resource{Address: "a.critical"}, Action: sdk.ActionDelete, Risk: sdk.RiskCritical},
		{Resource: sdk.Resource{Address: "a.none"}, Action: sdk.ActionCreate, Risk: sdk.RiskNone},
		{Resource: sdk.Resource{Address: "a.medium"}, Action: sdk.ActionUpdate, Risk: sdk.RiskMedium},
		{Resource: sdk.Resource{Address: "a.high"}, Action: sdk.ActionUpdate, Risk: sdk.RiskHigh},
	}})
	lines := strings.Split(ansi.Strip(p.View(80, 24)), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}

	want := `Risk: critical — explicit policy classifications.

--- CRITICAL (1) ---
   - a.critical
--- HIGH (1) ---
   ~ a.high
--- MEDIUM (1) ---
   ~ a.medium
--- LOW (1) ---
   + a.low
--- NONE (1) ---
   + a.none

Total: 5 changes  [critical: 1 | high: 1 | medium: 1 | low: 1 | none: 1]`
	if got := strings.Join(lines, "\n"); got != want {
		t.Errorf("View() =\n%s\nwant:\n%s", got, want)
	}
}

func TestHints_WhenStatusDoneWithGroups_ShouldOfferInspectAndQuit(t *testing.T) {
	p := newAnalyzedPlugin(t, lifecycleSummary("aws_instance.web"))
	hints := p.Hints()
	want := (sdk.HintSetInspect | sdk.HintSetWrap | sdk.HintSetQuit).Hints()
	if len(hints) != len(want) {
		t.Fatalf("Hints() = %v, want %v", hints, want)
	}
	for i := range want {
		if hints[i] != want[i] {
			t.Errorf("Hints()[%d] = %v, want %v", i, hints[i], want[i])
		}
	}
}

func TestSelected_WhenSet_ShouldReturnCurrentIndex(t *testing.T) {
	svc := &sdktest.MockService{}
	p := New(svc).(*Plugin)
	p.selected = 3
	if p.Selected() != 3 {
		t.Errorf("Selected() = %d, want 3", p.Selected())
	}
}

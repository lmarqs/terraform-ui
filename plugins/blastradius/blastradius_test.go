package blastradius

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

	if p.ID() != "blastradius" {
		t.Errorf("ID() = %q, want %q", p.ID(), "blastradius")
	}
	if p.Name() != "Blast Radius" {
		t.Errorf("Name() = %q, want %q", p.Name(), "Blast Radius")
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
	p.status = sdk.Status(99)

	view := p.View(80, 24)
	if view != "" {
		t.Errorf("View(invalid status) = %q, want empty", view)
	}
}

func TestCalculateImpact_GivenModuleGroup_ShouldReturnCorrectScore(t *testing.T) {
	tests := []struct {
		name  string
		group sdk.ModuleGroup
		want  ImpactScore
	}{
		{
			name: "critical risk resource",
			group: sdk.ModuleGroup{
				Changes: []sdk.PlanChange{
					{Risk: sdk.RiskCritical, Action: sdk.ActionUpdate},
				},
			},
			want: ImpactCritical,
		},
		{
			name: "high risk resource",
			group: sdk.ModuleGroup{
				Changes: []sdk.PlanChange{
					{Risk: sdk.RiskHigh, Action: sdk.ActionUpdate},
				},
			},
			want: ImpactHigh,
		},
		{
			name: "destructive with 3+ changes",
			group: sdk.ModuleGroup{
				Changes: []sdk.PlanChange{
					{Risk: sdk.RiskMedium, Action: sdk.ActionDelete},
					{Risk: sdk.RiskLow, Action: sdk.ActionCreate},
					{Risk: sdk.RiskLow, Action: sdk.ActionCreate},
				},
			},
			want: ImpactHigh,
		},
		{
			name: "medium risk",
			group: sdk.ModuleGroup{
				Changes: []sdk.PlanChange{
					{Risk: sdk.RiskMedium, Action: sdk.ActionUpdate},
				},
			},
			want: ImpactModerate,
		},
		{
			name: "3+ changes low risk",
			group: sdk.ModuleGroup{
				Changes: []sdk.PlanChange{
					{Risk: sdk.RiskLow, Action: sdk.ActionCreate},
					{Risk: sdk.RiskLow, Action: sdk.ActionCreate},
					{Risk: sdk.RiskLow, Action: sdk.ActionCreate},
				},
			},
			want: ImpactModerate,
		},
		{
			name: "minimal - 1 low risk create",
			group: sdk.ModuleGroup{
				Changes: []sdk.PlanChange{
					{Risk: sdk.RiskLow, Action: sdk.ActionCreate},
				},
			},
			want: ImpactMinimal,
		},
		{
			name: "minimal - 2 low risk",
			group: sdk.ModuleGroup{
				Changes: []sdk.PlanChange{
					{Risk: sdk.RiskLow, Action: sdk.ActionCreate},
					{Risk: sdk.RiskNone, Action: sdk.ActionCreate},
				},
			},
			want: ImpactMinimal,
		},
		{
			name: "delete then create counts as destructive",
			group: sdk.ModuleGroup{
				Changes: []sdk.PlanChange{
					{Risk: sdk.RiskMedium, Action: sdk.ActionDeleteThenCreate},
					{Risk: sdk.RiskLow, Action: sdk.ActionCreate},
					{Risk: sdk.RiskLow, Action: sdk.ActionCreate},
				},
			},
			want: ImpactHigh,
		},
		{
			name: "create then delete counts as destructive",
			group: sdk.ModuleGroup{
				Changes: []sdk.PlanChange{
					{Risk: sdk.RiskMedium, Action: sdk.ActionCreateThenDelete},
					{Risk: sdk.RiskLow, Action: sdk.ActionCreate},
					{Risk: sdk.RiskLow, Action: sdk.ActionCreate},
				},
			},
			want: ImpactHigh,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := calculateImpact(tt.group)
			if got != tt.want {
				t.Errorf("calculateImpact() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSortByImpact_WhenMultipleModules_ShouldOrderDescending(t *testing.T) {
	modules := []ModuleImpact{
		{Score: ImpactMinimal},
		{Score: ImpactCritical},
		{Score: ImpactModerate},
		{Score: ImpactHigh},
	}

	sortByImpact(modules)

	for i := 1; i < len(modules); i++ {
		if modules[i].Score > modules[i-1].Score {
			t.Errorf("sortByImpact: modules[%d].Score (%v) > modules[%d].Score (%v)", i, modules[i].Score, i-1, modules[i-1].Score)
		}
	}
}

func classifiedLow(modules []ModuleImpact) *sdk.PolicyAssessment {
	low := sdk.RiskLow
	assessment := &sdk.PolicyAssessment{Status: sdk.AssessmentComplete, OverallLevel: &low}
	for _, m := range modules {
		for _, change := range m.Group.Changes {
			assessment.Resources = append(assessment.Resources, sdk.PolicyResourceAssessment{Address: change.Resource.Address, Status: sdk.ResourceClassified, Level: &low})
		}
	}
	return assessment
}

func TestKeys_GivenNoRow_ShouldDoNothing(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status sdk.Status
		view   string
		hints  sdk.HintSet
	}{
		{"idle", sdk.StatusIdle, "Run a plan first to visualize blast radius...", sdk.HintSetQuit},
		{"loading", sdk.StatusLoading, "Loading risk assessment... 0s", sdk.HintSetBack},
		{"no modules", sdk.StatusDone, "No changes. Blast radius is zero.", sdk.HintSetQuit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := doneWith(t, nil)
			p.status = tc.status

			for _, key := range []tea.KeyMsg{keyDown, keyEnter, keyRight, keyWrap} {
				if _, cmd := p.Update(key); cmd != nil {
					t.Errorf("%s returned a command", key)
				}
				if got := ansi.Strip(p.View(80, 24)); got != tc.view {
					t.Errorf("after %s: View() = %q, want %q", key, got, tc.view)
				}
				if pos, total := p.CursorPosition(); pos != 0 || total != 0 || p.Selected() != 0 || p.SelectedModule() != nil {
					t.Errorf("after %s: CursorPosition() = (%d, %d), selected = %d, want none", key, pos, total, p.Selected())
				}
				if got, want := p.Hints(), tc.hints.Hints(); !slices.Equal(got, want) {
					t.Errorf("after %s: Hints() = %v, want %v", key, got, want)
				}
			}
		})
	}
}

func TestEnterAndI_ShouldOpenAndCloseTheChanges(t *testing.T) {
	for _, key := range []tea.KeyMsg{keyEnter, {Type: tea.KeyRunes, Runes: []rune{'i'}}} {
		t.Run(key.String(), func(t *testing.T) {
			p := doneWith(t, []ModuleImpact{{Group: sdk.ModuleGroup{Module: "module.vpc", Changes: []sdk.PlanChange{
				{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.a", Module: "module.vpc"}, Action: sdk.ActionUpdate},
				{Resource: sdk.Resource{Address: "module.vpc.aws_subnet.b", Module: "module.vpc"}, Action: sdk.ActionCreateThenDelete, IsPhantom: true},
			}}}})
			closed := ansi.Strip(p.View(80, 24))

			p.Update(key)
			open := ansi.Strip(p.View(80, 24))
			for _, want := range []string{"     ~ aws_subnet.a", "     +/- aws_subnet.b (phantom)"} {
				if strings.Contains(closed, want) || !strings.Contains(open, want) {
					t.Errorf("%q should show once the module is open:\n%s\nopen:\n%s", want, closed, open)
				}
			}

			p.Update(key)
			if got := ansi.Strip(p.View(80, 24)); got != closed {
				t.Errorf("View() after closing =\n%s\nwant:\n%s", got, closed)
			}
		})
	}
}

func TestImpactScore_ShouldBeNamedOnTheRowAndInTheSummary(t *testing.T) {
	for _, tt := range []struct {
		score   ImpactScore
		name    string
		badge   string
		summary string
	}{
		{ImpactMinimal, "minimal", "[minimal]", "Minimal blast radius  1 module(s) affected, 5 total change(s)"},
		{ImpactModerate, "moderate", "[moderate]", "Moderate blast radius  1 module(s) affected, 5 total change(s)"},
		{ImpactHigh, "high", "[HIGH]", "High blast radius  1 module(s) affected, 5 total change(s)"},
		{ImpactCritical, "critical", "[CRITICAL]", "CRITICAL BLAST RADIUS  1 module(s) affected, 5 total change(s)"},
		{ImpactScore(99), "unknown", "", "Minimal blast radius  1 module(s) affected, 5 total change(s)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := New(&sdktest.MockService{}).(*Plugin)
			p.modules, p.total = []ModuleImpact{{Score: tt.score}}, 5

			if got := tt.score.String(); got != tt.name {
				t.Errorf("String() = %q, want %q", got, tt.name)
			}
			if got := ansi.Strip(renderImpactBadge(tt.score)); got != tt.badge {
				t.Errorf("badge = %q, want %q", got, tt.badge)
			}
			if got := ansi.Strip(p.renderOverallSummary()); got != tt.summary {
				t.Errorf("summary = %q, want %q", got, tt.summary)
			}
		})
	}
}

func TestRenderActionBar_ShouldCountOnlyTheActionsOfTheModule(t *testing.T) {
	for want, summary := range map[string]sdk.ActionSummary{
		"":              {},
		"~2":            {Change: 2},
		"+1 ~1 -1 -/+1": {Add: 1, Change: 1, Destroy: 1, Replace: 1},
		"+1 ~2 -3 -/+4": {Add: 1, Change: 2, Destroy: 3, Replace: 4},
	} {
		if got := ansi.Strip(renderActionBar(summary)); got != want {
			t.Errorf("renderActionBar(%+v) = %q, want %q", summary, got, want)
		}
	}
}

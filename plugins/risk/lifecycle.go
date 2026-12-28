package risk

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// outcomeKind is where the latest Risk run stands: idle, loading, or how it ended.
type outcomeKind int

const (
	outcomeIdle outcomeKind = iota
	outcomeLoading
	outcomeInvalidThreshold
	outcomePlanFailed
	outcomePlanErrored // the plan was assessed, but holds only part of its changes
	outcomeUnusable
	outcomeDone
)

// outcome is the latest Risk run's state, decided by activation and
// acceptAssessment, with the failure line Stderr reports for it.
type outcome struct {
	kind       outcomeKind
	diagnostic string
}

// unavailable is the diagnostic line for a run that produced no usable assessment.
func unavailable(detail string) string { return "risk unavailable: " + detail }

// Busy reports that the host runs terraform plan for the pending request, which
// it does only when Risk retains no reviewed plan. Ready covers headless waiting.
func (e *Plugin) Busy() bool { return e.outcome.kind == outcomeLoading && e.summary == nil }

// Assessment returns the current assessment, or nil after invalidation.
func (e *Plugin) Assessment() *sdk.PolicyAssessment { return e.assessment }

func (e *Plugin) resetDerived() {
	e.stack.Clear()
	e.offset = 0
	e.panel.ResetScroll()
	e.timer.Stop()
	e.outcome = outcome{}
	e.assessment = nil
	e.groups, e.items = nil, nil
	e.selected = 0
}

// Cancel abandons the pending request; its late result is then ignored.
func (e *Plugin) Cancel() {
	if e.outcome.kind == outcomeLoading {
		e.timer.Stop()
		e.outcome = outcome{kind: outcomeUnusable, diagnostic: unavailable(string(sdk.ErrorCancelled))}
	}
}

func (e *Plugin) Shutdown() { e.Cancel() }

func (e *Plugin) HandlePlanInvalidated(_ sdk.PlanInvalidatedEvent) tea.Cmd {
	e.resetDerived()
	e.summary = nil
	return nil
}

func (e *Plugin) HandleContextChanged(ev sdk.ContextChangedEvent) tea.Cmd {
	if e.HandleContextChangedDefault(ev) {
		return e.HandlePlanInvalidated(sdk.PlanInvalidatedEvent{})
	}
	return nil
}

// HandlePlanCompleted retains the reviewed plan. Plan frees its directory before
// it publishes the event, so a request already running when it lands was issued
// without the plan: it is replaced by one for the completed plan.
func (e *Plugin) HandlePlanCompleted(ev sdk.PlanCompletedEvent) tea.Cmd {
	loading := e.outcome.kind == outcomeLoading
	e.resetDerived()
	e.summary = ev.Summary
	if loading {
		return e.requestAssessment()
	}
	return nil
}

func (e *Plugin) requestAssessment() tea.Cmd {
	e.outcome = outcome{kind: outcomeLoading}
	e.requested = e.GetCtx()
	var cmd tea.Cmd
	e.pending, cmd = e.requestRisk(e.summary)
	return tea.Batch(cmd, e.timer.Start())
}

// retryable reports a run that ended in a failure a new request can recover
// from. An invalid CLI threshold stays invalid, so it is not retryable.
func (e *Plugin) retryable() bool {
	return e.outcome.kind == outcomePlanFailed || e.outcome.kind == outcomeUnusable
}

// retry asks the host again for the same assessment the failed run asked for.
func (e *Plugin) retry() tea.Cmd {
	if !e.retryable() {
		return nil
	}
	e.resetDerived()
	return e.requestAssessment()
}

// HandleRiskAssessed implements sdk.RiskAssessedHandler: only the result of the
// pending request counts.
func (e *Plugin) HandleRiskAssessed(ev sdk.RiskAssessedEvent) tea.Cmd {
	if e.outcome.kind != outcomeLoading || ev.Request != e.pending {
		return nil
	}
	e.acceptAssessment(ev)
	return nil
}

func (e *Plugin) planErrored() bool { return e.summary != nil && e.summary.Errored }

func (e *Plugin) acceptAssessment(ev sdk.RiskAssessedEvent) {
	e.timer.Stop()
	if ev.Err != nil {
		e.outcome = outcome{kind: outcomePlanFailed, diagnostic: ev.Err.Error()}
		return
	}
	e.summary = ev.Summary
	assessment := ev.Assessment
	e.assessment = &assessment
	e.analyze(ev.Summary, assessment.Rows())
	if !assessment.Usable() {
		diagnostic := unavailable(failureDiagnostic(assessment, ev.Hint))
		if e.planErrored() {
			diagnostic = sdk.ErroredPlanNotice + "\n" + diagnostic
		}
		e.outcome = outcome{kind: outcomeUnusable, diagnostic: diagnostic}
		return
	}
	if e.planErrored() {
		e.outcome = outcome{kind: outcomePlanErrored, diagnostic: sdk.ErroredPlanNotice}
		return
	}
	e.outcome = outcome{kind: outcomeDone}
}

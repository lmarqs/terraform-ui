// Package riskassess runs the host's risk assessment and plan requests: it loads
// and compiles the selected policy, plans when the requester holds no summary or
// asks only for a plan, evaluates, caches and re-verifies the source.
package riskassess

import (
	"context"
	"errors"
	"slices"
	"sync"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/planreview"
	"github.com/lmarqs/terraform-ui/internal/riskpolicy"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// Evaluator assesses evidence under a compiled policy.
type Evaluator func(context.Context, riskpolicy.Policy, sdk.PolicyEvidence) sdk.PolicyAssessment

// issue holds the context the review issued a request under. It is not the
// request's own context, which also ends when its requester cancels: the result
// of a cancelled request is still dispatched.
type issue struct {
	ctx context.Context
}

// Stale reports whether the review was invalidated since the request.
func (i issue) Stale() bool {
	return i.ctx.Err() != nil
}

// Result is the message a request's Cmd produces. Dispatch Event only while the
// result is not Stale.
type Result struct {
	issue
	Event sdk.RiskAssessedEvent
}

// PlanResult is the message a plan request's Cmd produces. Dispatch Event only
// while the result is not Stale.
type PlanResult struct {
	issue
	Event sdk.PlanFetchedEvent
}

// Coordinator is shared by App copies. Request, RequestPlan, Cancel and
// CancelPlans run only on the Update loop; request Cmds run concurrently and
// share only the cache.
//
// The review numbers every request, and the request's context derives from the
// one the review issues with the number, so an invalidation cancels it. Each
// requester holds at most one pending request context, which covers both the
// host-run plan and the policy evaluation.
type Coordinator struct {
	cfg      config.Config
	cache    cache
	review   *planreview.Review
	requests map[string]pending
	shared   sharedPlan
	// planFiles holds the sdk.PlanFile of every host-run plan that has not returned.
	planFiles sync.Map

	// assess and compile are replaced only by this package's tests.
	assess  Evaluator
	compile func(context.Context, riskpolicy.Snapshot) riskpolicy.Policy
}

// pending is a requester's latest request.
type pending struct {
	cancel   context.CancelFunc
	planOnly bool
}

// sharedPlan is the host-run plan that requests of the same Context wait for together.
type sharedPlan struct {
	mu  sync.Mutex
	run *planRun
}

type planRun struct {
	current *sdk.Context
	ctx     context.Context // of the review: an invalidation ends it, too
	stop    context.CancelFunc
	waiting []context.Context // the requests that asked for it
	done    chan struct{}
	summary *sdk.PlanSummary
	err     error
}

func (r *planRun) wanted() bool {
	return r.ctx.Err() == nil && slices.ContainsFunc(r.waiting, func(ctx context.Context) bool { return ctx.Err() == nil })
}

// join returns the plan that runs for current, or a new one that its caller has to run.
// It stops when no request waits for it any more.
func (s *sharedPlan) join(ctx, issued context.Context, current *sdk.Context) (run *planRun, starts bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if starts = s.run == nil || s.run.current != current || !s.run.wanted(); starts {
		runCtx, stop := context.WithCancel(issued)
		s.run = &planRun{current: current, ctx: runCtx, stop: stop, done: make(chan struct{})}
	}
	run = s.run
	run.waiting = append(run.waiting, ctx)
	context.AfterFunc(ctx, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if !run.wanted() {
			run.stop()
		}
	})
	return run, starts
}

// New returns a Coordinator that reads the policy selection from
// cfg and issues its requests from review.
func New(cfg config.Config, review *planreview.Review) *Coordinator {
	return &Coordinator{cfg: cfg, review: review, requests: map[string]pending{}, assess: assessPolicy, compile: riskpolicy.Compile}
}

func assessPolicy(ctx context.Context, policy riskpolicy.Policy, evidence sdk.PolicyEvidence) sdk.PolicyAssessment {
	return policy.Assess(ctx, evidence)
}

type cacheKey struct {
	current   *sdk.Context
	planID    string
	selection config.RiskPolicySelection
	digest    string
}

// cache holds one result; concurrent evaluations may finish in either order,
// but their captured Context identities never share a key.
type cache struct {
	mu     sync.Mutex
	key    cacheKey
	result sdk.PolicyAssessment
}

func evidenceOf(summary *sdk.PlanSummary) sdk.PolicyEvidence {
	if summary != nil && summary.PolicyEvidence != nil {
		return *summary.PolicyEvidence
	}
	return sdk.PolicyEvidence{ErrorCode: sdk.ErrorInputIncomplete}
}

func (c *Coordinator) key(current *sdk.Context, summary *sdk.PlanSummary, selection config.RiskPolicySelection, digest string) cacheKey {
	return cacheKey{current: current, planID: evidenceOf(summary).PlanID, selection: selection, digest: digest}
}

// cached returns the stored result for key unless ctx is already done.
func (c *Coordinator) cached(ctx context.Context, key cacheKey) (sdk.PolicyAssessment, bool) {
	if ctx.Err() != nil {
		return sdk.PolicyAssessment{}, false
	}
	c.cache.mu.Lock()
	defer c.cache.mu.Unlock()
	return c.cache.result, c.cache.key == key
}

// Cancel ends requester's pending request. Its result is still dispatched, and
// the requester ignores it by AssessmentID.
func (c *Coordinator) Cancel(requester string) {
	if request, ok := c.requests[requester]; ok {
		request.cancel()
		delete(c.requests, requester)
	}
}

// CancelPlans ends every pending RequestPlan request, for a completed plan that
// gives its requesters what they asked for. Assessment requests keep running.
func (c *Coordinator) CancelPlans() {
	for requester, request := range c.requests {
		if request.planOnly {
			c.Cancel(requester)
		}
	}
}

// Shutdown removes the plan files of the host-run plans that have not returned: the
// program can end before they do.
func (c *Coordinator) Shutdown() {
	c.planFiles.Range(func(file, _ any) bool {
		file.(sdk.PlanFile).Cleanup()
		return true
	})
}

// start cancels requester's previous request and opens the context of its new
// one, returning the request's number and what tells whether it went stale.
func (c *Coordinator) start(requester string, planOnly bool) (sdk.AssessmentID, issue, context.Context, context.CancelFunc) {
	c.Cancel(requester)
	number, issued := c.review.Issue()
	ctx, cancel := context.WithCancel(issued)
	c.requests[requester] = pending{cancel: cancel, planOnly: planOnly}
	return number, issue{issued}, ctx, cancel
}

// RequestPlan plans current for requester and loads no policy. It cancels
// requester's previous request.
func (c *Coordinator) RequestPlan(requester string, current *sdk.Context) (sdk.PlanRequestID, tea.Cmd) {
	number, issued, ctx, cancel := c.start(requester, true)
	id := sdk.PlanRequestID(number)
	return id, func() tea.Msg {
		defer cancel()
		summary, err := c.hostPlan(ctx, issued.ctx, current)
		return PlanResult{issue: issued, Event: sdk.PlanFetchedEvent{Request: id, Summary: summary, Err: err}}
	}
}

// Request assesses summary for requester under the policy current selects; a
// nil summary plans current first. It cancels requester's previous request.
func (c *Coordinator) Request(requester string, current *sdk.Context, summary *sdk.PlanSummary) (sdk.AssessmentID, tea.Cmd) {
	id, issued, ctx, cancel := c.start(requester, false)
	return id, func() tea.Msg {
		defer cancel()
		event := c.run(ctx, issued.ctx, current, summary)
		event.Request = id
		return Result{issue: issued, Event: event}
	}
}

// run loads the policy at every call and compiles it before any plan, so a broken policy never runs Terraform.
// A cached assessment for a given summary needs only the loaded source's digest, so it skips the compile.
func (c *Coordinator) run(ctx, issued context.Context, current *sdk.Context, summary *sdk.PlanSummary) sdk.RiskAssessedEvent {
	event := sdk.RiskAssessedEvent{Summary: summary}
	selection, snapshot, failure := c.loadPolicy(current)
	if failure != "" {
		event.Summary = suppliedOrSeeded(summary, current)
		event.Assessment = unavailable(failure)
		return event
	}
	if summary != nil {
		if result, ok := c.cached(ctx, c.key(current, summary, selection, snapshot.Digest())); ok {
			event.Assessment = result
			return event
		}
	}
	policy := c.compile(ctx, snapshot)
	if summary == nil {
		if !policy.Compiled() {
			event.Summary = suppliedOrSeeded(summary, current)
			event.Assessment = c.assess(ctx, policy, sdk.PolicyEvidence{})
			return event
		}
		event.Summary, event.Err = c.hostPlan(ctx, issued, current)
		if event.Err != nil {
			return event
		}
	}
	event.Assessment = c.evaluate(ctx, current, event.Summary, selection, policy)
	return event
}

// seededPlanner is a Service that may hold a plan loaded with -plan. SeededPlan returns
// it, or nil, and never starts terraform.
type seededPlanner interface {
	SeededPlan() *sdk.PlanSummary
}

// suppliedOrSeeded is the plan a policy failure is reported with: a loaded plan may
// have failed itself, which its reader must learn too.
func suppliedOrSeeded(summary *sdk.PlanSummary, current *sdk.Context) *sdk.PlanSummary {
	if service, ok := current.Service.(seededPlanner); ok && summary == nil {
		return service.SeededPlan()
	}
	return summary
}

// hostPlan returns the plan of current for the request of ctx.
func (c *Coordinator) hostPlan(ctx, issued context.Context, current *sdk.Context) (*sdk.PlanSummary, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	run, starts := c.shared.join(ctx, issued, current)
	if starts {
		run.summary, run.err = c.plan(run.ctx, current)
		close(run.done)
	}
	<-run.done
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return run.summary, run.err
}

func (c *Coordinator) plan(ctx context.Context, current *sdk.Context) (*sdk.PlanSummary, error) {
	file, err := sdk.NewTempPlanFile()
	if err != nil {
		return nil, err
	}
	c.planFiles.Store(file, nil)
	defer func() {
		file.Cleanup()
		c.planFiles.Delete(file)
	}()
	opts := current.PlanOptions()
	opts.PlanFile = file.Path()
	summary, err := current.Service.Plan(ctx, opts)
	if err != nil {
		return nil, err // drops the summary of a plan that could not be read
	}
	return summary, nil
}

func unavailable(code sdk.ErrorCode) sdk.PolicyAssessment {
	return sdk.PolicyAssessment{Status: sdk.AssessmentUnavailable, ErrorCode: code}
}

// errorCode keeps a failure visible as a code even when err carries none.
func errorCode(err error, fallback sdk.ErrorCode) sdk.ErrorCode {
	var code sdk.ErrorCode
	if errors.As(err, &code) && code != "" {
		return code
	}
	return fallback
}

func (c *Coordinator) loadPolicy(current *sdk.Context) (config.RiskPolicySelection, riskpolicy.Snapshot, sdk.ErrorCode) {
	selection, err := config.ResolveRiskPolicy(c.cfg.Dir, current.WorkingDir, current.Workspace.String())
	if err != nil {
		return config.RiskPolicySelection{}, riskpolicy.Snapshot{}, errorCode(err, sdk.ErrorConfigurationInvalid)
	}
	snapshot, err := riskpolicy.LoadSource(selection, riskpolicy.BuiltinModules())
	if err != nil {
		return config.RiskPolicySelection{}, riskpolicy.Snapshot{}, errorCode(err, sdk.ErrorSourceUnreadable)
	}
	return selection, snapshot, ""
}

// evaluate publishes a result only when the source it was computed from is still the one selected.
func (c *Coordinator) evaluate(ctx context.Context, current *sdk.Context, summary *sdk.PlanSummary, selection config.RiskPolicySelection, policy riskpolicy.Policy) sdk.PolicyAssessment {
	snapshot := policy.Snapshot()
	key := c.key(current, summary, selection, snapshot.Digest())
	if result, ok := c.cached(ctx, key); ok {
		return result
	}
	result := c.assess(ctx, policy, evidenceOf(summary))
	if ctx.Err() != nil {
		return result
	}
	next, err := config.ResolveRiskPolicy(c.cfg.Dir, current.WorkingDir, current.Workspace.String())
	if err != nil {
		return unavailable(sdk.ErrorSourceChanged)
	}
	verified, err := riskpolicy.LoadSource(next, riskpolicy.BuiltinModules())
	if err != nil || next != selection || verified.Digest() != snapshot.Digest() {
		return unavailable(sdk.ErrorSourceChanged)
	}
	// Only a usable assessment is cached: a retry after a partial or unavailable one must evaluate again.
	if result.Usable() {
		c.cache.mu.Lock()
		c.cache.key, c.cache.result = key, result
		c.cache.mu.Unlock()
	}
	return result
}

// Package riskassess runs the host's risk assessment and plan requests: it loads
// and compiles the selected policy, plans when the requester holds no summary or
// asks only for a plan, evaluates, caches and re-verifies the source, and tells
// which finished requests are still current.
package riskassess

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/lmarqs/terraform-ui/internal/config"
	"github.com/lmarqs/terraform-ui/internal/riskpolicy"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

// Evaluator assesses evidence under a compiled policy.
type Evaluator func(context.Context, riskpolicy.Policy, sdk.PolicyEvidence) sdk.PolicyAssessment

// Result is the message a request's Cmd produces. Dispatch Event only while
// Current reports the request current.
type Result struct {
	generation uint64
	Event      sdk.RiskAssessedEvent
}

// PlanResult is the message a plan request's Cmd produces. Dispatch Event only
// while PlanCurrent reports the request current.
type PlanResult struct {
	generation uint64
	Event      sdk.PlanFetchedEvent
}

// Coordinator is shared by App copies. Request, RequestPlan, Cancel, CancelPlans,
// Advance, Current and PlanCurrent run only on the Update loop; request Cmds run
// concurrently and share only the cache.
//
// Every request made since the last Advance shares one generation, and its
// context derives from that generation's context. Each requester holds at most
// one pending request context, which covers both the host-run plan and the
// policy evaluation.
type Coordinator struct {
	cfg   config.Config
	cache cache

	generation uint64
	ctx        context.Context
	cancel     context.CancelFunc
	issued     uint64
	requests   map[string]pending

	// assess and compile are replaced only by this package's tests.
	assess  Evaluator
	compile func(context.Context, riskpolicy.Snapshot) riskpolicy.Policy
}

// pending is a requester's latest request.
type pending struct {
	cancel   context.CancelFunc
	planOnly bool
}

// New returns a Coordinator reading policy selection and risk settings from cfg.
func New(cfg config.Config) *Coordinator {
	return &Coordinator{cfg: cfg, requests: map[string]pending{}, assess: assessPolicy, compile: riskpolicy.Compile}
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

// Advance cancels every request issued so far and makes their results stale,
// for a plan invalidation or a Context change other than a plan's own unpin.
func (c *Coordinator) Advance() {
	for requester := range c.requests {
		c.Cancel(requester)
	}
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
	c.generation++
}

// Next is the ID the next request receives; every later request's ID is at
// least Next.
func (c *Coordinator) Next() sdk.AssessmentID {
	return sdk.AssessmentID(c.issued + 1)
}

// Current reports whether r belongs to a request issued since the last Advance.
func (c *Coordinator) Current(r Result) bool {
	return r.generation == c.generation
}

// PlanCurrent reports whether r belongs to a request issued since the last Advance.
func (c *Coordinator) PlanCurrent(r PlanResult) bool {
	return r.generation == c.generation
}

// start cancels requester's previous request and opens the context of its new
// one, returning the request's number and generation.
func (c *Coordinator) start(requester string, planOnly bool) (context.Context, context.CancelFunc, uint64, uint64) {
	if c.cancel == nil {
		c.ctx, c.cancel = context.WithCancel(context.Background())
	}
	c.Cancel(requester)
	ctx, cancel := context.WithCancel(c.ctx)
	c.requests[requester] = pending{cancel: cancel, planOnly: planOnly}
	c.issued++
	return ctx, cancel, c.issued, c.generation
}

// RequestPlan plans current for requester with Plan's default targets and loads
// no policy. It cancels requester's previous request.
func (c *Coordinator) RequestPlan(requester string, current *sdk.Context) (sdk.PlanRequestID, tea.Cmd) {
	ctx, cancel, issued, generation := c.start(requester, true)
	id := sdk.PlanRequestID(issued)
	return id, func() tea.Msg {
		defer cancel()
		summary, err := hostPlan(ctx, current, c.cfg.PlanTargets())
		return PlanResult{generation: generation, Event: sdk.PlanFetchedEvent{Request: id, Summary: summary, Err: err}}
	}
}

// Request assesses summary for requester under the policy current selects; a
// nil summary plans current first. It cancels requester's previous request.
func (c *Coordinator) Request(requester string, current *sdk.Context, summary *sdk.PlanSummary) (sdk.AssessmentID, tea.Cmd) {
	ctx, cancel, issued, generation := c.start(requester, false)
	id := sdk.AssessmentID(issued)
	return id, func() tea.Msg {
		defer cancel()
		event := c.run(ctx, current, summary)
		event.Request = id
		return Result{generation: generation, Event: event}
	}
}

// run loads the policy at every call and compiles it before any plan, so a broken policy never runs Terraform.
// A cached assessment for a given summary needs only the loaded source's digest, so it skips the compile.
func (c *Coordinator) run(ctx context.Context, current *sdk.Context, summary *sdk.PlanSummary) sdk.RiskAssessedEvent {
	event := sdk.RiskAssessedEvent{Summary: summary}
	selection, snapshot, failure := c.loadPolicy(current)
	if failure != "" {
		event.Assessment = unavailable(failure)
		event.Hint = sdk.DiagnosticHint(sdk.RiskSettingsError(c.cfg.Plugins["risk"].Options))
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
			event.Assessment = c.assess(ctx, policy, sdk.PolicyEvidence{})
			return event
		}
		event.Summary, event.Err = hostPlan(ctx, current, c.cfg.PlanTargets())
		if event.Err != nil {
			return event
		}
	}
	event.Assessment = c.evaluate(ctx, current, event.Summary, selection, policy)
	return event
}

func hostPlan(ctx context.Context, current *sdk.Context, defaultTargets []string) (*sdk.PlanSummary, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "tfui-plan-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	opts := current.PlanOptions().WithDefaultTargets(defaultTargets)
	opts.PlanFile = filepath.Join(dir, "plan.tfplan")
	summary, err := current.Service.Plan(ctx, opts)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return summary, err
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
	if err := sdk.RiskSettingsError(c.cfg.Plugins["risk"].Options); err != nil {
		return config.RiskPolicySelection{}, riskpolicy.Snapshot{}, sdk.ErrorConfigurationInvalid
	}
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

package terraform

import (
	"fmt"
	"os"
	"sync"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

type sourceKind int

const (
	sourceNone sourceKind = iota
	sourceFile
	sourceStdin
	sourceExec
)

type cacheSource struct {
	kind     sourceKind
	filePath string
	data     []byte
}

// ServiceCache is a typed, thread-safe cache for terraform service data.
type ServiceCache struct {
	mu          sync.RWMutex
	plan        *sdk.PlanSummary
	planSource  cacheSource
	resources   []sdk.Resource
	state       *tfjson.State
	stateSource cacheSource
	version     uint64 // counts the invalidations of the state
}

// NewServiceCache returns an empty ServiceCache.
func NewServiceCache() *ServiceCache {
	return &ServiceCache{}
}

// SeedPlan seeds the cache from the bytes of stdin, or from the file at filePath when
// stdin is nil.
func (c *ServiceCache) SeedPlan(filePath string, stdin []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if stdin != nil {
		plan, err := loadPreseededPlan(stdin)
		if err != nil {
			return err
		}
		c.plan = plan
		c.planSource = cacheSource{kind: sourceStdin, data: stdin}
		return nil
	}

	plan, raw, err := readPlanFile(filePath)
	if err != nil {
		return err
	}
	c.plan = plan
	c.planSource = cacheSource{kind: sourceFile, filePath: filePath, data: raw}
	return nil
}

// SeedState seeds the cache from the bytes of stdin, or from the file at filePath when
// stdin is nil.
func (c *ServiceCache) SeedState(filePath string, stdin []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if stdin != nil {
		resources, state, err := LoadState(stdin)
		if err != nil {
			return err
		}
		c.resources = resources
		c.state = state
		c.stateSource = cacheSource{kind: sourceStdin, data: stdin}
		return nil
	}

	resources, state, err := readStateFile(filePath)
	if err != nil {
		return err
	}
	c.resources = resources
	c.state = state
	c.stateSource = cacheSource{kind: sourceFile, filePath: filePath}
	return nil
}

func readStateFile(path string) ([]sdk.Resource, *tfjson.State, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("reading state file: %w", err)
	}
	return LoadState(raw)
}

// GetPlan returns the cached plan or (nil, false) if not available.
func (c *ServiceCache) GetPlan() (*sdk.PlanSummary, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.planSource.kind == sourceNone {
		return nil, false
	}
	return c.plan, c.plan != nil
}

// SeededPlan returns the plan seeded from a file or stdin, with ok false when
// there is none. A file is read again when reread is set; stdin cannot be.
// A read or parse error comes back with ok true and no plan: the cached plan is
// dropped so nothing keeps serving it, and the file stays the source. A file
// source without a plan is read again even when reread is not set, so a -plan
// session never falls through to running terraform plan.
func (c *ServiceCache) SeededPlan(reread bool) (*sdk.PlanSummary, bool, error) {
	plan, _, ok, err := c.SeededPlanJSON(reread)
	return plan, ok, err
}

// SeededPlanJSON is SeededPlan with the bytes the plan was parsed from. They are
// the cache's own: the caller must not change them.
func (c *ServiceCache) SeededPlanJSON(reread bool) (*sdk.PlanSummary, []byte, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var err error
	if c.planSource.kind == sourceFile && (reread || c.plan == nil) {
		err = c.rereadPlanFile()
	}
	return c.plan, c.planSource.data, c.planSource.kind != sourceNone, err
}

// rereadPlanFile replaces the plan and its bytes together; a failure drops both.
func (c *ServiceCache) rereadPlanFile() error {
	plan, data, err := readPlanFile(c.planSource.filePath)
	c.plan, c.planSource.data = plan, data
	return err
}

func readPlanFile(path string) (*sdk.PlanSummary, []byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("reading plan file: %w", err)
	}
	plan, err := loadPreseededPlan(raw)
	if err != nil {
		return nil, nil, err
	}
	return plan, raw, nil
}

func loadPreseededPlan(data []byte) (*sdk.PlanSummary, error) {
	plan, err := LoadPlan(data)
	if err != nil {
		return nil, err
	}
	plan.Preseeded = true
	return plan, nil
}

// PlanSnapshot reports whether the plan was seeded from stdin and so cannot be read again.
func (c *ServiceCache) PlanSnapshot() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.planSource.kind == sourceStdin
}

// PlanSeeded reports whether the plan comes from a file or stdin, also after a
// failed re-read of the file.
func (c *ServiceCache) PlanSeeded() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.planSource.kind != sourceNone
}

// State returns the state and the list of its resources, with ok false when there is none
// and terraform has to be asked. An invalidated file is read again here. Its read or parse
// error comes back with ok true and no state, so a -state session never falls through to
// the live state, and the next call reads the file again.
func (c *ServiceCache) State() (resources []sdk.Resource, state *tfjson.State, ok bool, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stateSource.kind == sourceFile && c.state == nil {
		c.resources, c.state, err = readStateFile(c.stateSource.filePath)
	}
	return c.resources, c.state, c.stateSource.kind != sourceNone, err
}

// StateVersion tells SetState when terraform was asked for the state.
func (c *ServiceCache) StateVersion() uint64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.version
}

// SetState stores resources and state from execution, setting sourceExec. asked is the
// StateVersion from before terraform ran: a state that a change overtook is not stored.
func (c *ServiceCache) SetState(asked uint64, resources []sdk.Resource, state *tfjson.State) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if asked != c.version {
		return
	}
	c.resources = resources
	c.state = state
	c.stateSource = cacheSource{kind: sourceExec}
}

// InvalidateAll clears exec-sourced data, has file-sourced data read again, and
// leaves stdin-sourced data unchanged.
func (c *ServiceCache) InvalidateAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.invalidatePlan()
	c.invalidateState()
}

// InvalidateState is InvalidateAll for the state alone.
func (c *ServiceCache) InvalidateState() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.invalidateState()
}

func (c *ServiceCache) invalidatePlan() {
	switch c.planSource.kind {
	case sourceFile:
		// On error the plan is nil and the file stays the source: SeededPlan then
		// re-reads it and reports the error instead of running terraform plan.
		_ = c.rereadPlanFile()
	case sourceStdin:
		// stdin data is immutable, cannot re-read
	case sourceNone:
		// nothing to do
	}
}

func (c *ServiceCache) invalidateState() {
	c.version++
	switch c.stateSource.kind {
	case sourceExec:
		c.resources = nil
		c.state = nil
		c.stateSource = cacheSource{kind: sourceNone}
	case sourceFile:
		c.resources = nil
		c.state = nil
	case sourceStdin:
		// stdin data is immutable, cannot re-read
	case sourceNone:
		// nothing to do
	}
}

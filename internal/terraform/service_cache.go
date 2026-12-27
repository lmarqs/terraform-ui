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
}

// NewServiceCache returns an empty ServiceCache.
func NewServiceCache() *ServiceCache {
	return &ServiceCache{}
}

// SeedPlan seeds the cache from a file path OR raw bytes (stdin).
// If filePath != "", reads the file and sets sourceFile.
// If data != nil, uses data and sets sourceStdin.
// File takes precedence if both are provided.
func (c *ServiceCache) SeedPlan(filePath string, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if filePath != "" {
		plan, raw, err := readPlanFile(filePath)
		if err != nil {
			return err
		}
		c.plan = plan
		c.planSource = cacheSource{kind: sourceFile, filePath: filePath, data: raw}
		return nil
	}

	if data != nil {
		plan, err := loadPreseededPlan(data)
		if err != nil {
			return err
		}
		c.plan = plan
		c.planSource = cacheSource{kind: sourceStdin, data: data}
		return nil
	}

	return nil
}

// SeedState seeds the cache from a file path OR raw bytes (stdin).
// If filePath != "", reads the file and sets sourceFile.
// If data != nil, uses data and sets sourceStdin.
// File takes precedence if both are provided.
func (c *ServiceCache) SeedState(filePath string, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if filePath != "" {
		raw, err := os.ReadFile(filePath)
		if err != nil {
			return fmt.Errorf("reading state file: %w", err)
		}
		resources, state, err := LoadState(raw)
		if err != nil {
			return err
		}
		c.resources = resources
		c.state = state
		c.stateSource = cacheSource{kind: sourceFile, filePath: filePath}
		return nil
	}

	if data != nil {
		resources, state, err := LoadState(data)
		if err != nil {
			return err
		}
		c.resources = resources
		c.state = state
		c.stateSource = cacheSource{kind: sourceStdin, data: data}
		return nil
	}

	return nil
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
	plan, _, ok, err := c.seeded(reread)
	return plan, ok, err
}

// SeededPlanJSON is SeededPlan for the bytes the plan was parsed from. They are
// the cache's own: the caller must not change them.
func (c *ServiceCache) SeededPlanJSON(reread bool) ([]byte, bool, error) {
	_, data, ok, err := c.seeded(reread)
	return data, ok, err
}

func (c *ServiceCache) seeded(reread bool) (*sdk.PlanSummary, []byte, bool, error) {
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

// GetResources returns the cached resources or (nil, false) if not available.
func (c *ServiceCache) GetResources() ([]sdk.Resource, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.stateSource.kind == sourceNone {
		return nil, false
	}
	return c.resources, c.resources != nil
}

// GetState returns the cached tfjson.State or (nil, false) if not available.
func (c *ServiceCache) GetState() (*tfjson.State, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.stateSource.kind == sourceNone {
		return nil, false
	}
	return c.state, c.state != nil
}

// SetState stores resources and state from execution, setting sourceExec.
func (c *ServiceCache) SetState(resources []sdk.Resource, state *tfjson.State) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.resources = resources
	c.state = state
	c.stateSource = cacheSource{kind: sourceExec}
}

// InvalidateAll clears exec-sourced data, re-reads file-sourced data, and
// leaves stdin-sourced data unchanged.
func (c *ServiceCache) InvalidateAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.invalidatePlan()
	c.invalidateState()
}

// InvalidateState clears/re-reads only state data, leaving plan unchanged.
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
	switch c.stateSource.kind {
	case sourceExec:
		c.resources = nil
		c.state = nil
		c.stateSource = cacheSource{kind: sourceNone}
	case sourceFile:
		raw, err := os.ReadFile(c.stateSource.filePath)
		if err != nil {
			c.resources = nil
			c.state = nil
			c.stateSource = cacheSource{kind: sourceNone}
			return
		}
		resources, state, err := LoadState(raw)
		if err != nil {
			c.resources = nil
			c.state = nil
			c.stateSource = cacheSource{kind: sourceNone}
			return
		}
		c.resources = resources
		c.state = state
	case sourceStdin:
		// stdin data is immutable, cannot re-read
	case sourceNone:
		// nothing to do
	}
}

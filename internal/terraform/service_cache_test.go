package terraform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

const minimalPlanJSON = `{
  "format_version": "1.0",
  "terraform_version": "1.5.0",
  "planned_values": {},
  "resource_changes": [
    {
      "address": "null_resource.test",
      "type": "null_resource",
      "name": "test",
      "provider_name": "registry.terraform.io/hashicorp/null",
      "change": {
        "actions": ["create"],
        "before": null,
        "after": {},
        "after_unknown": {},
        "before_sensitive": false,
        "after_sensitive": false
      }
    }
  ]
}`

const minimalStateJSON = `{
  "format_version": "1.0",
  "values": {
    "root_module": {
      "resources": [
        {
          "address": "null_resource.test",
          "type": "null_resource",
          "name": "test",
          "provider_name": "registry.terraform.io/hashicorp/null",
          "values": {},
          "sensitive_values": {}
        }
      ]
    }
  }
}`

func TestNewServiceCache_WhenCreated_ShouldReturnEmptyCache(t *testing.T) {
	c := NewServiceCache()
	if c == nil {
		t.Fatal("NewServiceCache() returned nil")
	}

	t.Run("ShouldReturnNilForGetPlan", func(t *testing.T) {
		plan, ok := c.GetPlan()
		if ok {
			t.Error("GetPlan() ok = true, want false")
		}
		if plan != nil {
			t.Errorf("GetPlan() = %v, want nil", plan)
		}
	})

	t.Run("ShouldReturnNilForGetResources", func(t *testing.T) {
		resources, ok := c.GetResources()
		if ok {
			t.Error("GetResources() ok = true, want false")
		}
		if resources != nil {
			t.Errorf("GetResources() = %v, want nil", resources)
		}
	})

	t.Run("ShouldReturnNilForGetState", func(t *testing.T) {
		state, ok := c.GetState()
		if ok {
			t.Error("GetState() ok = true, want false")
		}
		if state != nil {
			t.Errorf("GetState() = %v, want nil", state)
		}
	})

	t.Run("ShouldReturnNilForGetOutputs", func(t *testing.T) {
		outputs, ok := c.GetOutputs()
		if ok {
			t.Error("GetOutputs() ok = true, want false")
		}
		if outputs != nil {
			t.Errorf("GetOutputs() = %v, want nil", outputs)
		}
	})

	t.Run("ShouldReturnNilForGetDiagnostics", func(t *testing.T) {
		diagnostics, ok := c.GetDiagnostics()
		if ok {
			t.Error("GetDiagnostics() ok = true, want false")
		}
		if diagnostics != nil {
			t.Errorf("GetDiagnostics() = %v, want nil", diagnostics)
		}
	})

	t.Run("ShouldReturnNilForGetWorkspaces", func(t *testing.T) {
		workspaces, ok := c.GetWorkspaces()
		if ok {
			t.Error("GetWorkspaces() ok = true, want false")
		}
		if workspaces != nil {
			t.Errorf("GetWorkspaces() = %v, want nil", workspaces)
		}
	})
}

func TestServiceCache_WhenSeedPlanFromFile_ShouldCachePlan(t *testing.T) {
	dir := t.TempDir()
	planFile := filepath.Join(dir, "plan.json")
	if err := os.WriteFile(planFile, []byte(minimalPlanJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	c := NewServiceCache()
	err := c.SeedPlan(planFile, nil)
	if err != nil {
		t.Fatalf("SeedPlan() error = %v", err)
	}

	t.Run("ShouldReturnCachedPlan", func(t *testing.T) {
		plan, ok := c.GetPlan()
		if !ok {
			t.Fatal("GetPlan() ok = false, want true")
		}
		if plan == nil {
			t.Fatal("GetPlan() returned nil plan")
		}
		if plan.ToCreate != 1 {
			t.Errorf("plan.ToCreate = %d, want 1", plan.ToCreate)
		}
	})

	t.Run("ShouldSetSourceFile", func(t *testing.T) {
		if c.planSource.kind != sourceFile {
			t.Errorf("planSource.kind = %v, want sourceFile", c.planSource.kind)
		}
		if c.planSource.filePath != planFile {
			t.Errorf("planSource.filePath = %q, want %q", c.planSource.filePath, planFile)
		}
	})
}

func TestServiceCache_WhenSeedPlanFromBytes_ShouldCachePlan(t *testing.T) {
	c := NewServiceCache()
	err := c.SeedPlan("", []byte(minimalPlanJSON))
	if err != nil {
		t.Fatalf("SeedPlan() error = %v", err)
	}

	t.Run("ShouldReturnCachedPlan", func(t *testing.T) {
		plan, ok := c.GetPlan()
		if !ok {
			t.Fatal("GetPlan() ok = false, want true")
		}
		if plan == nil {
			t.Fatal("GetPlan() returned nil plan")
		}
		if plan.ToCreate != 1 {
			t.Errorf("plan.ToCreate = %d, want 1", plan.ToCreate)
		}
	})

	t.Run("ShouldSetSourceStdin", func(t *testing.T) {
		if c.planSource.kind != sourceStdin {
			t.Errorf("planSource.kind = %v, want sourceStdin", c.planSource.kind)
		}
		if c.planSource.data == nil {
			t.Error("planSource.data = nil, want non-nil")
		}
	})
}

func TestServiceCache_WhenSeedPlanWithInvalidJSON_ShouldReturnError(t *testing.T) {
	c := NewServiceCache()
	err := c.SeedPlan("", []byte(`not json`))
	if err == nil {
		t.Error("SeedPlan() with invalid JSON: want error")
	}

	plan, ok := c.GetPlan()
	if ok {
		t.Error("GetPlan() after failed seed: ok = true, want false")
	}
	if plan != nil {
		t.Errorf("GetPlan() after failed seed = %v, want nil", plan)
	}
}

func TestServiceCache_WhenSeedPlanFromNonexistentFile_ShouldReturnError(t *testing.T) {
	c := NewServiceCache()
	err := c.SeedPlan("/nonexistent/path/plan.json", nil)
	if err == nil {
		t.Error("SeedPlan() with missing file: want error")
	}
}

func TestServiceCache_WhenSeedStateFromFile_ShouldCacheState(t *testing.T) {
	dir := t.TempDir()
	stateFile := filepath.Join(dir, "state.json")
	if err := os.WriteFile(stateFile, []byte(minimalStateJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	c := NewServiceCache()
	err := c.SeedState(stateFile, nil)
	if err != nil {
		t.Fatalf("SeedState() error = %v", err)
	}

	t.Run("ShouldReturnCachedResources", func(t *testing.T) {
		resources, ok := c.GetResources()
		if !ok {
			t.Fatal("GetResources() ok = false, want true")
		}
		if len(resources) != 1 {
			t.Fatalf("len(resources) = %d, want 1", len(resources))
		}
		if resources[0].Address != "null_resource.test" {
			t.Errorf("resources[0].Address = %q, want %q", resources[0].Address, "null_resource.test")
		}
	})

	t.Run("ShouldReturnCachedState", func(t *testing.T) {
		state, ok := c.GetState()
		if !ok {
			t.Fatal("GetState() ok = false, want true")
		}
		if state == nil {
			t.Fatal("GetState() returned nil")
		}
		if state.Values == nil {
			t.Fatal("state.Values = nil, want non-nil")
		}
	})

	t.Run("ShouldSetSourceFile", func(t *testing.T) {
		if c.stateSource.kind != sourceFile {
			t.Errorf("stateSource.kind = %v, want sourceFile", c.stateSource.kind)
		}
		if c.stateSource.filePath != stateFile {
			t.Errorf("stateSource.filePath = %q, want %q", c.stateSource.filePath, stateFile)
		}
	})
}

func TestServiceCache_WhenSeedStateFromBytes_ShouldCacheState(t *testing.T) {
	c := NewServiceCache()
	err := c.SeedState("", []byte(minimalStateJSON))
	if err != nil {
		t.Fatalf("SeedState() error = %v", err)
	}

	t.Run("ShouldReturnCachedResources", func(t *testing.T) {
		resources, ok := c.GetResources()
		if !ok {
			t.Fatal("GetResources() ok = false, want true")
		}
		if len(resources) != 1 {
			t.Fatalf("len(resources) = %d, want 1", len(resources))
		}
	})

	t.Run("ShouldReturnCachedState", func(t *testing.T) {
		state, ok := c.GetState()
		if !ok {
			t.Fatal("GetState() ok = false, want true")
		}
		if state == nil {
			t.Fatal("GetState() returned nil")
		}
	})

	t.Run("ShouldSetSourceStdin", func(t *testing.T) {
		if c.stateSource.kind != sourceStdin {
			t.Errorf("stateSource.kind = %v, want sourceStdin", c.stateSource.kind)
		}
		if c.stateSource.data == nil {
			t.Error("stateSource.data = nil, want non-nil")
		}
	})
}

func TestServiceCache_WhenSeedStateWithInvalidJSON_ShouldReturnError(t *testing.T) {
	c := NewServiceCache()
	err := c.SeedState("", []byte(`{broken`))
	if err == nil {
		t.Error("SeedState() with invalid JSON: want error")
	}

	resources, ok := c.GetResources()
	if ok {
		t.Error("GetResources() after failed seed: ok = true, want false")
	}
	if resources != nil {
		t.Errorf("GetResources() after failed seed = %v, want nil", resources)
	}
}

func TestServiceCache_WhenSeedStateFromNonexistentFile_ShouldReturnError(t *testing.T) {
	c := NewServiceCache()
	err := c.SeedState("/nonexistent/path/state.json", nil)
	if err == nil {
		t.Error("SeedState() with missing file: want error")
	}
}

func TestServiceCache_WhenSetPlan_ShouldStoreExecSourcedPlan(t *testing.T) {
	c := NewServiceCache()
	plan := &sdk.PlanSummary{
		ToCreate: 3,
		ToUpdate: 1,
		Changes: []sdk.PlanChange{
			{Resource: sdk.Resource{Address: "aws_instance.web"}, Action: sdk.ActionCreate},
		},
	}

	c.SetPlan(plan)

	t.Run("ShouldReturnStoredPlan", func(t *testing.T) {
		got, ok := c.GetPlan()
		if !ok {
			t.Fatal("GetPlan() ok = false, want true")
		}
		if got.ToCreate != 3 {
			t.Errorf("plan.ToCreate = %d, want 3", got.ToCreate)
		}
		if got.ToUpdate != 1 {
			t.Errorf("plan.ToUpdate = %d, want 1", got.ToUpdate)
		}
	})

	t.Run("ShouldSetSourceExec", func(t *testing.T) {
		if c.planSource.kind != sourceExec {
			t.Errorf("planSource.kind = %v, want sourceExec", c.planSource.kind)
		}
	})
}

func TestServiceCache_WhenSetState_ShouldStoreExecSourcedState(t *testing.T) {
	c := NewServiceCache()
	resources := []sdk.Resource{
		{Address: "aws_instance.web", Type: "aws_instance", Name: "web"},
		{Address: "aws_s3_bucket.data", Type: "aws_s3_bucket", Name: "data"},
	}
	state := &tfjson.State{
		FormatVersion: "1.0",
		Values:        &tfjson.StateValues{},
	}

	c.SetState(resources, state)

	t.Run("ShouldReturnStoredResources", func(t *testing.T) {
		got, ok := c.GetResources()
		if !ok {
			t.Fatal("GetResources() ok = false, want true")
		}
		if len(got) != 2 {
			t.Fatalf("len(resources) = %d, want 2", len(got))
		}
		if got[0].Address != "aws_instance.web" {
			t.Errorf("resources[0].Address = %q, want %q", got[0].Address, "aws_instance.web")
		}
	})

	t.Run("ShouldReturnStoredState", func(t *testing.T) {
		got, ok := c.GetState()
		if !ok {
			t.Fatal("GetState() ok = false, want true")
		}
		if got == nil {
			t.Fatal("GetState() returned nil")
		}
	})

	t.Run("ShouldSetSourceExec", func(t *testing.T) {
		if c.stateSource.kind != sourceExec {
			t.Errorf("stateSource.kind = %v, want sourceExec", c.stateSource.kind)
		}
	})
}

func TestServiceCache_WhenInvalidateAll_ShouldClearExecSourcedData(t *testing.T) {
	c := NewServiceCache()
	c.SetPlan(&sdk.PlanSummary{ToCreate: 1})
	c.SetState([]sdk.Resource{{Address: "a"}}, &tfjson.State{})

	c.InvalidateAll()

	t.Run("ShouldClearExecPlan", func(t *testing.T) {
		plan, ok := c.GetPlan()
		if ok {
			t.Error("GetPlan() ok = true after invalidation of exec-sourced plan")
		}
		if plan != nil {
			t.Errorf("GetPlan() = %v, want nil", plan)
		}
	})

	t.Run("ShouldClearExecState", func(t *testing.T) {
		resources, ok := c.GetResources()
		if ok {
			t.Error("GetResources() ok = true after invalidation of exec-sourced state")
		}
		if resources != nil {
			t.Errorf("GetResources() = %v, want nil", resources)
		}
	})
}

func TestServiceCache_WhenInvalidateAll_ShouldPreserveStdinSourcedData(t *testing.T) {
	c := NewServiceCache()
	if err := c.SeedPlan("", []byte(minimalPlanJSON)); err != nil {
		t.Fatal(err)
	}
	if err := c.SeedState("", []byte(minimalStateJSON)); err != nil {
		t.Fatal(err)
	}

	c.InvalidateAll()

	t.Run("ShouldPreserveStdinPlan", func(t *testing.T) {
		plan, ok := c.GetPlan()
		if !ok {
			t.Fatal("GetPlan() ok = false, want true (stdin data preserved)")
		}
		if plan == nil {
			t.Fatal("GetPlan() = nil, want non-nil")
		}
		if plan.ToCreate != 1 {
			t.Errorf("plan.ToCreate = %d, want 1", plan.ToCreate)
		}
	})

	t.Run("ShouldPreserveStdinState", func(t *testing.T) {
		resources, ok := c.GetResources()
		if !ok {
			t.Fatal("GetResources() ok = false, want true (stdin data preserved)")
		}
		if len(resources) != 1 {
			t.Errorf("len(resources) = %d, want 1", len(resources))
		}
	})
}

func TestServiceCache_WhenInvalidateAll_ShouldReReadFileSourcedData(t *testing.T) {
	dir := t.TempDir()
	planFile := filepath.Join(dir, "plan.json")
	stateFile := filepath.Join(dir, "state.json")

	if err := os.WriteFile(planFile, []byte(minimalPlanJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stateFile, []byte(minimalStateJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	c := NewServiceCache()
	if err := c.SeedPlan(planFile, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.SeedState(stateFile, nil); err != nil {
		t.Fatal(err)
	}

	updatedPlanJSON := `{
  "format_version": "1.0",
  "terraform_version": "1.5.0",
  "planned_values": {},
  "resource_changes": [
    {
      "address": "null_resource.a",
      "type": "null_resource",
      "name": "a",
      "provider_name": "registry.terraform.io/hashicorp/null",
      "change": {
        "actions": ["create"],
        "before": null,
        "after": {},
        "after_unknown": {},
        "before_sensitive": false,
        "after_sensitive": false
      }
    },
    {
      "address": "null_resource.b",
      "type": "null_resource",
      "name": "b",
      "provider_name": "registry.terraform.io/hashicorp/null",
      "change": {
        "actions": ["create"],
        "before": null,
        "after": {},
        "after_unknown": {},
        "before_sensitive": false,
        "after_sensitive": false
      }
    }
  ]
}`

	updatedStateJSON := `{
  "format_version": "1.0",
  "values": {
    "root_module": {
      "resources": [
        {
          "address": "null_resource.a",
          "type": "null_resource",
          "name": "a",
          "provider_name": "registry.terraform.io/hashicorp/null",
          "values": {},
          "sensitive_values": {}
        },
        {
          "address": "null_resource.b",
          "type": "null_resource",
          "name": "b",
          "provider_name": "registry.terraform.io/hashicorp/null",
          "values": {},
          "sensitive_values": {}
        }
      ]
    }
  }
}`

	if err := os.WriteFile(planFile, []byte(updatedPlanJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stateFile, []byte(updatedStateJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	c.InvalidateAll()

	t.Run("ShouldReReadPlanFromFile", func(t *testing.T) {
		plan, ok := c.GetPlan()
		if !ok {
			t.Fatal("GetPlan() ok = false after re-read")
		}
		if plan.ToCreate != 2 {
			t.Errorf("plan.ToCreate = %d, want 2 (re-read from updated file)", plan.ToCreate)
		}
	})

	t.Run("ShouldReReadStateFromFile", func(t *testing.T) {
		resources, ok := c.GetResources()
		if !ok {
			t.Fatal("GetResources() ok = false after re-read")
		}
		if len(resources) != 2 {
			t.Errorf("len(resources) = %d, want 2 (re-read from updated file)", len(resources))
		}
	})
}

func TestServiceCache_WhenInvalidateState_ShouldOnlyAffectState(t *testing.T) {
	c := NewServiceCache()
	c.SetPlan(&sdk.PlanSummary{ToCreate: 5})
	c.SetState([]sdk.Resource{{Address: "a"}}, &tfjson.State{})

	c.InvalidateState()

	t.Run("ShouldClearExecState", func(t *testing.T) {
		resources, ok := c.GetResources()
		if ok {
			t.Error("GetResources() ok = true after InvalidateState")
		}
		if resources != nil {
			t.Errorf("GetResources() = %v, want nil", resources)
		}
	})

	t.Run("ShouldPreservePlan", func(t *testing.T) {
		plan, ok := c.GetPlan()
		if !ok {
			t.Fatal("GetPlan() ok = false, want true (plan should be preserved)")
		}
		if plan.ToCreate != 5 {
			t.Errorf("plan.ToCreate = %d, want 5", plan.ToCreate)
		}
	})
}

func TestServiceCache_WhenInvalidateState_ShouldPreserveStdinState(t *testing.T) {
	c := NewServiceCache()
	if err := c.SeedState("", []byte(minimalStateJSON)); err != nil {
		t.Fatal(err)
	}

	c.InvalidateState()

	resources, ok := c.GetResources()
	if !ok {
		t.Fatal("GetResources() ok = false, want true (stdin-sourced state preserved)")
	}
	if len(resources) != 1 {
		t.Errorf("len(resources) = %d, want 1", len(resources))
	}
}

func TestServiceCache_WhenInvalidateState_ShouldReReadFileState(t *testing.T) {
	dir := t.TempDir()
	stateFile := filepath.Join(dir, "state.json")
	if err := os.WriteFile(stateFile, []byte(minimalStateJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	c := NewServiceCache()
	if err := c.SeedState(stateFile, nil); err != nil {
		t.Fatal(err)
	}

	updatedStateJSON := `{
  "format_version": "1.0",
  "values": {
    "root_module": {
      "resources": [
        {
          "address": "null_resource.a",
          "type": "null_resource",
          "name": "a",
          "provider_name": "registry.terraform.io/hashicorp/null",
          "values": {},
          "sensitive_values": {}
        },
        {
          "address": "null_resource.b",
          "type": "null_resource",
          "name": "b",
          "provider_name": "registry.terraform.io/hashicorp/null",
          "values": {},
          "sensitive_values": {}
        },
        {
          "address": "null_resource.c",
          "type": "null_resource",
          "name": "c",
          "provider_name": "registry.terraform.io/hashicorp/null",
          "values": {},
          "sensitive_values": {}
        }
      ]
    }
  }
}`
	if err := os.WriteFile(stateFile, []byte(updatedStateJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	c.InvalidateState()

	resources, ok := c.GetResources()
	if !ok {
		t.Fatal("GetResources() ok = false after re-read")
	}
	if len(resources) != 3 {
		t.Errorf("len(resources) = %d, want 3 (re-read from updated file)", len(resources))
	}
}

func TestServiceCache_WhenClear_ShouldWipeEverything(t *testing.T) {
	c := NewServiceCache()

	if err := c.SeedPlan("", []byte(minimalPlanJSON)); err != nil {
		t.Fatal(err)
	}
	if err := c.SeedState("", []byte(minimalStateJSON)); err != nil {
		t.Fatal(err)
	}

	c.Clear()

	t.Run("ShouldClearStdinPlan", func(t *testing.T) {
		plan, ok := c.GetPlan()
		if ok {
			t.Error("GetPlan() ok = true after Clear")
		}
		if plan != nil {
			t.Errorf("GetPlan() = %v, want nil", plan)
		}
	})

	t.Run("ShouldClearStdinResources", func(t *testing.T) {
		resources, ok := c.GetResources()
		if ok {
			t.Error("GetResources() ok = true after Clear")
		}
		if resources != nil {
			t.Errorf("GetResources() = %v, want nil", resources)
		}
	})

	t.Run("ShouldClearStdinState", func(t *testing.T) {
		state, ok := c.GetState()
		if ok {
			t.Error("GetState() ok = true after Clear")
		}
		if state != nil {
			t.Errorf("GetState() = %v, want nil", state)
		}
	})
}

func TestServiceCache_WhenClear_ShouldWipeFileSourcedData(t *testing.T) {
	dir := t.TempDir()
	planFile := filepath.Join(dir, "plan.json")
	stateFile := filepath.Join(dir, "state.json")
	if err := os.WriteFile(planFile, []byte(minimalPlanJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stateFile, []byte(minimalStateJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	c := NewServiceCache()
	if err := c.SeedPlan(planFile, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.SeedState(stateFile, nil); err != nil {
		t.Fatal(err)
	}

	c.Clear()

	t.Run("ShouldClearFilePlan", func(t *testing.T) {
		plan, ok := c.GetPlan()
		if ok {
			t.Error("GetPlan() ok = true after Clear")
		}
		if plan != nil {
			t.Errorf("GetPlan() = %v, want nil", plan)
		}
	})

	t.Run("ShouldClearFileState", func(t *testing.T) {
		resources, ok := c.GetResources()
		if ok {
			t.Error("GetResources() ok = true after Clear")
		}
		if resources != nil {
			t.Errorf("GetResources() = %v, want nil", resources)
		}
	})
}

func TestServiceCache_WhenClear_ShouldWipeExecSourcedData(t *testing.T) {
	c := NewServiceCache()
	c.SetPlan(&sdk.PlanSummary{ToCreate: 1})
	c.SetState([]sdk.Resource{{Address: "a"}}, &tfjson.State{})

	c.Clear()

	plan, ok := c.GetPlan()
	if ok || plan != nil {
		t.Error("GetPlan() should be (nil, false) after Clear")
	}

	resources, rok := c.GetResources()
	if rok || resources != nil {
		t.Error("GetResources() should be (nil, false) after Clear")
	}
}

func TestServiceCache_WhenConcurrentAccess_ShouldNotPanic(t *testing.T) {
	c := NewServiceCache()
	if err := c.SeedPlan("", []byte(minimalPlanJSON)); err != nil {
		t.Fatal(err)
	}
	if err := c.SeedState("", []byte(minimalStateJSON)); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	const goroutines = 50

	wg.Add(goroutines * 12)

	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			c.GetPlan()
		}()
		go func() {
			defer wg.Done()
			c.GetResources()
		}()
		go func() {
			defer wg.Done()
			c.GetState()
		}()
		go func() {
			defer wg.Done()
			c.GetOutputs()
		}()
		go func() {
			defer wg.Done()
			c.GetDiagnostics()
		}()
		go func() {
			defer wg.Done()
			c.GetWorkspaces()
		}()
		go func() {
			defer wg.Done()
			c.SetPlan(&sdk.PlanSummary{ToCreate: 1})
		}()
		go func() {
			defer wg.Done()
			c.SetState([]sdk.Resource{{Address: "x"}}, &tfjson.State{})
		}()
		go func() {
			defer wg.Done()
			c.SetOutputs(map[string]sdk.OutputValue{"x": {Name: "x"}})
		}()
		go func() {
			defer wg.Done()
			c.SetDiagnostics([]sdk.Diagnostic{{Severity: "warning"}})
		}()
		go func() {
			defer wg.Done()
			c.SetWorkspaces([]string{"default"})
		}()
		go func() {
			defer wg.Done()
			c.InvalidateAll()
		}()
	}

	wg.Wait()
}

func TestServiceCache_WhenConcurrentInvalidateAndGet_ShouldNotPanic(t *testing.T) {
	dir := t.TempDir()
	planFile := filepath.Join(dir, "plan.json")
	stateFile := filepath.Join(dir, "state.json")
	if err := os.WriteFile(planFile, []byte(minimalPlanJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stateFile, []byte(minimalStateJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	c := NewServiceCache()
	if err := c.SeedPlan(planFile, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.SeedState(stateFile, nil); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	const goroutines = 50

	wg.Add(goroutines * 4)

	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			c.InvalidateAll()
		}()
		go func() {
			defer wg.Done()
			c.InvalidateState()
		}()
		go func() {
			defer wg.Done()
			c.GetPlan()
		}()
		go func() {
			defer wg.Done()
			c.GetResources()
		}()
	}

	wg.Wait()
}

func TestServiceCache_WhenInvalidateAllWithDeletedFile_ShouldClearData(t *testing.T) {
	dir := t.TempDir()
	planFile := filepath.Join(dir, "plan.json")
	if err := os.WriteFile(planFile, []byte(minimalPlanJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	c := NewServiceCache()
	if err := c.SeedPlan(planFile, nil); err != nil {
		t.Fatal(err)
	}

	plan, ok := c.GetPlan()
	if !ok || plan == nil {
		t.Fatal("plan should be cached before file removal")
	}

	if err := os.Remove(planFile); err != nil {
		t.Fatal(err)
	}

	c.InvalidateAll()

	plan, ok = c.GetPlan()
	if ok {
		t.Error("GetPlan() ok = true after invalidation with deleted file, want false")
	}
	if plan != nil {
		t.Errorf("GetPlan() = %v, want nil after invalidation with deleted file", plan)
	}
}

func TestServiceCache_WhenSeedPlanWithBothFileAndData_ShouldPreferFile(t *testing.T) {
	dir := t.TempDir()
	planFile := filepath.Join(dir, "plan.json")
	if err := os.WriteFile(planFile, []byte(minimalPlanJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	c := NewServiceCache()
	err := c.SeedPlan(planFile, []byte(`different data`))
	if err != nil {
		t.Fatalf("SeedPlan() error = %v", err)
	}

	if c.planSource.kind != sourceFile {
		t.Errorf("planSource.kind = %v, want sourceFile (file takes precedence)", c.planSource.kind)
	}
}

func TestServiceCache_WhenSeedStateWithBothFileAndData_ShouldPreferFile(t *testing.T) {
	dir := t.TempDir()
	stateFile := filepath.Join(dir, "state.json")
	if err := os.WriteFile(stateFile, []byte(minimalStateJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	c := NewServiceCache()
	err := c.SeedState(stateFile, []byte(`different data`))
	if err != nil {
		t.Fatalf("SeedState() error = %v", err)
	}

	if c.stateSource.kind != sourceFile {
		t.Errorf("stateSource.kind = %v, want sourceFile (file takes precedence)", c.stateSource.kind)
	}
}

func TestServiceCache_WhenSeedWithNoFileNoData_ShouldNotError(t *testing.T) {
	c := NewServiceCache()

	t.Run("ShouldHandleEmptySeedPlan", func(t *testing.T) {
		err := c.SeedPlan("", nil)
		if err != nil {
			t.Errorf("SeedPlan('', nil) error = %v, want nil (no-op)", err)
		}
		plan, ok := c.GetPlan()
		if ok {
			t.Error("GetPlan() ok = true after no-op seed")
		}
		if plan != nil {
			t.Errorf("GetPlan() = %v, want nil", plan)
		}
	})

	t.Run("ShouldHandleEmptySeedState", func(t *testing.T) {
		err := c.SeedState("", nil)
		if err != nil {
			t.Errorf("SeedState('', nil) error = %v, want nil (no-op)", err)
		}
		resources, ok := c.GetResources()
		if ok {
			t.Error("GetResources() ok = true after no-op seed")
		}
		if resources != nil {
			t.Errorf("GetResources() = %v, want nil", resources)
		}
	})
}

func TestServiceCache_WhenSeedPlanFromFileWithInvalidJSON_ShouldReturnError(t *testing.T) {
	dir := t.TempDir()
	planFile := filepath.Join(dir, "plan.json")
	if err := os.WriteFile(planFile, []byte(`{not valid}`), 0o644); err != nil {
		t.Fatal(err)
	}

	c := NewServiceCache()
	err := c.SeedPlan(planFile, nil)
	if err == nil {
		t.Error("SeedPlan() with invalid JSON file: want error")
	}
}

func TestServiceCache_WhenSeedStateFromFileWithInvalidJSON_ShouldReturnError(t *testing.T) {
	dir := t.TempDir()
	stateFile := filepath.Join(dir, "state.json")
	if err := os.WriteFile(stateFile, []byte(`{not valid}`), 0o644); err != nil {
		t.Fatal(err)
	}

	c := NewServiceCache()
	err := c.SeedState(stateFile, nil)
	if err == nil {
		t.Error("SeedState() with invalid JSON file: want error")
	}
}

func TestServiceCache_WhenInvalidatePlanWithCorruptedFile_ShouldClearData(t *testing.T) {
	dir := t.TempDir()
	planFile := filepath.Join(dir, "plan.json")
	if err := os.WriteFile(planFile, []byte(minimalPlanJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	c := NewServiceCache()
	if err := c.SeedPlan(planFile, nil); err != nil {
		t.Fatal(err)
	}

	plan, ok := c.GetPlan()
	if !ok || plan == nil {
		t.Fatal("plan should be cached before corruption")
	}

	if err := os.WriteFile(planFile, []byte(`{corrupt data`), 0o644); err != nil {
		t.Fatal(err)
	}

	c.InvalidateAll()

	plan, ok = c.GetPlan()
	if ok {
		t.Error("GetPlan() ok = true after invalidation with corrupted file, want false")
	}
	if plan != nil {
		t.Errorf("GetPlan() = %v, want nil", plan)
	}
}

func TestServiceCache_WhenInvalidatePlanWithSourceNone_ShouldDoNothing(t *testing.T) {
	c := NewServiceCache()
	c.InvalidateAll()

	plan, ok := c.GetPlan()
	if ok {
		t.Error("GetPlan() ok = true, want false")
	}
	if plan != nil {
		t.Errorf("GetPlan() = %v, want nil", plan)
	}
}

func TestServiceCache_WhenInvalidatePlanWithSourceStdin_ShouldPreserveData(t *testing.T) {
	c := NewServiceCache()
	if err := c.SeedPlan("", []byte(minimalPlanJSON)); err != nil {
		t.Fatal(err)
	}

	c.InvalidateAll()

	plan, ok := c.GetPlan()
	if !ok {
		t.Fatal("GetPlan() ok = false, want true (stdin is immutable)")
	}
	if plan == nil {
		t.Fatal("GetPlan() = nil, want non-nil")
	}
}

func TestServiceCache_WhenInvalidateStateWithCorruptedFile_ShouldClearData(t *testing.T) {
	dir := t.TempDir()
	stateFile := filepath.Join(dir, "state.json")
	if err := os.WriteFile(stateFile, []byte(minimalStateJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	c := NewServiceCache()
	if err := c.SeedState(stateFile, nil); err != nil {
		t.Fatal(err)
	}

	resources, ok := c.GetResources()
	if !ok || resources == nil {
		t.Fatal("state should be cached before corruption")
	}

	if err := os.WriteFile(stateFile, []byte(`{corrupt data`), 0o644); err != nil {
		t.Fatal(err)
	}

	c.InvalidateState()

	resources, ok = c.GetResources()
	if ok {
		t.Error("GetResources() ok = true after invalidation with corrupted file, want false")
	}
	if resources != nil {
		t.Errorf("GetResources() = %v, want nil", resources)
	}
}

func TestServiceCache_WhenInvalidateStateWithSourceNone_ShouldDoNothing(t *testing.T) {
	c := NewServiceCache()
	c.InvalidateState()

	resources, ok := c.GetResources()
	if ok {
		t.Error("GetResources() ok = true, want false")
	}
	if resources != nil {
		t.Errorf("GetResources() = %v, want nil", resources)
	}
}

func TestServiceCache_WhenInvalidateStateWithDeletedFile_ShouldClearData(t *testing.T) {
	dir := t.TempDir()
	stateFile := filepath.Join(dir, "state.json")
	if err := os.WriteFile(stateFile, []byte(minimalStateJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	c := NewServiceCache()
	if err := c.SeedState(stateFile, nil); err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(stateFile); err != nil {
		t.Fatal(err)
	}

	c.InvalidateState()

	resources, ok := c.GetResources()
	if ok {
		t.Error("GetResources() ok = true after invalidation with deleted file, want false")
	}
	if resources != nil {
		t.Errorf("GetResources() = %v, want nil", resources)
	}

	state, sok := c.GetState()
	if sok {
		t.Error("GetState() ok = true after invalidation with deleted file, want false")
	}
	if state != nil {
		t.Errorf("GetState() = %v, want nil", state)
	}
}

// --- Outputs ---

func TestServiceCache_WhenSetOutputs_ShouldStoreExecSourcedOutputs(t *testing.T) {
	c := NewServiceCache()
	outputs := map[string]sdk.OutputValue{
		"url": {Name: "url", Value: "http://localhost", Type: "string"},
	}

	c.SetOutputs(outputs)

	t.Run("ShouldReturnStoredOutputs", func(t *testing.T) {
		got, ok := c.GetOutputs()
		if !ok {
			t.Fatal("GetOutputs() ok = false, want true")
		}
		if len(got) != 1 {
			t.Fatalf("len(outputs) = %d, want 1", len(got))
		}
	})

	t.Run("ShouldSetSourceExec", func(t *testing.T) {
		if c.outputsSource.kind != sourceExec {
			t.Errorf("outputsSource.kind = %v, want sourceExec", c.outputsSource.kind)
		}
	})
}

// --- Diagnostics ---

func TestServiceCache_WhenSetDiagnostics_ShouldStoreExecSourcedDiagnostics(t *testing.T) {
	c := NewServiceCache()
	diags := []sdk.Diagnostic{
		{Severity: "error", Summary: "Missing provider"},
	}

	c.SetDiagnostics(diags)

	t.Run("ShouldReturnStoredDiagnostics", func(t *testing.T) {
		got, ok := c.GetDiagnostics()
		if !ok {
			t.Fatal("GetDiagnostics() ok = false, want true")
		}
		if len(got) != 1 {
			t.Fatalf("len(diagnostics) = %d, want 1", len(got))
		}
		if got[0].Severity != "error" {
			t.Errorf("diagnostics[0].Severity = %q, want %q", got[0].Severity, "error")
		}
	})

	t.Run("ShouldSetSourceExec", func(t *testing.T) {
		if c.diagnosticsSource.kind != sourceExec {
			t.Errorf("diagnosticsSource.kind = %v, want sourceExec", c.diagnosticsSource.kind)
		}
	})
}

// --- Workspaces ---

func TestServiceCache_WhenSetWorkspaces_ShouldStoreExecSourcedWorkspaces(t *testing.T) {
	c := NewServiceCache()
	ws := []string{"default", "dev"}

	c.SetWorkspaces(ws)

	t.Run("ShouldReturnStoredWorkspaces", func(t *testing.T) {
		got, ok := c.GetWorkspaces()
		if !ok {
			t.Fatal("GetWorkspaces() ok = false, want true")
		}
		if len(got) != 2 {
			t.Fatalf("len(workspaces) = %d, want 2", len(got))
		}
		if got[1] != "dev" {
			t.Errorf("workspaces[1] = %q, want %q", got[1], "dev")
		}
	})

	t.Run("ShouldSetSourceExec", func(t *testing.T) {
		if c.workspacesSource.kind != sourceExec {
			t.Errorf("workspacesSource.kind = %v, want sourceExec", c.workspacesSource.kind)
		}
	})
}

// --- InvalidateAll for new data types ---

func TestServiceCache_WhenInvalidateAll_ShouldClearExecSourcedOutputs(t *testing.T) {
	c := NewServiceCache()
	c.SetOutputs(map[string]sdk.OutputValue{"x": {Name: "x"}})

	c.InvalidateAll()

	outputs, ok := c.GetOutputs()
	if ok {
		t.Error("GetOutputs() ok = true after invalidation of exec-sourced outputs")
	}
	if outputs != nil {
		t.Errorf("GetOutputs() = %v, want nil", outputs)
	}
}

func TestServiceCache_WhenInvalidateAll_ShouldClearExecSourcedDiagnostics(t *testing.T) {
	c := NewServiceCache()
	c.SetDiagnostics([]sdk.Diagnostic{{Severity: "error", Summary: "test"}})

	c.InvalidateAll()

	diags, ok := c.GetDiagnostics()
	if ok {
		t.Error("GetDiagnostics() ok = true after invalidation of exec-sourced diagnostics")
	}
	if diags != nil {
		t.Errorf("GetDiagnostics() = %v, want nil", diags)
	}
}

func TestServiceCache_WhenInvalidateAll_ShouldClearExecSourcedWorkspaces(t *testing.T) {
	c := NewServiceCache()
	c.SetWorkspaces([]string{"default", "dev"})

	c.InvalidateAll()

	ws, ok := c.GetWorkspaces()
	if ok {
		t.Error("GetWorkspaces() ok = true after invalidation of exec-sourced workspaces")
	}
	if ws != nil {
		t.Errorf("GetWorkspaces() = %v, want nil", ws)
	}
}

func planJSONOf(addresses ...string) []byte {
	var changes []string
	for _, addr := range addresses {
		changes = append(changes, fmt.Sprintf(`{"address": %q, "type": "null_resource", "name": "n",
		  "provider_name": "registry.terraform.io/hashicorp/null",
		  "change": {"actions": ["create"], "before": null, "after": {}, "after_unknown": {}}}`, addr))
	}
	return []byte(fmt.Sprintf(`{"format_version": "1.0", "terraform_version": "1.5.0", "planned_values": {}, "resource_changes": [%s]}`, strings.Join(changes, ",")))
}

func TestServiceCache_ReloadPlan(t *testing.T) {
	tests := []struct {
		name        string
		seed        func(t *testing.T, c *ServiceCache) (rewrite func(data []byte))
		rewrite     []byte
		wantOK      bool
		wantErr     bool
		wantChanges int
	}{
		{
			name: "FileRewritten_ShouldReturnNewChanges",
			seed: func(t *testing.T, c *ServiceCache) func([]byte) {
				return seedPlanFile(t, c, planJSONOf("null_resource.a"))
			},
			rewrite:     planJSONOf("null_resource.a", "null_resource.b"),
			wantOK:      true,
			wantChanges: 2,
		},
		{
			name: "Stdin_ShouldReturnSnapshot",
			seed: func(t *testing.T, c *ServiceCache) func([]byte) {
				if err := c.SeedPlan("", planJSONOf("null_resource.a")); err != nil {
					t.Fatal(err)
				}
				return nil
			},
			wantOK:      true,
			wantChanges: 1,
		},
		{
			name: "Exec_ShouldReturnCachedPlan",
			seed: func(t *testing.T, c *ServiceCache) func([]byte) {
				c.SetPlan(&sdk.PlanSummary{Changes: []sdk.PlanChange{{}}})
				return nil
			},
			wantOK:      true,
			wantChanges: 1,
		},
		{
			name: "Empty_ShouldReportNoPlan",
			seed: func(*testing.T, *ServiceCache) func([]byte) { return nil },
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := NewServiceCache()
			rewrite := tc.seed(t, c)
			if tc.rewrite != nil {
				rewrite(tc.rewrite)
			}

			plan, ok, err := c.ReloadPlan()

			if ok != tc.wantOK {
				t.Fatalf("ReloadPlan() ok = %v, want %v", ok, tc.wantOK)
			}
			if (err != nil) != tc.wantErr {
				t.Fatalf("ReloadPlan() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantOK && len(plan.Changes) != tc.wantChanges {
				t.Errorf("ReloadPlan() returned %d changes, want %d", len(plan.Changes), tc.wantChanges)
			}
			if tc.wantOK {
				cached, _ := c.GetPlan()
				if len(cached.Changes) != tc.wantChanges {
					t.Errorf("cache holds %d changes after ReloadPlan(), want %d", len(cached.Changes), tc.wantChanges)
				}
			}
		})
	}
}

// A plan file that cannot be read again leaves no plan: Risk and Phantom must
// not keep assessing the plan the file held before. The file stays the plan's
// source, so a later re-read restores the plan and never runs terraform.
func TestServiceCache_ReloadPlan_WhenFileFails_ShouldDropThePlanAndRestoreItOnceFixed(t *testing.T) {
	tests := []struct {
		name   string
		break_ func(rewrite func([]byte))
	}{
		{"FileRemoved", func(rewrite func([]byte)) { rewrite(nil) }},
		{"FileUnparsable", func(rewrite func([]byte)) { rewrite([]byte("not json")) }},
		{"FileEmpty", func(rewrite func([]byte)) { rewrite([]byte{}) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := NewServiceCache()
			rewrite := seedPlanFile(t, c, planJSONOf("null_resource.a"))
			tc.break_(rewrite)

			plan, ok, err := c.ReloadPlan()

			if err == nil {
				t.Fatal("ReloadPlan() error = nil, want the read error")
			}
			if !ok || plan != nil {
				t.Fatalf("ReloadPlan() = %v, ok %v; want a nil plan with ok true, so the caller shows the error and runs no terraform", plan, ok)
			}
			if cached, ok := c.GetPlan(); ok || cached != nil {
				t.Errorf("GetPlan() = %v, %v after the failed re-read; want no plan", cached, ok)
			}
			if again, ok, err := c.ReloadPlan(); !ok || again != nil || err == nil {
				t.Errorf("second ReloadPlan() of the same broken file = %v, ok %v, err %v; want the error again, ok true", again, ok, err)
			}
			if plain, ok, err := c.SeededPlan(false); !ok || plain != nil || err == nil {
				t.Errorf("SeededPlan(false) of the same broken file = %v, ok %v, err %v; want the read error with ok true, so no terraform runs", plain, ok, err)
			}
			if c.PlanSnapshot() {
				t.Error("PlanSnapshot() = true, want false for a file plan")
			}

			rewrite(planJSONOf("null_resource.a", "null_resource.b"))
			if plain, ok, err := c.SeededPlan(false); err != nil || !ok || plain == nil || len(plain.Changes) != 2 {
				t.Fatalf("SeededPlan(false) after the fix = %v, ok %v, err %v; want the 2 changes of the fixed file", plain, ok, err)
			}
			rewrite(planJSONOf("null_resource.a", "null_resource.b", "null_resource.c"))
			restored, ok, err := c.ReloadPlan()

			if err != nil || !ok || restored == nil || len(restored.Changes) != 3 {
				t.Fatalf("ReloadPlan() after the fix = %v, ok %v, err %v; want the 3 changes of the rewritten file", restored, ok, err)
			}
			if cached, ok := c.GetPlan(); !ok || len(cached.Changes) != 3 {
				t.Errorf("GetPlan() after the fix = %v, %v; want the restored plan", cached, ok)
			}
		})
	}
}

// A -plan session never runs terraform: after a failed re-read a plain request
// reports the read error (ok true) until the file is fixed, then serves it.
func TestServiceCache_SeededPlan_WhenRereadFailed_ShouldReportTheReadErrorUntilTheFileIsFixed(t *testing.T) {
	c := NewServiceCache()
	rewrite := seedPlanFile(t, c, planJSONOf("null_resource.a"))
	rewrite(nil)
	if _, _, err := c.SeededPlan(true); err == nil {
		t.Fatal("SeededPlan(true) of a removed file: error = nil, want the read error")
	}

	plan, ok, err := c.SeededPlan(false)

	if !ok || plan != nil || err == nil || !strings.Contains(err.Error(), "reading plan file") {
		t.Fatalf("SeededPlan(false) = %v, ok %v, err %v; want the read error with ok true and no plan", plan, ok, err)
	}

	rewrite(planJSONOf("null_resource.a", "null_resource.b"))
	plan, ok, err = c.SeededPlan(false)

	if err != nil || !ok || plan == nil || len(plan.Changes) != 2 {
		t.Fatalf("SeededPlan(false) after the fix = %v, ok %v, err %v; want the 2 changes of the fixed file", plan, ok, err)
	}
}

// Refresh, init and workspace select invalidate the cache while the plan file may
// be unreadable. The file stays the source, as after a failed ReloadPlan, so the
// next request reports the read error (ok true) instead of running terraform plan.
func TestServiceCache_SeededPlan_WhenInvalidatedWithABrokenFile_ShouldReportTheReadErrorUntilTheFileIsFixed(t *testing.T) {
	tests := []struct {
		name   string
		broken []byte
	}{
		{"FileRemoved", nil},
		{"FileUnparsable", []byte("not json")},
		{"FileEmpty", []byte{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := NewServiceCache()
			rewrite := seedPlanFile(t, c, planJSONOf("null_resource.a"))
			rewrite(tc.broken)

			c.InvalidateAll()

			if plan, ok, err := c.SeededPlan(false); !ok || plan != nil || err == nil {
				t.Fatalf("SeededPlan(false) = %v, ok %v, err %v; want the read error with ok true, so no terraform runs", plan, ok, err)
			}

			rewrite(planJSONOf("null_resource.a", "null_resource.b"))
			plan, ok, err := c.SeededPlan(false)

			if err != nil || !ok || plan == nil || len(plan.Changes) != 2 {
				t.Fatalf("SeededPlan(false) after the fix = %v, ok %v, err %v; want the 2 changes of the fixed file", plan, ok, err)
			}
		})
	}
}

// Only a file-sourced plan is dropped by a failed re-read; a stdin snapshot and
// an exec-run plan have no file to fail.
func TestServiceCache_ReloadPlan_WhenSourceIsNotAFile_ShouldKeepThePlan(t *testing.T) {
	tests := []struct {
		name string
		seed func(t *testing.T, c *ServiceCache)
	}{
		{"Stdin", func(t *testing.T, c *ServiceCache) {
			if err := c.SeedPlan("", planJSONOf("null_resource.a")); err != nil {
				t.Fatal(err)
			}
		}},
		{"Exec", func(_ *testing.T, c *ServiceCache) { c.SetPlan(&sdk.PlanSummary{Changes: []sdk.PlanChange{{}}}) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := NewServiceCache()
			tc.seed(t, c)

			for range 2 {
				plan, ok, err := c.ReloadPlan()
				if err != nil || !ok || plan == nil || len(plan.Changes) != 1 {
					t.Fatalf("ReloadPlan() = %v, ok %v, err %v; want the 1 cached change", plan, ok, err)
				}
			}
			if cached, ok := c.GetPlan(); !ok || len(cached.Changes) != 1 {
				t.Errorf("GetPlan() = %v, %v; want the cached plan", cached, ok)
			}
		})
	}
}

// seedPlanFile seeds c from a new plan file and returns a function that
// rewrites it; a nil argument removes it.
func seedPlanFile(t *testing.T, c *ServiceCache, data []byte) func([]byte) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "plan.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.SeedPlan(path, nil); err != nil {
		t.Fatal(err)
	}
	return func(next []byte) {
		if next == nil {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			return
		}
		if err := os.WriteFile(path, next, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestServiceCache_PlanSnapshot(t *testing.T) {
	tests := []struct {
		name string
		seed func(t *testing.T, c *ServiceCache)
		want bool
	}{
		{"Stdin", func(t *testing.T, c *ServiceCache) {
			if err := c.SeedPlan("", planJSONOf("null_resource.a")); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"File", func(t *testing.T, c *ServiceCache) { seedPlanFile(t, c, planJSONOf("null_resource.a")) }, false},
		{"Exec", func(_ *testing.T, c *ServiceCache) { c.SetPlan(&sdk.PlanSummary{}) }, false},
		{"Empty", func(*testing.T, *ServiceCache) {}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := NewServiceCache()
			tc.seed(t, c)
			if got := c.PlanSnapshot(); got != tc.want {
				t.Errorf("PlanSnapshot() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestServiceCache_Preseeded_ShouldMarkOnlyAPlanLoadedWithThePlanFlag(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.json")
	if err := os.WriteFile(path, planJSONOf("null_resource.a"), 0o600); err != nil {
		t.Fatal(err)
	}
	fromFile, fromStdin := NewServiceCache(), NewServiceCache()
	if err := fromFile.SeedPlan(path, nil); err != nil {
		t.Fatal(err)
	}
	if err := fromStdin.SeedPlan("", planJSONOf("null_resource.a")); err != nil {
		t.Fatal(err)
	}
	for name, cache := range map[string]*ServiceCache{"file": fromFile, "stdin": fromStdin} {
		for _, reread := range []bool{false, true} {
			plan, ok, err := cache.SeededPlan(reread)
			if err != nil || !ok || !plan.Preseeded {
				t.Errorf("%s: SeededPlan(%v) = %+v, %v, %v; want a preseeded plan", name, reread, plan, ok, err)
			}
		}
	}
	made, err := LoadPlan(planJSONOf("null_resource.a"))
	if err != nil || made.Preseeded {
		t.Errorf("LoadPlan() = %+v, %v; want a plan not marked preseeded", made, err)
	}
}

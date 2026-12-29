package terraform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

var _ sdk.Service = (*MacroService)(nil)

func TestMacroService_ReadsFromCache(t *testing.T) {
	cache := NewServiceCache()
	if err := cache.SeedPlan("", planJSONOf("null_resource.a", "null_resource.b", "null_resource.c")); err != nil {
		t.Fatal(err)
	}
	cache.SetState(cache.StateVersion(), []sdk.Resource{{Address: "r1"}}, nil)
	svc := NewMacroService("terraform", cache, "")
	ctx := context.Background()

	if got, err := svc.Plan(ctx, sdk.PlanOptions{}); err != nil || got.ToCreate != 3 {
		t.Errorf("Plan() = %+v, %v, want 3 to create", got, err)
	}
	if got, err := svc.StateList(ctx); err != nil || len(got) != 1 || got[0].Address != "r1" {
		t.Errorf("StateList() = %v, %v, want r1", got, err)
	}
}

func TestMacroService_GivenAStateFileThatBreaks_ShouldReportItsErrorUntilARefreshReadsItFixed(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "state.json")
	write := func(data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(minimalStateJSON)
	cache := NewServiceCache()
	if err := cache.SeedState(path, nil); err != nil {
		t.Fatal(err)
	}
	svc := NewMacroService("terraform", cache, "")

	write("not json")
	if got, err := svc.StateList(ctx, sdk.SkipCache()); err == nil || len(got) != 0 {
		t.Errorf("StateList() of a broken file = %v, %v; want its error", got, err)
	}
	if _, err := svc.Show(ctx, sdk.InstanceKey{Address: "null_resource.test"}); err == nil || !strings.Contains(err.Error(), "parsing state") {
		t.Errorf("Show() error = %v, want the parse error", err)
	}

	write(minimalStateJSON)
	if got, err := svc.StateList(ctx, sdk.SkipCache()); err != nil || len(got) != 1 {
		t.Errorf("StateList() of the fixed file = %v, %v; want its resource", got, err)
	}
}

func TestMacroService_GivenAnEmptyCache_ShouldAnswerReadsWithoutRecordingThem(t *testing.T) {
	svc := newRecorder()
	ctx := context.Background()

	if got, err := svc.StateList(ctx); err != nil || got == nil || len(got) != 0 {
		t.Errorf("StateList() = %#v, %v, want an empty non-nil slice", got, err)
	}
	if got, err := svc.Show(ctx, sdk.InstanceKey{Address: "x"}); err != nil || got.Text != "{}" {
		t.Errorf("Show() = %q, %v, want {}", got.Text, err)
	}
	if got, err := svc.Workspace(ctx); err != nil || got != "default" {
		t.Errorf("Workspace() = %q, %v, want default", got, err)
	}
	if got, err := svc.WorkspaceList(ctx); err != nil || !slices.Equal(got, []string{"default"}) {
		t.Errorf("WorkspaceList() = %q, %v, want default", got, err)
	}
	if got, err := svc.Validate(ctx); err != nil || !reflect.DeepEqual(got, []sdk.Diagnostic{}) {
		t.Errorf("Validate() = %#v, %v, want an empty non-nil slice", got, err)
	}
	if got, err := svc.Output(ctx); err != nil || !reflect.DeepEqual(got, map[string]sdk.OutputValue{}) {
		t.Errorf("Output() = %#v, %v, want an empty non-nil map", got, err)
	}
	if got, err := svc.Version(ctx); err != nil || got.TerraformVersion != "0.0.0" {
		t.Errorf("Version() = %+v, %v, want 0.0.0", got, err)
	}

	if got := svc.Commands(); got != nil {
		t.Errorf("Commands() = %v, want nil", got)
	}
	if got, err := svc.Plan(ctx, sdk.PlanOptions{}); err != nil || got == nil || !got.Empty() {
		t.Errorf("Plan() = %+v, %v, want an empty plan", got, err)
	}
}

func TestMacroService_ShouldRecordOperationsAndLeaveTheStateAsItWas(t *testing.T) {
	ctx := context.Background()
	placeholder := func(data []byte, err error) error {
		if err == nil && string(data) != "{}" {
			return fmt.Errorf("JSON = %q, want {}", data)
		}
		return err
	}
	for want, run := range map[string]func(*MacroService) error{
		"terraform plan":                  func(s *MacroService) error { _, err := s.Plan(ctx, sdk.PlanOptions{}); return err },
		"terraform apply":                 func(s *MacroService) error { return s.Apply(ctx, sdk.ApplyOptions{}) },
		"terraform workspace select prod": func(s *MacroService) error { return s.WorkspaceSelect(ctx, "prod") },
		"terraform workspace new staging": func(s *MacroService) error { return s.WorkspaceNew(ctx, "staging") },
		"terraform workspace delete old":  func(s *MacroService) error { return s.WorkspaceDelete(ctx, "old", sdk.WorkspaceDeleteOptions{}) },
		"terraform workspace delete -force old": func(s *MacroService) error {
			return s.WorkspaceDelete(ctx, "old", sdk.WorkspaceDeleteOptions{Force: true})
		},
		"terraform workspace select -- -help": func(s *MacroService) error { return s.WorkspaceSelect(ctx, "-help") },
		"terraform workspace new -- -help":    func(s *MacroService) error { return s.WorkspaceNew(ctx, "-help") },
		"terraform workspace delete -force -- -help": func(s *MacroService) error {
			return s.WorkspaceDelete(ctx, "-help", sdk.WorkspaceDeleteOptions{Force: true})
		},
		"terraform state rm aws_instance.web":     func(s *MacroService) error { return s.StateRm(ctx, "aws_instance.web") },
		"terraform state mv old new":              func(s *MacroService) error { return s.StateMove(ctx, "old", "new") },
		"terraform import aws_instance.web i-123": func(s *MacroService) error { return s.Import(ctx, "aws_instance.web", "i-123") },
		"terraform taint aws_instance.web":        func(s *MacroService) error { return s.Taint(ctx, "aws_instance.web") },
		"terraform untaint aws_instance.web":      func(s *MacroService) error { return s.Untaint(ctx, "aws_instance.web") },
		"terraform init":                          func(s *MacroService) error { return s.Init(ctx, sdk.InitOptions{}) },
		"terraform force-unlock -force abc-123":   func(s *MacroService) error { return s.ForceUnlock(ctx, "abc-123", sdk.ForceUnlockOptions{Force: true}) },
		"terraform force-unlock abc-123":          func(s *MacroService) error { return s.ForceUnlock(ctx, "abc-123", sdk.ForceUnlockOptions{}) },
		"terraform validate -json":                func(s *MacroService) error { return placeholder(s.ValidateJSON(ctx)) },
		"terraform output -json":                  func(s *MacroService) error { return placeholder(s.OutputJSON(ctx)) },
		"terraform output -raw url": func(s *MacroService) error {
			_, err := s.Passthrough(ctx, []string{"output"}, []string{"-raw", "url"}, false)
			return err
		},
		"terraform output -json url": func(s *MacroService) error {
			_, err := s.Passthrough(ctx, []string{"output"}, []string{"-json", "url"}, false)
			return err
		},
		"terraform state 'a; b' -id=x 'c d'": func(s *MacroService) error {
			_, err := s.Passthrough(ctx, []string{"state", "a; b"}, []string{"-id=x", "c d"}, true)
			return err
		},
		"terraform version -json": func(s *MacroService) error { return placeholder(s.VersionJSON(ctx)) },
	} {
		t.Run(want, func(t *testing.T) {
			cache := NewServiceCache()
			cache.SetState(cache.StateVersion(), []sdk.Resource{{Address: "before"}}, nil)
			svc := NewMacroService("terraform", cache, "")

			if err := run(svc); err != nil {
				t.Fatal(err)
			}

			if got := recorded(svc); !slices.Equal(got, []string{want}) {
				t.Errorf("recorded %q, want %q", got, want)
			}
			if state, err := svc.StateList(ctx); err != nil || len(state) != 1 || state[0].Address != "before" {
				t.Errorf("StateList() = %v, %v, want the state as it was", state, err)
			}
		})
	}
}

func TestMacroService_WhenConsole_ShouldRecordCommandWithoutExpressionAndSayItDidNotRun(t *testing.T) {
	svc := NewMacroService("terraform", nil, "/work")

	out, err := svc.Console(context.Background(), "var.secret")

	if out != "" || !errors.Is(err, sdk.ErrNotRun) {
		t.Errorf("Console() = (%q, %v), want no output and ErrNotRun", out, err)
	}
	want := []sdk.Command{{Binary: "terraform", Dir: "/work", Verb: "console", NoStdin: true}}
	if got := svc.Commands(); !reflect.DeepEqual(got, want) {
		t.Errorf("Commands() = %#v, want %#v", got, want)
	}
}

func TestMacroService_WithDirRecordsTheDirOnItsCommands(t *testing.T) {
	svc := NewMacroService("terraform", nil, "")
	ctx := context.Background()

	svc.Taint(ctx, "aws_instance.a")
	svc.WithDir("/work/modules/vpc").(*MacroService).Taint(ctx, "aws_instance.b")

	cmds := svc.Commands()
	if len(cmds) != 2 {
		t.Fatalf("expected 2 commands, got %d", len(cmds))
	}
	if got := cmds[0].String(); got != "terraform taint aws_instance.a" {
		t.Errorf("root command = %q, want no -chdir", got)
	}
	if got := cmds[1].String(); got != "terraform -chdir=/work/modules/vpc taint aws_instance.b" {
		t.Errorf("member command = %q, want -chdir=/work/modules/vpc after the binary", got)
	}
}

func TestMacroService_WithDirClearsCache(t *testing.T) {
	cache := NewServiceCache()
	cache.SetState(cache.StateVersion(), []sdk.Resource{{Address: "r1"}}, nil)

	svc := NewMacroService("terraform", cache, "")
	child := svc.WithDir("/other/dir")

	resources, err := child.(*MacroService).StateList(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(resources) != 0 {
		t.Errorf("child should have empty cache, got %d resources", len(resources))
	}
}

func TestMacroService_ConcurrentAccess(t *testing.T) {
	svc := NewMacroService("terraform", nil, "")
	ctx := context.Background()

	var wg sync.WaitGroup
	for range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			svc.Taint(ctx, "res")
		}()
	}
	wg.Wait()

	cmds := svc.Commands()
	if len(cmds) != 100 {
		t.Fatalf("expected 100 commands, got %d", len(cmds))
	}
}

func TestMacroService_ShouldRecordItsBinary(t *testing.T) {
	for binary, want := range map[string]string{"tofu": "tofu apply", "": "terraform apply"} {
		svc := NewMacroService(binary, nil, "")

		_ = svc.Apply(context.Background(), sdk.ApplyOptions{})

		if got := recorded(svc); !slices.Equal(got, []string{want}) {
			t.Errorf("binary %q: recorded %q, want %q", binary, got, want)
		}
	}
}

// Regression for #46: the macro (recorded-command) Show path must not drop the
// Tainted field that the exec path includes. Both adapters now route through
// terraform.ShowResourceJSON, so the record and exec paths cannot drift.
func TestMacroService_WhenShowWithTaintedResource_ShouldIncludeTaintedField(t *testing.T) {
	cache := NewServiceCache()
	state := &tfjson.State{
		FormatVersion: "1.0",
		Values: &tfjson.StateValues{
			RootModule: &tfjson.StateModule{
				Resources: []*tfjson.StateResource{
					{
						Address:         "aws_instance.web",
						Type:            "aws_instance",
						Name:            "web",
						ProviderName:    "registry.terraform.io/hashicorp/aws",
						Tainted:         true,
						AttributeValues: map[string]interface{}{"id": "i-123"},
						SensitiveValues: json.RawMessage(`{}`),
					},
				},
			},
		},
	}
	cache.SetState(cache.StateVersion(), []sdk.Resource{{Address: "aws_instance.web"}}, state)

	svc := NewMacroService("terraform", cache, "")
	result, err := svc.Show(context.Background(), sdk.InstanceKey{Address: "aws_instance.web"})
	if err != nil {
		t.Fatalf("Show() error = %v", err)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(result.Text), &parsed); err != nil {
		t.Fatalf("result is not valid JSON: %v", err)
	}
	if parsed["tainted"] != true {
		t.Errorf("tainted = %v, want true (macro Show dropped the Tainted field)", parsed["tainted"])
	}
}

func TestShowResourceJSON_GivenAStateWithoutTheResource_ShouldFail(t *testing.T) {
	for name, state := range map[string]*tfjson.State{
		"no state":  nil,
		"no values": {FormatVersion: "1.0"},
		"other resources": {Values: &tfjson.StateValues{RootModule: &tfjson.StateModule{
			Resources: []*tfjson.StateResource{{Address: "aws_instance.api"}},
		}}},
	} {
		if _, err := ShowResourceJSON(state, sdk.InstanceKey{Address: "aws_instance.web"}); err == nil {
			t.Errorf("%s: ShowResourceJSON() error = nil, want one", name)
		}
	}
}

func TestShowResourceJSON_WhenResourceFound_ShouldReturnJSON(t *testing.T) {
	state := &tfjson.State{
		FormatVersion: "1.0",
		Values: &tfjson.StateValues{
			RootModule: &tfjson.StateModule{
				Resources: []*tfjson.StateResource{
					{
						Address:         "aws_instance.web",
						Type:            "aws_instance",
						Name:            "web",
						ProviderName:    "registry.terraform.io/hashicorp/aws",
						AttributeValues: map[string]interface{}{"id": "i-123"},
						SensitiveValues: json.RawMessage(`{}`),
					},
				},
			},
		},
	}

	result, err := ShowResourceJSON(state, sdk.InstanceKey{Address: "aws_instance.web"})
	if err != nil {
		t.Fatalf("ShowResourceJSON() error = %v", err)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(result.Text), &parsed); err != nil {
		t.Fatalf("result not valid JSON: %v", err)
	}
	if parsed["address"] != "aws_instance.web" {
		t.Errorf("address = %v, want aws_instance.web", parsed["address"])
	}
	if parsed["type"] != "aws_instance" {
		t.Errorf("type = %v, want aws_instance", parsed["type"])
	}
	if parsed["name"] != "web" {
		t.Errorf("name = %v, want web", parsed["name"])
	}
	if _, present := parsed["tainted"]; present {
		t.Error("tainted key present for an untainted resource; want omitted (omitempty)")
	}
}

func TestMacroService_PlanJSON_RecordsCommand(t *testing.T) {
	svc := NewMacroService("terraform", nil, "")
	ctx := context.Background()

	summary, data, err := svc.PlanJSON(ctx, sdk.PlanOptions{Targets: []string{"aws_instance.web"}})
	if err != nil {
		t.Fatalf("PlanJSON() error = %v", err)
	}
	if string(data) != "{}" {
		t.Errorf("PlanJSON() = %q, want %q (placeholder)", data, "{}")
	}
	if summary == nil || !summary.Empty() {
		t.Errorf("PlanJSON() summary = %+v, want an empty plan", summary)
	}

	cmds := svc.Commands()
	if len(cmds) != 1 {
		t.Fatalf("expected 1 command, got %d", len(cmds))
	}
	if cmds[0].Verb != "plan" {
		t.Errorf("verb = %q, want plan", cmds[0].Verb)
	}
	got := cmds[0].String()
	if !strings.Contains(got, "-json") {
		t.Errorf("PlanJSON command missing -json: %q", got)
	}
	if !strings.Contains(got, "-target=aws_instance.web") {
		t.Errorf("PlanJSON command missing target: %q", got)
	}
}

func TestMacroService_PlanReread_ShouldServeTheRewrittenPlanFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.json")
	if err := os.WriteFile(path, planJSONOf("null_resource.a"), 0o644); err != nil {
		t.Fatal(err)
	}
	cache := NewServiceCache()
	if err := cache.SeedPlan(path, nil); err != nil {
		t.Fatal(err)
	}
	svc := NewMacroService("terraform", cache, "")
	if err := os.WriteFile(path, planJSONOf("null_resource.a", "null_resource.b"), 0o644); err != nil {
		t.Fatal(err)
	}

	cached, err := svc.Plan(context.Background(), sdk.PlanOptions{})
	if err != nil || len(cached.Changes) != 1 {
		t.Fatalf("Plan() = %v, %v; want the 1 cached change", cached, err)
	}
	reread, err := svc.Plan(context.Background(), sdk.PlanOptions{Reread: true})
	if err != nil || len(reread.Changes) != 2 {
		t.Fatalf("Plan(Reread) = %v, %v; want the 2 changes of the rewritten file", reread, err)
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Plan(context.Background(), sdk.PlanOptions{Reread: true}); err == nil {
		t.Error("Plan(Reread) of a removed plan file: error = nil, want the read error")
	}
}

func TestMacroService_PlanSnapshot_ShouldBeTrueForAStdinPlan(t *testing.T) {
	cache := NewServiceCache()
	if err := cache.SeedPlan("", planJSONOf("null_resource.a")); err != nil {
		t.Fatal(err)
	}
	if !NewMacroService("terraform", cache, "").PlanSnapshot() {
		t.Error("PlanSnapshot() = false, want true for a stdin plan")
	}
	if NewMacroService("terraform", nil, "").PlanSnapshot() {
		t.Error("PlanSnapshot() = true, want false without a seeded plan")
	}
}

func TestMacroService_SeededPlan_ShouldReturnOnlyALoadedPlan(t *testing.T) {
	cache := NewServiceCache()
	if err := cache.SeedPlan("", planJSONOf("null_resource.a")); err != nil {
		t.Fatal(err)
	}
	service := NewMacroService("terraform", cache, "")
	if plan := service.SeededPlan(); plan == nil || len(plan.Changes) != 1 {
		t.Errorf("SeededPlan() = %+v, want the loaded plan", plan)
	}
	if commands := service.Commands(); len(commands) != 0 {
		t.Errorf("SeededPlan() recorded %v, want no command", commands)
	}
	if plan := NewMacroService("terraform", nil, "").SeededPlan(); plan != nil {
		t.Errorf("SeededPlan() = %+v, want nil without a loaded plan", plan)
	}
}

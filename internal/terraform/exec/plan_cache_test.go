package exec

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func planFixturePath(t *testing.T) string {
	t.Helper()
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve test file location")
	}
	return filepath.Join(filepath.Dir(filename), "..", "..", "..", "tests", "fixtures", "plan.json")
}

func TestPlan_WhenCacheHoldsSeededPlan_ShouldReturnItWithoutTerraform(t *testing.T) {
	cache := terraform.NewServiceCache()
	if err := cache.SeedPlan(planFixturePath(t), nil); err != nil {
		t.Fatalf("seeding plan: %v", err)
	}
	seeded, ok := cache.GetPlan()
	if !ok || len(seeded.Changes) == 0 {
		t.Fatalf("fixture plan not cached: ok=%v", ok)
	}
	svc := NewExecService(t.TempDir(), "/nonexistent/terraform", cache)

	got, err := svc.Plan(context.Background(), sdk.PlanOptions{})

	if err != nil {
		t.Fatalf("Plan() error = %v, want the seeded plan served from the cache", err)
	}
	if got != seeded {
		t.Errorf("Plan() returned %p with %d changes, want the cached plan %p with %d changes",
			got, len(got.Changes), seeded, len(seeded.Changes))
	}
}

func TestPlan_WhenCacheHoldsNoPlan_ShouldRunTerraform(t *testing.T) {
	svc := NewExecService(t.TempDir(), "/nonexistent/terraform", terraform.NewServiceCache())

	_, err := svc.Plan(context.Background(), sdk.PlanOptions{})

	if err == nil {
		t.Fatal("Plan() error = nil, want the missing terraform binary to surface")
	}
}

func TestPlan_GivenNewContext_ShouldNotReuseSeededPlan(t *testing.T) {
	cache := terraform.NewServiceCache()
	if err := cache.SeedPlan(planFixturePath(t), nil); err != nil {
		t.Fatal(err)
	}
	svc := NewExecService(t.TempDir(), "/nonexistent/terraform", cache)
	for _, dir := range []string{t.TempDir(), svc.workingDir} {
		scoped := svc.WithDir(dir)
		if _, err := scoped.Plan(context.Background(), sdk.PlanOptions{}); err == nil {
			t.Fatalf("new Context at %q reused the previous Context's seeded plan", dir)
		}
	}
	if _, err := svc.Plan(context.Background(), sdk.PlanOptions{}); err != nil {
		t.Fatalf("scoping a service discarded the initial Context's seed: %v", err)
	}
}

func TestPlan_WhenRereadAndSeededPlanFileChanged_ShouldReturnTheNewChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.json")
	writePlanFile(t, path, "null_resource.a")
	cache := terraform.NewServiceCache()
	if err := cache.SeedPlan(path, nil); err != nil {
		t.Fatal(err)
	}
	svc := NewExecService(t.TempDir(), "/nonexistent/terraform", cache)
	writePlanFile(t, path, "null_resource.a", "null_resource.b")

	got, err := svc.Plan(context.Background(), sdk.PlanOptions{Reread: true})

	if err != nil {
		t.Fatalf("Plan() error = %v, want the rewritten file served without terraform", err)
	}
	if len(got.Changes) != 2 {
		t.Errorf("Plan() returned %d changes, want the 2 in the rewritten file", len(got.Changes))
	}
}

func TestPlan_WhenRereadAndSeededPlanFileUnreadable_ShouldReturnTheError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.json")
	writePlanFile(t, path, "null_resource.a")
	cache := terraform.NewServiceCache()
	if err := cache.SeedPlan(path, nil); err != nil {
		t.Fatal(err)
	}
	svc := NewExecService(t.TempDir(), "/nonexistent/terraform", cache)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	_, err := svc.Plan(context.Background(), sdk.PlanOptions{Reread: true})

	if err == nil || !strings.Contains(err.Error(), "reading plan file") {
		t.Fatalf("Plan() error = %v, want the plan file read error, not a terraform run", err)
	}
}

func TestPlan_WhenRereadFailedAndFileFixed_ShouldNeverRunTerraformAndServeTheFixedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.json")
	writePlanFile(t, path, "null_resource.a")
	cache := terraform.NewServiceCache()
	if err := cache.SeedPlan(path, nil); err != nil {
		t.Fatal(err)
	}
	// The binary does not exist: any terraform run would fail with an exec error.
	svc := NewExecService(t.TempDir(), "/nonexistent/terraform", cache)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Plan(context.Background(), sdk.PlanOptions{Reread: true}); err == nil || !strings.Contains(err.Error(), "reading plan file") {
		t.Fatalf("Plan(Reread) error = %v, want the plan file read error", err)
	}

	for _, reread := range []bool{false, true} {
		got, err := svc.Plan(context.Background(), sdk.PlanOptions{Reread: reread})

		if got != nil || err == nil || !strings.Contains(err.Error(), "reading plan file") {
			t.Fatalf("Plan(Reread=%v) of the broken file = %v, %v; want the plan file read error, not the old plan or a terraform run", reread, got, err)
		}
	}

	writePlanFile(t, path, "null_resource.a", "null_resource.b")
	got, err := svc.Plan(context.Background(), sdk.PlanOptions{})

	if err != nil || got == nil || len(got.Changes) != 2 {
		t.Fatalf("Plan() after the fix = %v, %v; want the 2 changes of the fixed file without a terraform run", got, err)
	}
}

func TestPlan_WhenNotRereadAndSeededPlanFileChanged_ShouldReturnTheCachedPlan(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.json")
	writePlanFile(t, path, "null_resource.a")
	cache := terraform.NewServiceCache()
	if err := cache.SeedPlan(path, nil); err != nil {
		t.Fatal(err)
	}
	svc := NewExecService(t.TempDir(), "/nonexistent/terraform", cache)
	writePlanFile(t, path, "null_resource.a", "null_resource.b")

	got, err := svc.Plan(context.Background(), sdk.PlanOptions{})

	if err != nil || len(got.Changes) != 1 {
		t.Errorf("Plan() = %v changes, err %v; want the 1 cached change", got, err)
	}
}

func TestPlanSnapshot_ShouldBeTrueOnlyForAStdinPlan(t *testing.T) {
	fromStdin := terraform.NewServiceCache()
	if err := fromStdin.SeedPlan("", []byte(`{"format_version":"1.0","resource_changes":[]}`)); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		cache *terraform.ServiceCache
		want  bool
	}{
		{"Stdin", fromStdin, true},
		{"Empty", terraform.NewServiceCache(), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewExecService(t.TempDir(), "/nonexistent/terraform", tc.cache)
			if got := svc.PlanSnapshot(); got != tc.want {
				t.Errorf("PlanSnapshot() = %v, want %v", got, tc.want)
			}
		})
	}
}

func writePlanFile(t *testing.T, path string, addresses ...string) {
	t.Helper()
	var changes []string
	for _, addr := range addresses {
		changes = append(changes, fmt.Sprintf(`{"address": %q, "type": "null_resource", "name": "n",
		  "provider_name": "registry.terraform.io/hashicorp/null",
		  "change": {"actions": ["create"], "before": null, "after": {}, "after_unknown": {}}}`, addr))
	}
	doc := fmt.Sprintf(`{"format_version": "1.0", "terraform_version": "1.5.0", "planned_values": {}, "resource_changes": [%s]}`, strings.Join(changes, ","))
	if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestApplyRefusal_GivenAPlanSource_ShouldRefuseOnlyASeededPlan(t *testing.T) {
	const reason = "a JSON plan cannot be applied"
	fromFile := func(t *testing.T) (*ExecService, string) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "plan.json")
		writePlanFile(t, path, "null_resource.a")
		cache := terraform.NewServiceCache()
		if err := cache.SeedPlan(path, nil); err != nil {
			t.Fatal(err)
		}
		return NewExecService(t.TempDir(), "/nonexistent/terraform", cache), path
	}
	tests := []struct {
		name    string
		service func(t *testing.T) sdk.Service
		want    string
	}{
		{"File", func(t *testing.T) sdk.Service {
			svc, _ := fromFile(t)
			return svc
		}, reason},
		{"Stdin", func(t *testing.T) sdk.Service {
			cache := terraform.NewServiceCache()
			if err := cache.SeedPlan("", []byte(`{"format_version":"1.0","resource_changes":[]}`)); err != nil {
				t.Fatal(err)
			}
			return NewExecService(t.TempDir(), "/nonexistent/terraform", cache)
		}, reason},
		{"FileRereadFailed", func(t *testing.T) sdk.Service {
			svc, path := fromFile(t)
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.Plan(context.Background(), sdk.PlanOptions{Reread: true}); err == nil {
				t.Fatal("setup: the re-read of a removed file succeeded")
			}
			return svc
		}, reason},
		{"Empty", func(t *testing.T) sdk.Service {
			return NewExecService(t.TempDir(), "/nonexistent/terraform", terraform.NewServiceCache())
		}, ""},
		{"OtherDirectory", func(t *testing.T) sdk.Service {
			svc, _ := fromFile(t)
			return svc.WithDir(t.TempDir())
		}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, ok := tc.service(t).(*ExecService)
			if !ok {
				t.Fatal("setup: not an ExecService")
			}

			if got := svc.ApplyRefusal(); got != tc.want {
				t.Errorf("ApplyRefusal() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPlanJSON_WhenCacheHoldsSeededPlan_ShouldReturnTheGivenBytesWithoutTerraform(t *testing.T) {
	given := []byte(" \n{\"format_version\":\"1.0\",\"resource_changes\":[]}\t\n")
	tests := []struct {
		name string
		seed func(t *testing.T, c *terraform.ServiceCache) error
	}{
		{"File", func(t *testing.T, c *terraform.ServiceCache) error {
			path := filepath.Join(t.TempDir(), "plan.json")
			if err := os.WriteFile(path, given, 0o644); err != nil {
				t.Fatal(err)
			}
			return c.SeedPlan(path, nil)
		}},
		{"Stdin", func(_ *testing.T, c *terraform.ServiceCache) error { return c.SeedPlan("", given) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cache := terraform.NewServiceCache()
			if err := tc.seed(t, cache); err != nil {
				t.Fatal(err)
			}
			svc := NewExecService(t.TempDir(), "/nonexistent/terraform", cache)

			summary, got, err := svc.PlanJSON(context.Background(), sdk.PlanOptions{})

			if err != nil || !bytes.Equal(got, given) {
				t.Errorf("PlanJSON() = %q, %v; want the given bytes %q", got, err, given)
			}
			if summary == nil || !summary.Preseeded || !summary.Empty() {
				t.Errorf("PlanJSON() summary = %+v, want the given plan, preseeded and without changes", summary)
			}
		})
	}
}

func TestPlanJSON_WhenSeededPlanFileChanged_ShouldFollowPlan(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.json")
	writePlanFile(t, path, "null_resource.a")
	first := readFile(t, path)
	cache := terraform.NewServiceCache()
	if err := cache.SeedPlan(path, nil); err != nil {
		t.Fatal(err)
	}
	svc := NewExecService(t.TempDir(), "/nonexistent/terraform", cache)
	writePlanFile(t, path, "null_resource.a", "null_resource.b")
	second := readFile(t, path)

	summary, got, err := svc.PlanJSON(context.Background(), sdk.PlanOptions{})
	if err != nil || !bytes.Equal(got, first) || len(summary.Changes) != 1 {
		t.Fatalf("PlanJSON() = %+v, %q, %v; want the plan read at startup", summary, got, err)
	}

	summary, got, err = svc.PlanJSON(context.Background(), sdk.PlanOptions{Reread: true})
	if err != nil || !bytes.Equal(got, second) || len(summary.Changes) != 2 {
		t.Fatalf("PlanJSON(Reread) = %+v, %q, %v; want the new plan", summary, got, err)
	}
	plan, err := svc.Plan(context.Background(), sdk.PlanOptions{})
	if err != nil || len(plan.Changes) != 2 {
		t.Fatalf("Plan() after PlanJSON(Reread) = %v, %v; want the 2 new changes", plan, err)
	}
}

func TestPlanJSON_WhenRereadFails_ShouldReturnTheErrorUntilTheFileIsFixed(t *testing.T) {
	tests := []struct {
		name   string
		break_ func(path string) error
		want   string
	}{
		{"FileRemoved", os.Remove, "reading plan file"},
		{"FileInvalid", func(path string) error { return os.WriteFile(path, []byte("not json"), 0o644) }, "parsing plan JSON"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "plan.json")
			writePlanFile(t, path, "null_resource.a")
			cache := terraform.NewServiceCache()
			if err := cache.SeedPlan(path, nil); err != nil {
				t.Fatal(err)
			}
			svc := NewExecService(t.TempDir(), "/nonexistent/terraform", cache)
			if err := tc.break_(path); err != nil {
				t.Fatal(err)
			}

			for _, reread := range []bool{true, false} {
				summary, got, err := svc.PlanJSON(context.Background(), sdk.PlanOptions{Reread: reread})

				if summary != nil || got != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("PlanJSON(Reread=%v) = %+v, %q, %v; want no plan and %q", reread, summary, got, err, tc.want)
				}
			}

			writePlanFile(t, path, "null_resource.a", "null_resource.b")
			_, got, err := svc.PlanJSON(context.Background(), sdk.PlanOptions{})

			if err != nil || !bytes.Equal(got, readFile(t, path)) {
				t.Fatalf("PlanJSON() after the fix = %q, %v; want the fixed file's bytes", got, err)
			}
		})
	}
}

func TestPlanJSON_WhenCacheHoldsNoPlan_ShouldRunTerraform(t *testing.T) {
	svc := NewExecService(t.TempDir(), "/nonexistent/terraform", terraform.NewServiceCache())

	_, _, err := svc.PlanJSON(context.Background(), sdk.PlanOptions{})

	if err == nil || !strings.Contains(err.Error(), "/nonexistent/terraform") {
		t.Fatalf("PlanJSON() error = %v, want the missing terraform binary to surface", err)
	}
}

// showingTerraform is a fake terraform whose plan prints document in show -json. It
// logs its calls to the file "calls" in dir.
func showingTerraform(t *testing.T, document string) (svc *ExecService, dir string) {
	t.Helper()
	svc, dir = newConsoleService(t, `cd "$(dirname "$0")"
echo "$1" >> calls
case "$1" in
version) echo '{"terraform_version":"1.14.0"}' ;;
plan) exit 2 ;;
show) cat show.json ;;
esac`)
	if err := os.WriteFile(filepath.Join(dir, "show.json"), []byte(document), 0o600); err != nil {
		t.Fatal(err)
	}
	return svc, dir
}

func TestPlanJSON_GivenALiveRun_ShouldPlanOnceAndReturnTheSummaryOfTheBytes(t *testing.T) {
	source := filepath.Join(t.TempDir(), "plan.json")
	writePlanFile(t, source, "null_resource.a", "null_resource.b")
	document := " " + string(readFile(t, source)) + "\n"
	svc, dir := showingTerraform(t, document)

	summary, got, err := svc.PlanJSON(context.Background(), sdk.PlanOptions{})

	if err != nil || string(got) != document {
		t.Fatalf("PlanJSON() = %q, %v; want terraform's bytes %q", got, err, document)
	}
	want, err := terraform.LoadPlan([]byte(document))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(summary, want) {
		t.Errorf("summary = %+v, want that of the bytes %+v", summary, want)
	}
	calls := strings.Fields(string(readFile(t, filepath.Join(dir, "calls"))))
	if plans := slices.DeleteFunc(calls, func(call string) bool { return call == "version" }); !slices.Equal(plans, []string{"plan", "show"}) {
		t.Errorf("terraform calls = %q, want one plan and one show", plans)
	}
}

func TestPlanJSON_GivenAFormatThatCannotBeRead_ShouldReturnTheBytesWithTheError(t *testing.T) {
	const document = `{"format_version":"2.0","resource_changes":[]}`
	svc, _ := showingTerraform(t, document)

	summary, got, err := svc.PlanJSON(context.Background(), sdk.PlanOptions{})

	if summary != nil || string(got) != document || err == nil || !strings.HasPrefix(err.Error(), "reading plan file: parsing plan JSON") {
		t.Errorf("PlanJSON() = %+v, %q, %v; want no summary, the bytes and the parse error", summary, got, err)
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestPlan_GivenDriftWithoutResourceChanges_ShouldListItOnlyForARefreshOnlyRun(t *testing.T) {
	const document = `{"format_version":"1.2","applyable":true,"output_changes":{"o":{"actions":["create"],"before":null,"after":"a"}},` +
		`"resource_drift":[{"address":"local_file.a","mode":"managed","type":"local_file","name":"a","change":{"actions":["delete"],"before":{},"after":null}}]}`
	for name, tc := range map[string]struct {
		opts sdk.PlanOptions
		want []sdk.DriftChange
	}{
		"normal":       {sdk.PlanOptions{}, nil},
		"refresh-only": {sdk.PlanOptions{Refresh: sdk.RefreshOnly}, []sdk.DriftChange{{Address: "local_file.a", Action: sdk.ActionDelete}}},
	} {
		t.Run(name, func(t *testing.T) {
			svc, _ := showingTerraform(t, document)

			human, err := svc.Plan(context.Background(), tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			raw, data, err := svc.PlanJSON(context.Background(), tc.opts)
			if err != nil || string(data) != document {
				t.Fatalf("PlanJSON() = %q, %v; want terraform's bytes", data, err)
			}

			if !reflect.DeepEqual(human.Drift, tc.want) || !reflect.DeepEqual(raw.Drift, tc.want) {
				t.Errorf("Plan has drift %+v and PlanJSON %+v, want %+v", human.Drift, raw.Drift, tc.want)
			}
		})
	}
}

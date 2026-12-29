package exec

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func showCalls(t *testing.T, dir string) int {
	t.Helper()
	calls := strings.Fields(string(readFile(t, filepath.Join(dir, "calls"))))
	return len(slices.DeleteFunc(calls, func(call string) bool { return call != "show" }))
}

func TestStateList_WhenTerraformAnswers_ShouldReturnTheListItCached(t *testing.T) {
	svc, dir := showingTerraform(t, `{"format_version":"1.0","terraform_version":"1.14.0","values":{"root_module":{"resources":[
		{"address":"a.b","mode":"managed","type":"a","name":"b","values":{"id":"db-1"}}]}}}`)

	for i, opts := range [][]sdk.StateListOption{nil, nil, {sdk.SkipCache()}} {
		got, err := svc.StateList(context.Background(), opts...)
		if err != nil || len(got) != 1 {
			t.Fatalf("StateList() = %v, %v; want one resource", got, err)
		}
		if cached, _ := svc.cache.GetResources(); &got[0] != &cached[0] {
			t.Errorf("call %d: the list was built apart from the cached one", i+1)
		}
	}
	if got := showCalls(t, dir); got != 2 {
		t.Errorf("terraform show ran %d times, want 2: the first load and the refresh", got)
	}
}

func TestStateList_GivenAnEmptyState_ShouldReturnAnEmptyListAndAskTerraformOnce(t *testing.T) {
	svc, dir := showingTerraform(t, `{"format_version":"1.0"}`)
	for range 2 {
		if got, err := svc.StateList(context.Background()); err != nil || got == nil || len(got) != 0 {
			t.Fatalf("StateList() = %#v, %v; want an empty list", got, err)
		}
	}
	if got := showCalls(t, dir); got != 1 {
		t.Errorf("terraform show ran %d times, want once", got)
	}
}

package exec

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/terraform"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestExecService_GivenAStateFileThatBreaks_ShouldReportItsErrorAndNotAskTerraform(t *testing.T) {
	ctx := context.Background()
	const state = `{"version":4,"resources":[{"mode":"managed","type":"a","name":"file","instances":[{"attributes":{}}]}]}`
	for name, tc := range map[string]struct {
		broken    string
		opts      []sdk.StateListOption
		drop      func(*terraform.ServiceCache)
		wantError string
	}{
		"removed, then a refresh":    {"", []sdk.StateListOption{sdk.SkipCache()}, func(*terraform.ServiceCache) {}, "reading state file"},
		"removed, then an event":     {"", nil, (*terraform.ServiceCache).InvalidateAll, "reading state file"},
		"unparsable, then a refresh": {"not json", []sdk.StateListOption{sdk.SkipCache()}, func(*terraform.ServiceCache) {}, "parsing state"},
		"unparsable, then an event":  {"not json", nil, (*terraform.ServiceCache).InvalidateAll, "parsing state"},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state.json")
			write := func(data string) {
				t.Helper()
				if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			write(state)
			svc, dir := showingTerraform(t, `{"format_version":"1.0","values":{"root_module":{"resources":[
				{"address":"a.live","mode":"managed","type":"a","name":"live","values":{}}]}}}`)
			if err := svc.cache.SeedState(path, nil); err != nil {
				t.Fatal(err)
			}

			write(tc.broken)
			if tc.broken == "" {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			tc.drop(svc.cache)

			for range 2 {
				if got, err := svc.StateList(ctx, tc.opts...); err == nil || len(got) != 0 || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("StateList() = %v, %v; want no resource and %q", got, err, tc.wantError)
				}
			}
			if _, err := svc.Show(ctx, sdk.InstanceKey{Address: "a.file"}, ""); err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Errorf("Show() error = %v, want %q", err, tc.wantError)
			}

			write(state)
			if got, err := svc.StateList(ctx, sdk.SkipCache()); err != nil || len(got) != 1 || got[0].Address != "a.file" {
				t.Errorf("StateList() of the fixed file = %v, %v; want a.file", got, err)
			}
			if _, err := os.Stat(filepath.Join(dir, "calls")); !os.IsNotExist(err) {
				t.Errorf("terraform ran, want no call: %v", err)
			}
		})
	}
}

//go:build integration

package integration

import (
	"reflect"
	"testing"

	"github.com/lmarqs/terraform-ui/internal/terraform"
)

func TestStateFile_StatePullShowsWhatShowJSONShows(t *testing.T) {
	dir := copyFixture(t, "state-file")
	applyInDir(t, dir)
	terraformIn(t, dir, "taint", "terraform_data.numbers")
	shown, _ := terraformIn(t, dir, "show", "-json")
	pulled, _ := terraformIn(t, dir, "state", "pull")

	want, wantState, err := terraform.LoadState([]byte(shown))
	if err != nil {
		t.Fatal(err)
	}
	got, gotState, err := terraform.LoadState([]byte(pulled))
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != len(want) || len(want) != 24 {
		t.Fatalf("state pull lists %d resources and show -json %d, want the 24 of the fixture", len(got), len(want))
	}
	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("resource %d of state pull = %+v\nof show -json = %+v", i, got[i], want[i])
		}
		hidden, err := terraform.ShowResourceJSON(wantState, want[i].InstanceKey(), "")
		if err != nil {
			t.Fatal(err)
		}
		for _, reveal := range append([]string{""}, hidden.Sensitive...) {
			wantDetail, _ := terraform.ShowResourceJSON(wantState, want[i].InstanceKey(), reveal)
			gotDetail, err := terraform.ShowResourceJSON(gotState, want[i].InstanceKey(), reveal)
			if err != nil || !reflect.DeepEqual(gotDetail, wantDetail) {
				t.Errorf("%s revealing %q: state pull shows %+v, %v\nshow -json shows %+v", want[i].Address, reveal, gotDetail, err, wantDetail)
			}
		}
	}
}

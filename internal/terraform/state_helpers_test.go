package terraform

import (
	"encoding/json"
	"strings"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
)

func TestShowResourceJSON_GivenTerraformsMask_ShouldHideOnlyWhatIsSensitive(t *testing.T) {
	for name, tc := range map[string]struct {
		mask         string
		hidden, seen []string
	}{
		"marked attribute":    {`{"password":true}`, []string{"hunter2"}, []string{"prod", "db-1"}},
		"nested mark":         {`{"tags":{"env":true}}`, []string{"prod"}, []string{"hunter2", "db-1"}},
		"empty nested mask":   {`{"tags":{}}`, nil, []string{"prod", "hunter2", "db-1"}},
		"whole resource":      {`true`, []string{"hunter2", "prod", "db-1"}, nil},
		"unreadable mask":     {`{"password":`, []string{"hunter2", "prod", "db-1"}, nil},
		"mask of a bad kind":  {`"x"`, []string{"hunter2", "prod", "db-1"}, nil},
		"null mask":           {`null`, []string{"hunter2", "prod", "db-1"}, nil},
		"text as a mark":      {`{"password":"x"}`, []string{"hunter2", "prod", "db-1"}, nil},
		"number in an object": {`{"tags":{"env":1}}`, []string{"hunter2", "prod", "db-1"}, nil},
		"text in a list":      {`{"tags":[{"env":["x"]}]}`, []string{"hunter2", "prod", "db-1"}, nil},
		"nothing marked":      {`{"id":null,"password":false,"tags":[{},[],null,false]}`, nil, []string{"hunter2", "prod", "db-1"}},
		"no mask":             {``, nil, []string{"hunter2", "prod", "db-1"}},
	} {
		t.Run(name, func(t *testing.T) {
			state := &tfjson.State{Values: &tfjson.StateValues{RootModule: &tfjson.StateModule{Resources: []*tfjson.StateResource{{
				Address:         "a.b",
				AttributeValues: map[string]any{"id": "db-1", "password": "hunter2", "tags": map[string]any{"env": "prod"}},
				SensitiveValues: json.RawMessage(tc.mask),
			}}}}}
			got, err := ShowResourceJSON(state, "a.b")
			if err != nil {
				t.Fatal(err)
			}
			for _, text := range tc.hidden {
				if strings.Contains(got, text) {
					t.Errorf("shows %q:\n%s", text, got)
				}
			}
			for _, text := range tc.seen {
				if !strings.Contains(got, text) {
					t.Errorf("hides %q:\n%s", text, got)
				}
			}
		})
	}
}

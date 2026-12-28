package terraform

import (
	"encoding/json"
	"slices"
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
			got, err := ShowResourceJSON(state, "a.b", "")
			if err != nil {
				t.Fatal(err)
			}
			for _, text := range tc.hidden {
				if strings.Contains(got.Text, text) {
					t.Errorf("shows %q:\n%s", text, got.Text)
				}
			}
			for _, text := range tc.seen {
				if !strings.Contains(got.Text, text) {
					t.Errorf("hides %q:\n%s", text, got.Text)
				}
			}
		})
	}
}

func secretState(mask string) *tfjson.State {
	return &tfjson.State{Values: &tfjson.StateValues{RootModule: &tfjson.StateModule{Resources: []*tfjson.StateResource{{
		Address: "a.b",
		AttributeValues: map[string]any{
			"id": "db-1", "token": map[string]any{"env": "prod", "key": "s3cr3t"}, "password": "hunter2",
		},
		SensitiveValues: json.RawMessage(mask),
	}}}}}
}

func TestShowResourceJSON_GivenAnAttributeToReveal_ShouldShowOnlyThatOne(t *testing.T) {
	const mask = `{"password":true,"token":{"key":true},"gone":true}`
	for reveal, want := range map[string]struct{ password, token bool }{
		"":         {false, false},
		"password": {true, false},
		"token":    {false, true},
		"id":       {false, false},
		"gone":     {false, false},
	} {
		t.Run("reveal="+reveal, func(t *testing.T) {
			got, err := ShowResourceJSON(secretState(mask), "a.b", reveal)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(got.Text, `"password": "hunter2"`) != want.password {
				t.Errorf("want password shown = %t:\n%s", want.password, got.Text)
			}
			if strings.Contains(got.Text, `"env": "prod"`) != want.token || strings.Contains(got.Text, `"key": "s3cr3t"`) != want.token {
				t.Errorf("want the whole token shown = %t:\n%s", want.token, got.Text)
			}
			if !strings.Contains(got.Text, `"id": "db-1"`) || strings.Contains(got.Text, "gone") {
				t.Errorf("want the id, and no attribute that the values lack:\n%s", got.Text)
			}
			if names := []string{"password", "token"}; !slices.Equal(got.Sensitive, names) {
				t.Errorf("Sensitive = %q, want %q", got.Sensitive, names)
			}
		})
	}
}

func TestShowResourceJSON_GivenAnUnreadableMask_ShouldListEveryAttribute(t *testing.T) {
	for _, mask := range []string{`{"password":`, `{"token":{"key":"x"}}`, `true`} {
		t.Run(mask, func(t *testing.T) {
			got, err := ShowResourceJSON(secretState(mask), "a.b", "id")
			if err != nil {
				t.Fatal(err)
			}
			if names := []string{"id", "password", "token"}; !slices.Equal(got.Sensitive, names) {
				t.Errorf("Sensitive = %q, want %q", got.Sensitive, names)
			}
			if !strings.Contains(got.Text, "db-1") || strings.Contains(got.Text, "hunter2") || strings.Contains(got.Text, "s3cr3t") {
				t.Errorf("want only the id revealed:\n%s", got.Text)
			}
		})
	}
}

func TestShowResourceJSON_GivenHTMLCharacters_ShouldNotEscapeThem(t *testing.T) {
	state := &tfjson.State{Values: &tfjson.StateValues{RootModule: &tfjson.StateModule{Resources: []*tfjson.StateResource{{
		Address: "a.b", Type: "a", Name: "b", ProviderName: "p",
		AttributeValues: map[string]any{"password": `h<u>n&t"e\r`},
		SensitiveValues: json.RawMessage(`{"password":true}`),
	}}}}}

	got, err := ShowResourceJSON(state, "a.b", "password")
	if err != nil {
		t.Fatal(err)
	}

	want := `{
  "address": "a.b",
  "type": "a",
  "name": "b",
  "provider_name": "p",
  "values": {
    "password": "h<u>n&t\"e\\r"
  }
}`
	if got.Text != want {
		t.Errorf("text =\n%q\nwant\n%q", got.Text, want)
	}
}

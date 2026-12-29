package terraform

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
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
			got, err := ShowResourceJSON(state, sdk.InstanceKey{Address: "a.b"})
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
		"password": {true, false},
		"token":    {false, true},
	} {
		t.Run("reveal="+reveal, func(t *testing.T) {
			got, err := ShowResourceJSON(secretState(mask), sdk.InstanceKey{Address: "a.b"})
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(got.Text, "hunter2") || strings.Contains(got.Text, "s3cr3t") || strings.Contains(fmt.Sprintf("%+v", got), "hunter2") {
				t.Errorf("a value shows before it is revealed: %+v", got)
			}
			text := got.Reveal(reveal)
			if strings.Contains(text, `"password": "hunter2"`) != want.password {
				t.Errorf("want password shown = %t:\n%s", want.password, text)
			}
			if strings.Contains(text, `"env": "prod"`) != want.token || strings.Contains(text, `"key": "s3cr3t"`) != want.token {
				t.Errorf("want the whole token shown = %t:\n%s", want.token, text)
			}
			if !strings.Contains(text, `"id": "db-1"`) || strings.Contains(text, "gone") {
				t.Errorf("want the id, and no attribute that the values lack:\n%s", text)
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
			got, err := ShowResourceJSON(secretState(mask), sdk.InstanceKey{Address: "a.b"})
			if err != nil {
				t.Fatal(err)
			}
			if names := []string{"id", "password", "token"}; !slices.Equal(got.Sensitive, names) {
				t.Errorf("Sensitive = %q, want %q", got.Sensitive, names)
			}
			if text := got.Reveal("id"); !strings.Contains(text, "db-1") || strings.Contains(text, "hunter2") || strings.Contains(text, "s3cr3t") {
				t.Errorf("want only the id revealed:\n%s", text)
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

	got, err := ShowResourceJSON(state, sdk.InstanceKey{Address: "a.b"})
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
	if text := got.Reveal("password"); text != want {
		t.Errorf("text =\n%q\nwant\n%q", text, want)
	}
}

func TestShowResourceJSON_GivenASensitiveAttributeWithoutAName_ShouldNeverShowIt(t *testing.T) {
	for _, mask := range []string{`{"":true}`, `true`} {
		state := &tfjson.State{Values: &tfjson.StateValues{RootModule: &tfjson.StateModule{Resources: []*tfjson.StateResource{{
			Address: "a.b", AttributeValues: map[string]any{"": "hunter2"}, SensitiveValues: json.RawMessage(mask),
		}}}}}

		got, err := ShowResourceJSON(state, sdk.InstanceKey{Address: "a.b"})

		if err != nil || strings.Contains(got.Text, "hunter2") || !strings.Contains(got.Text, `"": "(sensitive)"`) {
			t.Errorf("mask %s: error %v, text =\n%s\nwant the value hidden", mask, err, got.Text)
		}
	}
}

const (
	showCurrent = `{"address":"module.m.db.x","type":"db","name":"x","values":{"id":"new-1","password":"hunter2"},"sensitive_values":{"password":true}}`
	showDeposed = `{"address":"module.m.db.x","type":"db","name":"x","deposed_key":"0000000a","values":{"id":"old-1","password":"hunter3"},"sensitive_values":{"password":true}}`
	rawCurrent  = `{"attributes":{"id":"new-1","password":"hunter2"},"sensitive_attributes":[[{"type":"get_attr","value":"password"}]]}`
	rawDeposed  = `{"deposed":"0000000a","attributes":{"id":"old-1","password":"hunter3"},"sensitive_attributes":[[{"type":"get_attr","value":"password"}]]}`
)

func TestLoadState_GivenACurrentAndADeposedObject_ShouldKeepThemApart(t *testing.T) {
	show := func(objects string) string {
		return `{"format_version":"1.0","terraform_version":"1.14.0","values":{"root_module":{"child_modules":[{"address":"module.m","resources":[` + objects + `]}]}}}`
	}
	raw := func(objects string) string {
		return `{"version":4,"resources":[{"module":"module.m","mode":"managed","type":"db","name":"x","instances":[` + objects + `]}]}`
	}
	for name, document := range map[string]string{
		"show, current first": show(showCurrent + "," + showDeposed),
		"show, deposed first": show(showDeposed + "," + showCurrent),
		"raw, current first":  raw(rawCurrent + "," + rawDeposed),
		"raw, deposed first":  raw(rawDeposed + "," + rawCurrent),
	} {
		t.Run(name, func(t *testing.T) {
			resources, state, err := LoadState([]byte(document))
			if err != nil || len(resources) != 2 {
				t.Fatalf("LoadState() = %v, %v; want two objects", resources, err)
			}
			want := map[string][2]string{"new-1": {"", "hunter2"}, "old-1": {"0000000a", "hunter3"}}
			for _, resource := range resources {
				id := resource.Values[0].Folded
				if resource.Deposed != want[id][0] {
					t.Errorf("%s: Deposed = %q, want %q", id, resource.Deposed, want[id][0])
				}
				got, err := ShowResourceJSON(state, resource.InstanceKey())
				if err != nil {
					t.Fatal(err)
				}
				if text := got.Reveal("password"); !strings.Contains(text, id) || !strings.Contains(text, want[id][1]) {
					t.Errorf("%s: details =\n%s\nwant its own id and %s", id, text, want[id][1])
				}
			}
			if _, err := ShowResourceJSON(state, sdk.InstanceKey{Address: "module.m.db.x", Deposed: "gone"}); err == nil {
				t.Error("an object that is gone gave the details of another")
			}
		})
	}
}

func stateValues(t *testing.T, values, mask string) []sdk.ResourceValue {
	t.Helper()
	resource := &tfjson.StateResource{Address: "a.b", SensitiveValues: json.RawMessage(mask)}
	if err := json.Unmarshal([]byte(values), &resource.AttributeValues); err != nil {
		t.Fatal(err)
	}
	return ParseStateResources(&tfjson.StateModule{Resources: []*tfjson.StateResource{resource}})[0].Values
}

func TestParseStateResources_ShouldListTheStringsThatAreNotSensitive(t *testing.T) {
	const values = `{"id":"VPC-0abc","n":1,"password":"hunter2","tags":{"env":"prod","key":"s3cr3t"}}`
	const rules = `{"rules":[{"cidr":"10.0.0.0/8"},{"cidr":"hunter2"}]}`
	for name, tc := range map[string]struct {
		values, mask string
		want         []sdk.ResourceValue
	}{
		"marked attribute and marked key": {values, `{"password":true,"tags":{"key":true}}`, []sdk.ResourceValue{{Path: "id", Folded: "vpc-0abc"}, {Path: "tags.env", Folded: "prod"}}},
		"whole resource":                  {values, `true`, nil},
		"unreadable mask":                 {values, `{"password":`, nil},
		"unreadable leaf":                 {values, `{"tags":{"env":1}}`, nil},
		"no mask":                         {`{"b":"2","a":"1"}`, ``, []sdk.ResourceValue{{Path: "a", Folded: "1"}, {Path: "b", Folded: "2"}}},
		"only strings with text":          {`{"a":"","b":null,"c":true,"d":1.5,"e":[],"f":{}}`, `{}`, nil},
		"no values":                       {`null`, `{}`, nil},
		"list":                            {rules, `{"rules":[{},{"cidr":true}]}`, []sdk.ResourceValue{{Path: "rules[0].cidr", Folded: "10.0.0.0/8"}}},
		"list without marks":              {rules, `{"rules":[]}`, []sdk.ResourceValue{{Path: "rules[0].cidr", Folded: "10.0.0.0/8"}, {Path: "rules[1].cidr", Folded: "hunter2"}}},
		"marked list":                     {rules, `{"rules":true}`, nil},
		"marked list in a list":           {`{"a":[["x"],["y"]]}`, `{"a":[[false],true]}`, []sdk.ResourceValue{{Path: "a[0][0]", Folded: "x"}}},
		"object mask over a list":         {rules, `{"rules":{"cidr":true}}`, nil},
		"list mask over an object":        {values, `{"password":true,"tags":[true]}`, []sdk.ResourceValue{{Path: "id", Folded: "vpc-0abc"}}},
		"object mask over a string":       {`{"a":"x","b":"y"}`, `{"a":{"k":true}}`, []sdk.ResourceValue{{Path: "b", Folded: "y"}}},
		"list mask of another length":     {rules, `{"rules":[{"cidr":true}]}`, nil},
		"misfit that marks nothing":       {`{"a":"x","b":{"c":"y"}}`, `{"a":{"k":false},"b":[false]}`, []sdk.ResourceValue{{Path: "a", Folded: "x"}, {Path: "b.c", Folded: "y"}}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := stateValues(t, tc.values, tc.mask); !slices.Equal(got, tc.want) {
				t.Errorf("Values = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLoadState_GivenARawStateWithSensitivePaths_ShouldListNoValueOfThem(t *testing.T) {
	resources, _, err := LoadState([]byte(`{"version":4,"resources":[{"mode":"managed","type":"db","name":"x","instances":[{
		"attributes":{"id":"DB-1","password":"hunter2"},
		"sensitive_attributes":[[{"type":"get_attr","value":"password"}]]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if want := []sdk.ResourceValue{{Path: "id", Folded: "db-1"}}; !slices.Equal(resources[0].Values, want) {
		t.Errorf("Values = %v, want %v", resources[0].Values, want)
	}
}

func TestResource_GivenValues_ShouldLeaveThemOutOfJSON(t *testing.T) {
	got, err := json.Marshal(sdk.Resource{Address: "a.b", Values: []sdk.ResourceValue{{Path: "id", Folded: "vpc-0abc"}}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(got), "vpc-0abc") {
		t.Errorf("JSON holds a value: %s", got)
	}
}

func BenchmarkParseStateResources(b *testing.B) {
	module := &tfjson.StateModule{}
	for i := range 5000 {
		values := make(map[string]any, 50)
		for j := range 50 {
			values[fmt.Sprintf("attribute_%02d", j)] = fmt.Sprintf("arn:aws:iam::123456789012:role/Service-%d-%d", i, j)
		}
		module.Resources = append(module.Resources, &tfjson.StateResource{
			Address: fmt.Sprintf("aws_iam_role.r%d", i), AttributeValues: values,
			SensitiveValues: json.RawMessage(`{"attribute_07":true}`),
		})
	}
	for b.Loop() {
		ParseStateResources(module)
	}
}

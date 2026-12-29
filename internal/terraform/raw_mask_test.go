package terraform

import (
	"slices"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func loadRawAttributes(t *testing.T, attributes, paths string) ([]sdk.ResourceValue, sdk.ResourceDetail) {
	t.Helper()
	return loadOne(t, `{"version":4,"resources":[{"mode":"managed","type":"db","name":"x","instances":[{"attributes":`+attributes+`,"sensitive_attributes":`+paths+`}]}]}`)
}

func loadOne(t *testing.T, document string) ([]sdk.ResourceValue, sdk.ResourceDetail) {
	t.Helper()
	resources, state, err := LoadState([]byte(document))
	if err != nil || len(resources) != 1 {
		t.Fatalf("LoadState() = %v, %v; want one resource", resources, err)
	}
	detail, err := ShowResourceJSON(state, resources[0].InstanceKey(), "")
	if err != nil {
		t.Fatal(err)
	}
	return resources[0].Values, detail
}

func TestLoadState_GivenNestedMarks_ShouldFindTheSameValuesInARawStateAsInShowJSON(t *testing.T) {
	const attributes = `{"id":"db-1",
		"tags":{"env":"prod","key":"hunter2"},
		"rules":[{"cidr":"10.0.0.0/8","secret":"hunter3"},{"cidr":"10.1.0.0/16","secret":"open"}],
		"names":["public","hunter4"],
		"deep":{"a":{"b":["x","hunter5"],"c":"y"}}}`
	for name, tc := range map[string]struct {
		paths, mask string
		want        []string
		sensitive   []string
	}{
		"object": {
			`[[{"type":"get_attr","value":"tags"},{"type":"get_attr","value":"key"}]]`,
			`{"tags":{"key":true},"rules":[{},{}],"names":[false,false],"deep":{"a":{"b":[false,false]}}}`,
			[]string{"deep.a.b[0]", "deep.a.b[1]", "deep.a.c", "id", "names[0]", "names[1]", "rules[0].cidr", "rules[0].secret", "rules[1].cidr", "rules[1].secret", "tags.env"},
			[]string{"tags"},
		},
		"map, lists and deeper": {
			`[[{"type":"get_attr","value":"tags"},{"type":"index","value":{"value":"key","type":"string"}}],
			  [{"type":"get_attr","value":"rules"},{"type":"index","value":{"value":0,"type":"number"}},{"type":"get_attr","value":"secret"}],
			  [{"type":"get_attr","value":"names"},{"type":"index","value":{"value":1,"type":"number"}}],
			  [{"type":"get_attr","value":"deep"},{"type":"get_attr","value":"a"},{"type":"get_attr","value":"b"},{"type":"index","value":{"value":1,"type":"number"}}]]`,
			`{"tags":{"key":true},"rules":[{"secret":true},{}],"names":[false,true],"deep":{"a":{"b":[false,true]}}}`,
			[]string{"deep.a.b[0]", "deep.a.c", "id", "names[0]", "rules[0].cidr", "rules[1].cidr", "rules[1].secret", "tags.env"},
			[]string{"deep", "names", "rules", "tags"},
		},
		"a part and then all of it": {
			`[[{"type":"get_attr","value":"tags"},{"type":"get_attr","value":"key"}],[{"type":"get_attr","value":"tags"}],[{"type":"get_attr","value":"tags"},{"type":"get_attr","value":"env"}]]`,
			`{"tags":true,"rules":[{},{}],"names":[false,false],"deep":{"a":{"b":[false,false]}}}`,
			[]string{"deep.a.b[0]", "deep.a.b[1]", "deep.a.c", "id", "names[0]", "names[1]", "rules[0].cidr", "rules[0].secret", "rules[1].cidr", "rules[1].secret"},
			[]string{"tags"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			raw, rawDetail := loadRawAttributes(t, attributes, tc.paths)
			show, showDetail := loadOne(t, `{"format_version":"1.0","terraform_version":"1.14.0","values":{"root_module":{"resources":[{
				"address":"db.x","mode":"managed","type":"db","name":"x","values":`+attributes+`,"sensitive_values":`+tc.mask+`}]}}}`)

			if !slices.Equal(raw, show) {
				t.Errorf("raw state finds %v\nshow JSON finds %v", raw, show)
			}
			var paths []string
			for _, value := range raw {
				paths = append(paths, value.Path)
			}
			if !slices.Equal(paths, tc.want) {
				t.Errorf("paths = %q\nwant %q", paths, tc.want)
			}
			if !slices.Equal(rawDetail.Sensitive, tc.sensitive) || !slices.Equal(showDetail.Sensitive, tc.sensitive) {
				t.Errorf("sensitive = %q in raw state and %q in show JSON, want %q", rawDetail.Sensitive, showDetail.Sensitive, tc.sensitive)
			}
			if strings.Contains(rawDetail.Text, `"env"`) {
				t.Errorf("the details show part of a sensitive attribute:\n%s", rawDetail.Text)
			}
		})
	}
}

func TestLoadState_GivenARawPathThatDoesNotSurelyResolve_ShouldHideTheWholeAttribute(t *testing.T) {
	const list, object = `["x","hunter2"]`, `{"k":"hunter2","l":"x","0":"y"}`
	index := func(value string) string { return `,{"type":"index","value":` + value + `}` }
	attr := func(name string) string { return `,{"type":"get_attr","value":` + name + `}` }
	for name, tc := range map[string]struct{ value, steps string }{
		"unknown step":                {object, `,{"type":"splat","value":"k"}`},
		"step without a type":         {object, `,{"value":"k"}`},
		"attribute that is missing":   {object, attr(`"gone"`)},
		"attribute that is a number":  {object, attr(`0`)},
		"attribute that is null":      {object, attr(`null`)},
		"attribute of a list":         {list, attr(`"1"`)},
		"attribute of a string":       {`"hunter2"`, attr(`"k"`)},
		"attribute of null":           {`null`, attr(`"k"`)},
		"key of a list":               {list, index(`{"value":"1","type":"string"}`)},
		"key that is missing":         {object, index(`{"value":"gone","type":"string"}`)},
		"number of an object":         {object, index(`{"value":0,"type":"number"}`)},
		"index past the end":          {list, index(`{"value":2,"type":"number"}`)},
		"negative index":              {list, index(`{"value":-1,"type":"number"}`)},
		"fraction":                    {list, index(`{"value":0.5,"type":"number"}`)},
		"fraction that rounds to one": {list, index(`{"value":0.99999999999999999999,"type":"number"}`)},
		"index without a value":       {list, index(`{"type":"number"}`)},
		"null index":                  {list, index(`{"value":null,"type":"number"}`)},
		"index without a type":        {list, index(`{"value":1}`)},
		"index of another type":       {list, index(`{"value":1,"type":"string"}`)},
		"text as a number":            {list, index(`{"value":"1","type":"number"}`)},
		"boolean index":               {list, index(`{"value":true,"type":"bool"}`)},
		"bare index":                  {list, index(`1`)},
		"element of a set of strings": {list, index(`{"value":"hunter2","type":"string"}`)},
		"element of a set of objects": {`[{"k":"hunter2","l":"x"}]`, index(`{"value":{"k":"hunter2","l":"x"},"type":["object",{"k":"string","l":"string"}]}`) + attr(`"k"`)},
		"misfit below a good step":    {`{"a":["x","hunter2"],"b":"y"}`, attr(`"a"`) + attr(`"k"`)},
		"misfit in a dynamic value":   {`{"value":{"k":"hunter2","l":"x"},"type":["object",{"k":"string","l":"string"}]}`, attr(`"value"`) + attr(`"k"`)},
		"sorted dynamic value":        {`{"type":["object",{"k":"string","l":"string"}],"value":{"k":"hunter2","l":"x"}}`, attr(`"k"`)},
		"sorted dynamic, key type":    {`{"type":["object",{"type":"string","l":"string"}],"value":{"type":"hunter2","l":"x"}}`, attr(`"type"`)},
		"sorted dynamic, key value":   {`{"type":["object",{}],"value":{"value":{"k":"hunter2"},"k":"x"}}`, attr(`"value"`) + attr(`"k"`)},
		"sorted dynamic, index":       {`{"type":["tuple",["string","string"]],"value":["x","hunter2"]}`, index(`{"value":1,"type":"number"}`)},
		"sorted dynamic below a step": {`{"a":{"type":["object",{}],"value":{"type":"hunter2"}},"b":"x"}`, attr(`"a"`) + attr(`"type"`)},
	} {
		for order, paths := range map[string][2]string{
			"alone":             {"", ""},
			"after a good one":  {`[{"type":"get_attr","value":"a"}` + attr(`"l"`) + `],`, ""},
			"before a good one": {"", `,[{"type":"get_attr","value":"a"}` + attr(`"l"`) + `]`},
		} {
			t.Run(name+"/"+order, func(t *testing.T) {
				values, detail := loadRawAttributes(t, `{"id":"db-1","a":`+tc.value+`}`,
					`[`+paths[0]+`[{"type":"get_attr","value":"a"}`+tc.steps+`]`+paths[1]+`]`)

				if want := []sdk.ResourceValue{{Path: "id", Folded: "db-1"}}; !slices.Equal(values, want) {
					t.Errorf("Values = %v, want %v", values, want)
				}
				if !slices.Equal(detail.Sensitive, []string{"a"}) || strings.Contains(detail.Text, "hunter2") {
					t.Errorf("sensitive = %q, details =\n%s\nwant a hidden", detail.Sensitive, detail.Text)
				}
			})
		}
	}
}

package terraform

import (
	"slices"
	"strings"
	"testing"

	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func TestLoadState_GivenARawState_ShouldAddressEveryResourceAsTerraformDoes(t *testing.T) {
	resources, _, err := LoadState([]byte(`{"version":4,"resources":[
		{"mode":"data","type":"ami","name":"a","instances":[{"attributes":{}}]},
		{"mode":"data","type":"ami","name":"b","instances":[{"index_key":10,"attributes":{}}]},
		{"module":"module.m[\"k\\\"1\"]","mode":"data","type":"ami","name":"c","instances":[{"index_key":"x","attributes":{}}]},
		{"mode":"managed","type":"vm","name":"d","instances":[
			{"index_key":"q\"uote","attributes":{}},{"index_key":"back\\slash","attributes":{}},{"index_key":"${x}","attributes":{}},{"index_key":"ünï","attributes":{}}]}]}`))
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, resource := range resources {
		got = append(got, resource.Address)
	}

	want := []string{"data.ami.a", "data.ami.b[10]", `module.m["k\"1"].data.ami.c["x"]`,
		`vm.d["q\"uote"]`, `vm.d["back\\slash"]`, `vm.d["$${x}"]`, `vm.d["ünï"]`}
	if !slices.Equal(got, want) {
		t.Errorf("addresses = %q\nwant %q", got, want)
	}
}

func TestLoadState_GivenARawState_ShouldNameTheProviderWithoutItsConfiguration(t *testing.T) {
	for provider, want := range map[string]string{
		`provider[\"registry.terraform.io/hashicorp/local\"]`:                "registry.terraform.io/hashicorp/local",
		`provider[\"registry.terraform.io/hashicorp/local\"].other`:          "registry.terraform.io/hashicorp/local",
		`module.m.provider[\"registry.terraform.io/hashicorp/local\"]`:       "registry.terraform.io/hashicorp/local",
		`module.m.provider[\"registry.terraform.io/hashicorp/local\"].other`: "registry.terraform.io/hashicorp/local",
		`provider.local`: "provider.local",
	} {
		resources, _, err := LoadState([]byte(`{"version":4,"resources":[{"mode":"managed","type":"vm","name":"x","provider":"` + provider + `","instances":[{"attributes":{}}]}]}`))
		if err != nil || len(resources) != 1 || resources[0].ProviderName != want {
			t.Errorf("%s: LoadState() = %+v, %v; want provider %q", provider, resources, err, want)
		}
	}
}

func TestLoadState_GivenARawStateWithATaintedResource_ShouldShowItTainted(t *testing.T) {
	resources, state, err := LoadState([]byte(`{"version":4,"resources":[{"mode":"managed","type":"vm","name":"x","instances":[
		{"index_key":0,"status":"tainted","attributes":{}},{"index_key":1,"attributes":{}}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{true, false} {
		detail, err := ShowResourceJSON(state, resources[i].InstanceKey(), "")
		if err != nil {
			t.Fatal(err)
		}
		if resources[i].Tainted != want || strings.Contains(detail.Text, `"tainted": true`) != want {
			t.Errorf("%s: Tainted = %v, want %v, details =\n%s", resources[i].Address, resources[i].Tainted, want, detail.Text)
		}
	}
}

func TestLoadState_GivenARawStateWithDynamicValues_ShouldShowThemWithoutTheirType(t *testing.T) {
	for name, tc := range map[string]struct{ raw, show string }{
		"string":              {`{"value":"x","type":"string"}`, `"x"`},
		"null":                {`{"value":null,"type":"string"}`, `null`},
		"empty collections":   {`{"value":{"l":[],"m":{}},"type":["object",{"l":["tuple",[]],"m":["object",{}]}]}`, `{"l":[],"m":{}}`},
		"below a block":       {`[{"k":{"value":true,"type":"bool"}}]`, `[{"k":true}]`},
		"holding their names": {`{"value":{"type":"A","value":"10.0.0.1"},"type":["object",{"type":"string","value":"string"}]}`, `{"type":"A","value":"10.0.0.1"}`},
		"not dynamic":         {`{"type":"A","value":"10.0.0.1"}`, `{"type":"A","value":"10.0.0.1"}`},
	} {
		t.Run(name, func(t *testing.T) {
			_, got := loadRawAttributes(t, `{"a":`+tc.raw+`}`, `[]`)
			_, want := loadOne(t, showJSONOf(`{"a":`+tc.show+`}`, `{}`))
			if got.Text != want.Text {
				t.Errorf("raw state shows\n%s\nshow JSON shows\n%s", got.Text, want.Text)
			}
		})
	}
}

func TestLoadState_GivenAMarkInsideADynamicValue_ShouldHideWhatShowJSONHides(t *testing.T) {
	const paths = `[[{"type":"get_attr","value":"a"},{"type":"get_attr","value":"list"},{"type":"index","value":{"value":1,"type":"number"}}],
		[{"type":"get_attr","value":"a"},{"type":"get_attr","value":"value"}]]`
	raw, rawDetail := loadRawAttributes(t, `{"a":{"value":{"list":["x","hunter2"],"open":"y","value":"hunter3"},
		"type":["object",{"list":["tuple",["string","string"]],"open":"string","value":"string"}]}}`, paths)
	show, showDetail := loadOne(t, showJSONOf(`{"a":{"list":["x","hunter2"],"open":"y","value":"hunter3"}}`, `{"a":{"list":[false,true],"value":true}}`))

	want := []sdk.ResourceValue{{Path: "a.list[0]", Folded: "x"}, {Path: "a.open", Folded: "y"}}
	if !slices.Equal(raw, want) || !slices.Equal(show, want) {
		t.Errorf("raw state finds %v and show JSON %v, want %v", raw, show, want)
	}
	if rawDetail.Text != showDetail.Text || strings.Contains(rawDetail.Text, "hunter") || !slices.Equal(rawDetail.Sensitive, []string{"a"}) {
		t.Errorf("sensitive = %q, details =\n%s\nwant a hidden as in\n%s", rawDetail.Sensitive, rawDetail.Text, showDetail.Text)
	}
}

func TestLoadState_GivenNumbers_ShouldShowThemAsTheFileWritesThem(t *testing.T) {
	const attributes = `{"big":12345678901234567890,"exact":9007199254740993,"list":[1000000,1000000000000000000000000,0.0000001,1.5]}`
	_, raw := loadRawAttributes(t, attributes, `[]`)
	_, show := loadOne(t, showJSONOf(attributes, `{}`))

	for format, detail := range map[string]sdk.ResourceDetail{"raw state": raw, "show JSON": show} {
		for _, number := range []string{"12345678901234567890", "9007199254740993", " 1000000,", " 1000000000000000000000000,", " 0.0000001,", " 1.5\n"} {
			if !strings.Contains(detail.Text, number) {
				t.Errorf("%s does not show %q:\n%s", format, number, detail.Text)
			}
		}
	}
}

func showJSONOf(values, mask string) string {
	return `{"format_version":"1.0","terraform_version":"1.14.0","values":{"root_module":{"resources":[{
		"address":"db.x","mode":"managed","type":"db","name":"x","values":` + values + `,"sensitive_values":` + mask + `}]}}}`
}

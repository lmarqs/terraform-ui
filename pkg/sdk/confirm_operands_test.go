package sdk_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/lmarqs/terraform-ui/pkg/sdk"
)

func addresses(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("aws_x.w[%d]", i)
	}
	return out
}

func TestConfirmOperands(t *testing.T) {
	const five = "  aws_x.w[0]\n  aws_x.w[1]\n  aws_x.w[2]\n  aws_x.w[3]\n  aws_x.w[4]"
	for _, tc := range []struct {
		name           string
		count          int
		marked         []string
		subject, names string
	}{
		{"one", 1, addresses(1), "aws_x.w[0]", ""},
		{"two", 2, addresses(2), "2 resources", "  aws_x.w[0]\n  aws_x.w[1]"},
		{"at the limit", 5, addresses(5), "5 resources", five},
		{"no list to point to", 6, nil, "6 resources", five + "\n  aws_x.w[5]"},
		{"over the limit, all marked", 30, addresses(30), "30 resources", five + "\n  and 25 more, marked as pinned in the list"},
		{"unmarked ones first", 7, addresses(6), "7 resources", "  aws_x.w[6]\n  aws_x.w[0]\n  aws_x.w[1]\n  aws_x.w[2]\n  aws_x.w[3]\n  and 2 more, marked as pinned in the list"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			subject, names := sdk.ConfirmOperands(addresses(tc.count), tc.marked)
			if subject != tc.subject || names != tc.names {
				t.Errorf("ConfirmOperands() = %q, %q, want %q, %q", subject, names, tc.subject, tc.names)
			}
		})
	}
}

func TestConfirmNamesAll(t *testing.T) {
	wide := func(cells int) string { return strings.Repeat("w", cells) }
	for _, tc := range []struct {
		name      string
		addresses []string
		want      bool
	}{
		{"one that fits the question", []string{wide(600)}, true},
		{"one that is cut", []string{wide(601)}, false},
		{"as many as the prompt lists", addresses(5), true},
		{"one more than it lists", addresses(6), false},
		{"several that fit a line", []string{wide(110), "aws_x.w"}, true},
		{"several with one that is cut", []string{wide(111), "aws_x.w"}, false},
	} {
		if got := sdk.ConfirmNamesAll(tc.addresses); got != tc.want {
			t.Errorf("%s: ConfirmNamesAll() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestRefuseUnlisted(t *testing.T) {
	wide := func(cells int) []string { return []string{strings.Repeat("w", cells)} }
	for _, tc := range []struct {
		name     string
		unlisted []string
		operands int
		refused  bool
	}{
		{"none", nil, 9, false},
		{"as many as it names", addresses(5), 9, false},
		{"whole beside another operand", wide(110), 2, false},
		{"cut beside another operand", wide(111), 2, true},
		{"whole on its own", wide(600), 1, false},
		{"cut on its own", wide(601), 1, true},
	} {
		if refused := sdk.RefuseUnlisted("tainted", tc.unlisted, tc.operands) != nil; refused != tc.refused {
			t.Errorf("%s: refused = %v, want %v", tc.name, refused, tc.refused)
		}
	}
	got := sdk.RefuseUnlisted("tainted", addresses(7), 7)().(sdk.ActionRefusedMsg).Reason
	want := "Nothing tainted: 7 pins match nothing in the list, and a confirmation cannot name every one in full\n" +
		"  aws_x.w[0]\n  aws_x.w[1]\n  aws_x.w[2]\n  aws_x.w[3]\n  aws_x.w[4]\n  and 2 more"
	if got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestConfirmSkipped(t *testing.T) {
	for count, want := range map[int]string{
		0: "",
		2: "Kept: aws_x.w[0]\nKept: aws_x.w[1]",
		5: "Kept: aws_x.w[0]\nKept: aws_x.w[1]\nKept: and 3 more",
	} {
		if got := sdk.ConfirmSkipped("Kept", addresses(count)); got != want {
			t.Errorf("ConfirmSkipped(%d pins) = %q, want %q", count, got, want)
		}
	}
}

func TestConfirmOperands_GivenNoListToPointTo_ShouldKeepLongAddressesWhole(t *testing.T) {
	long := "aws_x." + strings.Repeat("w", 700)
	if subject, _ := sdk.ConfirmOperands([]string{long}, nil); subject != long {
		t.Errorf("subject = %q, want the whole address", subject)
	}
	if _, names := sdk.ConfirmOperands([]string{long, "aws_x.other"}, nil); names != "  "+long+"\n  aws_x.other" {
		t.Errorf("names = %q, want both whole addresses", names)
	}
}

func TestConfirmOperands_GivenALongAddress_ShouldCutItsMiddle(t *testing.T) {
	cut := func(count int, address string) string {
		list := []string{address, "aws_x.other"}[:count]
		subject, names := sdk.ConfirmOperands(list, list)
		if count == 1 {
			return subject
		}
		return strings.TrimPrefix(strings.Split(names, "\n")[0], "  ")
	}
	for count, limit := range map[int]int{1: 600, 2: 110} {
		fits := "aws_x." + strings.Repeat("w", limit-len("aws_x."))
		if got := cut(count, fits); got != fits {
			t.Errorf("an address of %d cells among %d was cut to %q", limit, count, got)
		}
		for _, key := range []string{strings.Repeat("k", 700), strings.Repeat("界", 700)} {
			got := cut(count, `module.app["`+key+`"].aws_x.web[7]`)
			if !strings.HasPrefix(got, `module.app["`) || !strings.HasSuffix(got, `"].aws_x.web[7]`) || !strings.Contains(got, "…") {
				t.Errorf("cut address = %q, want its start and end around …", got)
			}
			if width := ansi.StringWidth(got); width > limit {
				t.Errorf("cut address takes %d cells, want at most %d", width, limit)
			}
		}
	}
}

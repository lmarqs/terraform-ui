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
		marked         bool
		subject, names string
	}{
		{"one", 1, true, "aws_x.w[0]", ""},
		{"two", 2, true, "2 resources", "  aws_x.w[0]\n  aws_x.w[1]"},
		{"at the limit", 5, true, "5 resources", five},
		{"over the limit", 6, false, "6 resources", five + "\n  and 1 more"},
		{"over the limit, all marked", 30, true, "30 resources", five + "\n  and 25 more, marked as pinned in the list"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			subject, names := sdk.ConfirmOperands(addresses(tc.count), tc.marked)
			if subject != tc.subject || names != tc.names {
				t.Errorf("ConfirmOperands() = %q, %q, want %q, %q", subject, names, tc.subject, tc.names)
			}
		})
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

func TestConfirmOperands_GivenALongAddress_ShouldCutItsMiddle(t *testing.T) {
	cut := func(count int, address string) string {
		list := []string{address, "aws_x.other"}[:count]
		subject, names := sdk.ConfirmOperands(list, false)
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

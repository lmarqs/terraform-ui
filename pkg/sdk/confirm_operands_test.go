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

func wide(cells int) string { return strings.Repeat("w", cells) }

func names(from, to int) string {
	return "  " + strings.Join(addresses(to)[from:], "\n  ")
}

func TestConfirmOperands(t *testing.T) {
	const skipped = "Kept: a\nKept: b"
	for _, tc := range []struct {
		name           string
		count          int
		marked         []string
		skipped        string
		subject, names string
	}{
		{"one", 1, addresses(1), "", "aws_x.w[0]", ""},
		{"two", 2, addresses(2), "", "2 resources", names(0, 2)},
		{"as many as fit", 19, addresses(19), "", "19 resources", names(0, 19)},
		{"no list to point to", 30, nil, "", "30 resources", names(0, 30)},
		{"one more than fits", 20, addresses(20), "", "20 resources", names(0, 18) + "\n  and 2 more, marked as pinned in the list"},
		{"as many as fit below the skipped pins", 17, addresses(17), skipped, "17 resources", names(0, 17)},
		{"one more than fits below the skipped pins", 18, addresses(18), skipped, "18 resources", names(0, 16) + "\n  and 2 more, marked as pinned in the list"},
		{"no name fits below the skipped pins", 2, addresses(2), strings.Repeat("Kept: a\n", 20), "2 resources", "  and 2 more, marked as pinned in the list"},
		{"unmarked ones first", 30, addresses(29), "", "30 resources", "  aws_x.w[29]\n" + names(0, 17) + "\n  and 12 more, marked as pinned in the list"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			subject, names, _ := sdk.DefaultScreen.ConfirmOperands(sdk.BatchTaint, addresses(tc.count), tc.marked, tc.skipped)
			if subject != tc.subject || names != tc.names {
				t.Errorf("ConfirmOperands() = %q, %q, want %q, %q", subject, names, tc.subject, tc.names)
			}
		})
	}
}

func TestConfirmNamesAll(t *testing.T) {
	for _, tc := range []struct {
		name      string
		addresses []string
		skipped   string
		want      bool
	}{
		{"one that fits", []string{wide(1400)}, "", true},
		{"one that does not", []string{wide(1500)}, "", false},
		{"one that fits only without the skipped pins", []string{wide(1400)}, "Kept: a", false},
		{"as many as fit", addresses(19), "", true},
		{"one more than fits", addresses(20), "", false},
		{"as many as fit below a skipped pin", addresses(18), "Kept: a", true},
		{"one more than fits below a skipped pin", addresses(19), "Kept: a", false},
		{"a wide one that would run off the screen", []string{"aws_x.a", `module.app["` + strings.Repeat("界", 150) + `"].aws_x.web`}, "", false},
		{"a last name that leaves no room for the answer", append(addresses(18), "aws_x."+wide(66)), "", false},
	} {
		if got := sdk.DefaultScreen.ConfirmNamesAll(sdk.BatchTaint, tc.addresses, tc.skipped); got != tc.want {
			t.Errorf("%s: ConfirmNamesAll() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestRefuseBatch(t *testing.T) {
	for _, tc := range []struct {
		name            string
		count, unlisted int
		skipped         string
		refused         bool
	}{
		{"none", 30, 0, "", false},
		{"all named", 19, 19, "", false},
		{"no list for the rest", 20, 20, "", true},
		{"named ahead of the listed ones", 30, 18, "", false},
		{"no row left for the line that counts the listed ones", 30, 19, "", true},
		{"no row left below a skipped pin", 30, 18, "Kept: a", true},
	} {
		if refused := sdk.DefaultScreen.RefuseBatch(sdk.BatchTaint, addresses(tc.count), addresses(tc.count-tc.unlisted), tc.skipped) != nil; refused != tc.refused {
			t.Errorf("%s: refused = %v, want %v", tc.name, refused, tc.refused)
		}
	}
	got := sdk.DefaultScreen.RefuseBatch(sdk.BatchTaint, addresses(30), nil, "")().(sdk.ActionRefusedMsg).Reason
	want := "Nothing tainted: 30 pins match nothing in the list, and a confirmation in this terminal cannot name every one in full\n" +
		names(0, 17) + "\n  and 13 more"
	if got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
	long := []string{"aws_x." + wide(2000)}
	if got := sdk.DefaultScreen.RefuseBatch(sdk.BatchTaint, long, nil, "")().(sdk.ActionRefusedMsg).Reason; !strings.HasPrefix(got, "Nothing tainted: 1 pin matches nothing in the list") {
		t.Errorf("reason for a single pin = %q", got)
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
	long := "aws_x." + strings.Repeat("w", 2000)
	if subject, _, _ := sdk.DefaultScreen.ConfirmOperands(sdk.BatchTaint, []string{long}, nil, ""); subject != long {
		t.Errorf("subject = %q, want the whole address", subject)
	}
	if _, names, _ := sdk.DefaultScreen.ConfirmOperands(sdk.BatchTaint, []string{long, "aws_x.other"}, nil, ""); names != "  "+long+"\n  aws_x.other" {
		t.Errorf("names = %q, want both whole addresses", names)
	}
}

func TestConfirmOperands_GivenAnAddressThatDoesNotFit_ShouldCutItsMiddle(t *testing.T) {
	for _, key := range []string{strings.Repeat("k", 1600), strings.Repeat("界", 800)} {
		list := []string{`module.app["` + key + `"].aws_x.web[7]`}
		got, _, _ := sdk.DefaultScreen.ConfirmOperands(sdk.BatchTaint, list, list, "")
		if !strings.HasPrefix(got, `module.app["`) || !strings.HasSuffix(got, `"].aws_x.web[7]`) || !strings.Contains(got, "…") {
			t.Errorf("cut address = %q, want its start and end around …", got)
		}
		if width := ansi.StringWidth(got); width > 110 {
			t.Errorf("cut address takes %d cells, want at most 110", width)
		}
	}
}

func TestConfirmOperands_GivenLongAddresses_ShouldNameOnlyWholeOnes(t *testing.T) {
	list := []string{"aws_x.a" + strings.Repeat("w", 600), "aws_x.b" + strings.Repeat("w", 600), "aws_x.c" + strings.Repeat("w", 600)}
	_, names, _ := sdk.DefaultScreen.ConfirmOperands(sdk.BatchTaint, list, list, "")
	if want := "  " + list[0] + "\n  " + list[1] + "\n  and 1 more, marked as pinned in the list"; names != want {
		t.Errorf("names = %q, want %q", names, want)
	}
}

func TestScreen_ShouldFitTheConfirmationToItsSize(t *testing.T) {
	batch := addresses(19)
	for _, tc := range []struct {
		screen   sdk.Screen
		unlisted int
		names    string
		ok       bool
	}{
		{sdk.Screen{Width: 80, Height: 24}, 0, names(0, 19), true},
		{sdk.Screen{Width: 80, Height: 23}, 0, names(0, 17) + "\n  and 2 more, marked as pinned in the list", true},
		{sdk.Screen{Width: 80, Height: 9}, 0, names(0, 3) + "\n  and 16 more, marked as pinned in the list", true},
		{sdk.Screen{Width: 80, Height: 8}, 0, names(0, 2) + "\n  and 17 more, marked as pinned in the list", false},
		{sdk.Screen{Width: 80, Height: 6}, 0, "  and 19 more, marked as pinned in the list", false},
		{sdk.Screen{Width: 80, Height: 5}, 0, "  and 19 more, marked as pinned in the list", false},
		{sdk.Screen{Width: 2, Height: 24}, 0, "  and 19 more, marked as pinned in the list", false},
		{sdk.Screen{Width: 80, Height: 23}, 19, names(0, 19), false},
	} {
		_, got, ok := tc.screen.ConfirmOperands(sdk.BatchTaint, batch, batch[tc.unlisted:], "")
		if got != tc.names || ok != tc.ok {
			t.Errorf("%v with %d unlisted: names = %q, ok = %v, want %q, %v", tc.screen, tc.unlisted, got, ok, tc.names, tc.ok)
		}
	}

	refusal := sdk.Screen{Width: 80, Height: 5}.RefuseBatch(sdk.BatchTaint, batch, batch, "")
	if got := refusal().(sdk.ActionRefusedMsg).Reason; got != "Nothing tainted: the terminal is too small for the confirmation" {
		t.Errorf("reason = %q", got)
	}
}

// At 40 columns and 16 rows, taint's question takes two rows and the others one.
func TestBatchAction_ShouldBeMeasuredWithItsOwnQuestion(t *testing.T) {
	screen := sdk.Screen{Width: 40, Height: 16}
	for _, tc := range []struct {
		action   sdk.BatchAction
		question string
		most     int
	}{
		{sdk.BatchTaint, "Taint 2 resources? (will recreate on next apply)", 10},
		{sdk.BatchUntaint, "Untaint 2 resources?", 11},
		{sdk.BatchRemove, "Remove 2 resources from state?", 11},
	} {
		if got := tc.action.Question("2 resources"); got != tc.question {
			t.Errorf("Question() = %q, want %q", got, tc.question)
		}
		for count, want := range map[int]bool{tc.most: true, tc.most + 1: false} {
			list := addresses(count)
			if got := screen.ConfirmNamesAll(tc.action, list, ""); got != want {
				t.Errorf("%s: ConfirmNamesAll(%d) = %v, want %v", tc.action.Changed, count, got, want)
			}
			if _, names, ok := screen.ConfirmOperands(tc.action, list, list, ""); !ok || strings.Contains(names, "more") == want {
				t.Errorf("%s: ConfirmOperands(%d) names = %q, ok = %v", tc.action.Changed, count, names, ok)
			}
			if refused := screen.RefuseBatch(tc.action, list, nil, "") != nil; refused == want {
				t.Errorf("%s: RefuseBatch(%d) refused = %v", tc.action.Changed, count, refused)
			}
		}
	}
}

func TestConfirmOperands_GivenInstancesThatDoNotFit_ShouldNameTheResourceFirstAndCountThem(t *testing.T) {
	instances := addresses(20)
	subject, got, ok := sdk.DefaultScreen.ConfirmOperands(sdk.RemoveInstances, append(addresses(20), "aws_x.w"), instances, "")
	if question := sdk.RemoveInstances.Question(subject); question != "Remove 21 resources from state?" {
		t.Errorf("question = %q", question)
	}
	if want := "  aws_x.w\n" + names(0, 17) + "\n  and 3 more, instances of the same resource"; got != want || !ok {
		t.Errorf("names = %q, ok = %v, want %q", got, ok, want)
	}
}

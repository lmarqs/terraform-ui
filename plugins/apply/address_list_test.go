package apply

import (
	"fmt"
	"strings"
	"testing"
)

func numberedAddresses(n int) []string {
	addresses := make([]string, n)
	for i := range addresses {
		addresses[i] = fmt.Sprintf("null_resource.r%d", i)
	}
	return addresses
}

func indented(addresses []string) string {
	return "  " + strings.Join(addresses, "\n  ")
}

func TestAddressList_GivenMoreThanTen_ShouldCountTheRest(t *testing.T) {
	tests := []struct {
		count int
		want  string
	}{
		{1, "  null_resource.r0"},
		{10, indented(numberedAddresses(10))},
		{11, indented(numberedAddresses(10)) + "\n  … and 1 more"},
		{50, indented(numberedAddresses(10)) + "\n  … and 40 more"},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.count), func(t *testing.T) {
			if got := addressList(numberedAddresses(tt.count)); got != tt.want {
				t.Errorf("addressList(%d addresses) = %q, want %q", tt.count, got, tt.want)
			}
		})
	}
}

package sdk

import (
	"fmt"
	"strings"
)

const addressListLimit = 10

// AddressList renders addresses for a prompt: one per line, indented. Past ten it
// counts the rest instead of listing them.
func AddressList(addresses []string) string {
	listed := addresses[:min(len(addresses), addressListLimit)]
	list := "  " + strings.Join(listed, "\n  ")
	if rest := len(addresses) - len(listed); rest > 0 {
		list += fmt.Sprintf("\n  … and %d more", rest)
	}
	return list
}

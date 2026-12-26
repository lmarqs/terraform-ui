package apply

import (
	"fmt"
	"strings"
)

const addressListLimit = 10

// addressList renders addresses one per line, indented. Past ten it
// counts the rest instead of listing them.
func addressList(addresses []string) string {
	listed := addresses[:min(len(addresses), addressListLimit)]
	list := "  " + strings.Join(listed, "\n  ")
	if rest := len(addresses) - len(listed); rest > 0 {
		list += fmt.Sprintf("\n  … and %d more", rest)
	}
	return list
}

package apply

import (
	"fmt"
	"slices"
)

const (
	destroyedLimit   = 10
	destroyedHeading = "Destroys or replaces:"
)

// destroyedSections words the instances a plan destroys or replaces, the roomiest
// wording first: it gives up blank space and the heading before an address. Each
// names at least one address and counts those it leaves out.
func destroyedSections(labels []string) [][]string {
	var sections [][]string
	for named := min(len(labels), destroyedLimit); named > 0; named-- {
		listed := make([]string, named)
		for i, label := range labels[:named] {
			listed[i] = "  " + label
		}
		inline := slices.Clone(listed)
		inline[0] = destroyedHeading + " " + labels[0]

		rest := len(labels) - named
		if rest == 0 {
			sections = append(sections, slices.Insert(slices.Clone(listed), 0, destroyedHeading), inline, listed)
			continue
		}
		more := fmt.Sprintf("  … and %d more", rest)
		withMore := append(slices.Clone(listed), more)
		sections = append(sections, slices.Insert(slices.Clone(withMore), 0, destroyedHeading), append(slices.Clone(inline), more))
		inline[named-1] += more[1:]
		listed[named-1] += more[1:]
		sections = append(sections, inline, listed)
	}
	return sections
}

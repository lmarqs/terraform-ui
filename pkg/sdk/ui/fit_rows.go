package ui

import "slices"

// minFitRows holds the first row, the elision and the last row.
const minFitRows = 3

// FitRows returns rows unchanged when they fit in height. Otherwise it keeps the
// first rows and the last one around a "…" row, in height rows but never fewer
// than three.
func FitRows(rows []string, height int) []string {
	height = max(height, minFitRows)
	if len(rows) <= height {
		return rows
	}
	return append(slices.Clone(rows[:height-2]), "…", rows[len(rows)-1])
}

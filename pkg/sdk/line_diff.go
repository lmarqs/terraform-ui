package sdk

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/aymanbagabas/go-udiff"
)

const lineDiffContext = 2

// lineDiff compares two JSON-encoded values line by line. Each line starts with "- ", "+ "
// or two spaces. It reports false when the values read better as one line each: neither is
// a string of several lines, or they differ only in JSON formatting.
func lineDiff(oldValue, newValue string) ([]string, bool) {
	oldText, oldOK := decodeText(oldValue)
	newText, newOK := decodeText(newValue)
	if !oldOK || !newOK {
		return nil, false
	}
	indentDocuments(oldText, newText)
	before, after := terminatedLines(oldText), terminatedLines(newText)
	total := strings.Count(before, "\n")
	if before == after || max(total, strings.Count(after, "\n")) < 2 {
		return nil, false
	}

	// The edits come from the same text, so they are always consistent with it.
	diff, _ := udiff.ToUnifiedDiff("", "", before, udiff.Lines(before, after), lineDiffContext)
	var lines []string
	seen := 0
	for _, hunk := range diff.Hunks {
		lines = appendUnchanged(lines, hunk.FromLine-1-seen)
		seen = hunk.FromLine - 1
		for _, line := range hunk.Lines {
			marker := "  "
			switch line.Kind {
			case udiff.Delete:
				marker = "- "
			case udiff.Insert:
				marker = "+ "
			}
			if line.Kind != udiff.Insert {
				seen++
			}
			lines = append(lines, marker+printableLine(strings.TrimSuffix(line.Content, "\n")))
		}
	}
	return appendUnchanged(lines, total-seen), true
}

// decodeText returns the string that value encodes, or nil for null. It reports false for
// any other value.
func decodeText(value string) (*string, bool) {
	var text *string
	err := json.Unmarshal([]byte(value), &text)
	return text, err == nil
}

// indentDocuments lays out the texts that are not nil as indented JSON, if each of them is
// an object or an array.
func indentDocuments(texts ...*string) {
	indented := make([]string, len(texts))
	for i, text := range texts {
		if text == nil {
			continue
		}
		document := strings.TrimSpace(*text)
		var b bytes.Buffer
		if !strings.HasPrefix(document, "{") && !strings.HasPrefix(document, "[") ||
			json.Indent(&b, []byte(document), "", "  ") != nil {
			return
		}
		indented[i] = b.String()
	}
	for i, text := range texts {
		if text != nil {
			*text = indented[i]
		}
	}
}

// terminatedLines ends every line of text with a line break, also an empty last one, so
// that a final newline shows as a line of its own.
func terminatedLines(text *string) string {
	if text == nil {
		return ""
	}
	return *text + "\n"
}

func appendUnchanged(lines []string, count int) []string {
	switch count {
	case 0:
		return lines
	case 1:
		return append(lines, "  … 1 unchanged line")
	default:
		return append(lines, fmt.Sprintf("  … %d unchanged lines", count))
	}
}

// printableLine escapes what does not print, so that a value cannot drive the terminal.
func printableLine(line string) string {
	var b strings.Builder
	for _, r := range line {
		switch {
		case r == '\t':
			b.WriteString("    ")
		case unicode.IsPrint(r):
			b.WriteRune(r)
		default:
			b.WriteString(strings.Trim(strconv.QuoteRune(r), "'"))
		}
	}
	return b.String()
}

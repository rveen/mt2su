package main

import (
	"fmt"
	"strings"
)

const maxChunkChars = 40_000 // ~10K tokens; split recursively if exceeded

// ParseTOC scans the MT document and returns all headings.
func ParseTOC(data []byte) []Heading {
	var headings []Heading
	offset := 0
	for _, line := range strings.Split(string(data), "\n") {
		if level, text, ok := detectHeading(line); ok {
			headings = append(headings, Heading{Level: level, Text: text, Offset: offset})
		}
		offset += len(line) + 1 // +1 for newline
	}
	return headings
}

// TrimmedTOC returns a compact TOC string limited to the top maxLevel heading levels.
func TrimmedTOC(headings []Heading, maxLevel int) string {
	var sb strings.Builder
	for _, h := range headings {
		if h.Level <= maxLevel {
			indent := strings.Repeat("  ", h.Level-1)
			fmt.Fprintf(&sb, "%s%s\n", indent, h.Text)
		}
	}
	return sb.String()
}

// ChunkDocument splits the document at ## boundaries, then recursively
// sub-splits any chunk exceeding maxChunkChars at deeper heading levels.
func ChunkDocument(data []byte, headings []Heading) []Chunk {
	doc := string(data)
	if len(headings) == 0 {
		return []Chunk{{Index: 0, Text: doc, TokenEst: len(doc) / 4}}
	}

	var l2offsets []int
	for _, h := range headings {
		if h.Level <= 2 {
			l2offsets = append(l2offsets, h.Offset)
		}
	}

	raw := buildChunksInRange(doc, 0, len(doc), l2offsets, headings, 2)
	result := splitOversized(doc, raw, headings, 3)

	for i := range result {
		result[i].Index = i
	}
	return result
}

// splitOversized recursively sub-splits chunks exceeding maxChunkChars.
// Tries heading levels atLevel through 6 in sequence.
func splitOversized(doc string, chunks []Chunk, headings []Heading, atLevel int) []Chunk {
	if atLevel > 6 {
		return chunks
	}
	var result []Chunk
	for _, c := range chunks {
		if len(c.Text) <= maxChunkChars {
			result = append(result, c)
			continue
		}
		chunkEnd := c.StartOffset + len(c.Text)

		var offsets []int
		for _, h := range headings {
			if h.Level == atLevel && h.Offset >= c.StartOffset && h.Offset < chunkEnd {
				offsets = append(offsets, h.Offset)
			}
		}
		if len(offsets) == 0 {
			// No headings at this level — try the next level down.
			result = append(result, splitOversized(doc, []Chunk{c}, headings, atLevel+1)...)
			continue
		}

		sub := buildChunksInRange(doc, c.StartOffset, chunkEnd, offsets, headings, atLevel)
		// Recursively split any still-oversized sub-chunks.
		result = append(result, splitOversized(doc, sub, headings, atLevel+1)...)
	}
	return result
}

// buildChunksInRange creates Chunk objects from absolute heading offsets,
// bounded to [rangeStart, rangeEnd) within doc.
func buildChunksInRange(doc string, rangeStart, rangeEnd int, offsets []int, headings []Heading, maxLevel int) []Chunk {
	var chunks []Chunk

	// Prefix: text before the first split within the range.
	prefixEnd := rangeEnd
	if len(offsets) > 0 {
		prefixEnd = offsets[0]
	}
	if rangeStart < prefixEnd {
		pre := doc[rangeStart:prefixEnd]
		if strings.TrimSpace(pre) != "" {
			chunks = append(chunks, Chunk{
				StartOffset: rangeStart,
				SectionPath: sectionPath(rangeStart, headings, maxLevel),
				Headings:    headingsInRange(rangeStart, prefixEnd, headings),
				Text:        pre,
				TokenEst:    len(pre) / 4,
			})
		}
	}

	for i, start := range offsets {
		end := rangeEnd
		if i+1 < len(offsets) {
			end = offsets[i+1]
		}
		text := doc[start:end]
		chunks = append(chunks, Chunk{
			StartOffset: start,
			SectionPath: sectionPath(start, headings, maxLevel),
			Headings:    headingsInRange(start, end, headings),
			Text:        text,
			TokenEst:    len(text) / 4,
		})
	}
	return chunks
}

// NumberParagraphs prepends [P01], [P02], ... to each non-empty paragraph.
// Returns the numbered text and the list of paragraph labels.
func NumberParagraphs(text string) (string, []string) {
	paras := splitParagraphs(text)
	var sb strings.Builder
	var labels []string
	n := 1
	for _, p := range paras {
		if strings.TrimSpace(p) == "" {
			sb.WriteString("\n")
			continue
		}
		label := fmt.Sprintf("P%02d", n)
		labels = append(labels, label)
		fmt.Fprintf(&sb, "[%s] %s\n\n", label, p)
		n++
	}
	return strings.TrimRight(sb.String(), "\n"), labels
}

// splitParagraphs splits text on blank lines.
func splitParagraphs(text string) []string {
	var result []string
	var cur strings.Builder
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" {
			if cur.Len() > 0 {
				result = append(result, strings.TrimSpace(cur.String()))
				cur.Reset()
			}
			result = append(result, "")
		} else {
			if cur.Len() > 0 {
				cur.WriteByte('\n')
			}
			cur.WriteString(line)
		}
	}
	if cur.Len() > 0 {
		result = append(result, strings.TrimSpace(cur.String()))
	}
	return result
}

// sectionPath builds the "1 > 1.2" style path for a byte offset.
func sectionPath(offset int, headings []Heading, maxLevel int) string {
	var stack []string
	for _, h := range headings {
		if h.Offset >= offset {
			break
		}
		if h.Level <= maxLevel {
			stack = appendAtLevel(stack, h.Text, h.Level)
		}
	}
	return strings.Join(stack, " > ")
}

// appendAtLevel maintains a heading stack, trimming deeper entries on level change.
func appendAtLevel(stack []string, text string, level int) []string {
	if level-1 >= len(stack) {
		return append(stack, text)
	}
	stack = stack[:level-1]
	return append(stack, text)
}

// headingsInRange returns heading texts with offsets in [start, end).
func headingsInRange(start, end int, headings []Heading) []string {
	var result []string
	for _, h := range headings {
		if h.Offset >= start && h.Offset < end {
			result = append(result, h.Text)
		}
	}
	return result
}

// parseHeading detects an ATX heading line and returns (level, text, true).
func parseHeading(line string) (int, string, bool) {
	i := 0
	for i < len(line) && line[i] == '#' {
		i++
	}
	if i == 0 || i > 6 || i >= len(line) || line[i] != ' ' {
		return 0, "", false
	}
	return i, strings.TrimSpace(line[i+1:]), true
}

// parseNumericHeading detects un-fenced section headings of the form
// "2.2 Title text" or "2.2.1.3 Title" that some MT files contain without
// the leading # markers. Returns (level, full-line-text, true).
//
// Rules to avoid false positives:
//   - Must start at column 0 (no indent)
//   - First component must be 1–2 digits (rules out decimals like 10950.0)
//   - Must contain at least one dot (rules out bare integers)
//   - After the number: end-of-line or a space (rules out "2.5V")
func parseNumericHeading(line string) (int, string, bool) {
	if len(line) == 0 || line[0] < '1' || line[0] > '9' {
		return 0, "", false
	}
	i := 0
	dots := 0
	firstDotPos := -1
	for i < len(line) {
		c := line[i]
		if c >= '0' && c <= '9' {
			i++
		} else if c == '.' {
			if firstDotPos < 0 {
				firstDotPos = i
			}
			dots++
			i++
		} else {
			break
		}
	}
	if dots == 0 {
		return 0, "", false // bare integer, not a section number
	}
	// First component must be short (1–2 chars) to exclude decimals like 10950.0
	if firstDotPos > 2 {
		return 0, "", false
	}
	// After the numeric prefix: must be end-of-line or a space
	if i < len(line) && line[i] != ' ' {
		return 0, "", false
	}
	level := dots + 1
	if level > 6 {
		level = 6
	}
	return level, strings.TrimSpace(line), true
}

// detectHeading tries ATX (#) format first, then numeric section format.
func detectHeading(line string) (int, string, bool) {
	if level, text, ok := parseHeading(line); ok {
		return level, text, ok
	}
	return parseNumericHeading(line)
}

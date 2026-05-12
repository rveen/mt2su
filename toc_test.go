package main

import (
	"fmt"
	"os"
	"testing"
)

func TestChunkRFQ(t *testing.T) {
	data, err := os.ReadFile("testdata/rfq.md")
	if err != nil {
		t.Skip("testdata/rfq.md not found")
	}
	headings := ParseTOC(data)
	t.Logf("%d headings", len(headings))

	chunks := ChunkDocument(data, headings)
	t.Logf("%d chunks", len(chunks))
	for _, c := range chunks {
		t.Logf("  chunk %2d: %5d tokens  section=%q", c.Index+1, c.TokenEst, c.SectionPath)
	}

	// No chunk should exceed 12K tokens (~48K chars).
	const limit = 12_000
	for _, c := range chunks {
		if c.TokenEst > limit {
			t.Errorf("chunk %d is %d tokens (section %q) — exceeds %d", c.Index+1, c.TokenEst, c.SectionPath, limit)
		}
	}
}

func TestParseNumericHeading(t *testing.T) {
	cases := []struct {
		line    string
		wantOK  bool
		wantLvl int
	}{
		{"2.2 Lifetime Design", true, 2},
		{"2.2.1 E/E Components", true, 3},
		{"2.1.4.1.3.12 Variant Handling", true, 6},
		{"10950.0 temperature cycles", false, 0},
		{"8617852", false, 0},
		{"-40 °C", false, 0},
		{"300000 km", false, 0},
		{"R-869098", false, 0},
		{"2.2", true, 2},
		{"45 °C / 65 %", false, 0},
	}
	for _, c := range cases {
		lvl, _, ok := parseNumericHeading(c.line)
		if ok != c.wantOK || (ok && lvl != c.wantLvl) {
			t.Errorf("parseNumericHeading(%q) = (%d, _, %v), want (%d, _, %v)",
				c.line, lvl, ok, c.wantLvl, c.wantOK)
		}
	}
	_ = fmt.Sprintf // avoid import complaint
}

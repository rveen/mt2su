// Command mt2su extracts semantic units from a Markdown+TOON (MT) file.
//
// Usage:
//
//	mt2su [-o basename] [-model name] input.mt
//
// Reads the MT file produced by pdf2mt and writes TOON tables:
//
//	{basename}.su.mt      — semantic units grouped by type
//	{basename}.defs.mt    — accumulated definitions
//	{basename}.fwdrefs.mt — unresolved forward references
//
// LLM provider is selected by environment variable:
//
//	ANTHROPIC_API_KEY → Claude (default model: claude-sonnet-4-6)
//	OPENAI_API_KEY    → OpenAI (default model: gpt-4o)
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
)

func main() {
	var (
		output    = flag.String("o", "", "output base name (default: input path without .mt extension)")
		modelName = flag.String("model", "", "LLM model override")
	)
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [-o basename] [-model name] input.mt\n\n", os.Args[0])
		flag.PrintDefaults()
	}
	flag.Parse()

	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(1)
	}
	inputPath := flag.Arg(0)

	p, err := NewAutoProvider(*modelName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mt2su: LLM init: %v\n", err)
		os.Exit(1)
	}
	if p == nil {
		fmt.Fprintln(os.Stderr, "mt2su: no ANTHROPIC_API_KEY or OPENAI_API_KEY set; no extraction will be performed")
		os.Exit(1)
	}

	data, err := os.ReadFile(inputPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mt2su: read input: %v\n", err)
		os.Exit(1)
	}

	headings := ParseTOC(data)
	toc := TrimmedTOC(headings, 2)
	fmt.Fprintf(os.Stderr, "mt2su: %d headings found\n", len(headings))

	ctx := context.Background()

	chunks := ChunkDocument(data, headings)
	fmt.Fprintf(os.Stderr, "mt2su: %d chunks\n", len(chunks))

	state, err := RunPass1(ctx, p, chunks, toc)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mt2su: Pass 1: %v\n", err)
		os.Exit(1)
	}

	if err := RunPass2(ctx, p, state); err != nil {
		fmt.Fprintf(os.Stderr, "mt2su: Pass 2: %v\n", err)
		// Non-fatal: continue to write whatever we have.
	}

	baseName := computeBaseName(inputPath, *output)
	if err := WriteOutputs(baseName, state); err != nil {
		fmt.Fprintf(os.Stderr, "mt2su: output: %v\n", err)
		os.Exit(1)
	}
}

func computeBaseName(inputPath, override string) string {
	if override != "" {
		return override
	}
	return strings.TrimSuffix(inputPath, ".mt")
}

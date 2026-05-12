# mt2su — sequential semantic extraction

## Goal

Implement a Go program (`mt2su`) that reads a Markdown+TOON (MT) file produced by `pdf2mt` and extracts all semantic units (requirements, parameters, definitions, and other types TBD) into a single growing JSON array. Each semantic unit carries an anchor string pointing back to its source text in the MT file.

The extraction uses the Anthropic API in a **single sequential pass** over the document, chunk by chunk, with accumulated context fed forward. A **second targeted pass** resolves forward references flagged during the first pass.

---

## Input

A `.mt` file: Markdown with TOON annotations, produced by `pdf2mt`.

- Headings (`#`, `##`, `###`, ...) are clean and complete — they define all structural boundaries.
- The TOC is extracted deterministically from headings before any LLM call.
- The file may be 50K–200K words.

---

## Architecture

### Step 1 — TOC extraction (deterministic, no LLM)

Parse the MT file line by line. Collect every heading with its level, text, and byte offset. Build a compact TOC string (used as static context in every LLM call) and a list of chunk boundaries.

```
type Heading struct {
    Level  int
    Text   string
    Offset int // byte offset in source file
}
```

TOC string format (injected into every prompt):
```
# 1. Scope
## 1.1 Purpose
## 1.2 Applicability
# 2. Definitions
...
```

### Step 2 — Chunking (deterministic, no LLM)

Split the MT file at top-level (`#`) or second-level (`##`) heading boundaries — whichever produces chunks in the 4K–10K token range. Paragraph-number every chunk before sending (see below).

Each chunk is a struct:
```
type Chunk struct {
    Index       int
    SectionPath string   // e.g. "3 > 3.2 > 3.2.1"
    Headings    []string // headings present in this chunk
    Text        string   // paragraph-numbered source text
    TokenEst    int      // rough estimate: len(Text)/4
}
```

**Paragraph numbering:** prepend `[Pxx]` tags to each paragraph before sending to the LLM. Strip them from stored anchor text after extraction. Example:

```
[P01] The supplier shall provide a detailed quality plan within 30 days of contract award.

[P02] All deliverables shall comply with the requirements of ISO 9001:2015.
```

### Step 3 — Sequential LLM pass (Pass 1)

Process chunks sequentially. Maintain a single growing state:

```
type ExtractionState struct {
    Units       []SemanticUnit // all units found so far
    Definitions []TermDef      // accumulated definitions and parameters
    ForwardRefs []ForwardRef   // flagged unresolved references
}
```

For each chunk, build a prompt (see Prompt design below), call the API, parse the response, and append to `ExtractionState`.

**Do not proceed to the next chunk until the current call completes and its output is parsed and validated.**

### Step 4 — Forward reference pass (Pass 2)

After Pass 1 completes, collect all `ForwardRef` entries. Group them by the unit that flagged them. For each unresolved reference, build a targeted prompt that includes:

- The full accumulated definitions/parameters from Pass 1
- The specific semantic unit with the unresolved reference
- A request to resolve or annotate the reference

This pass can be parallelized (all forward refs are independent at this point).

### Step 5 — Output

Write a single JSON file: an array of `SemanticUnit` objects, sorted by order of appearance in the source document (`chunk_index` + `paragraph_ref`).

---

## Semantic unit structure

The `type` field determines which additional fields are present. The base fields are common to all types:

```go
type SemanticUnit struct {
    ID            string   `json:"id"`             // assigned sequentially: SU-0001, SU-0002, ...
    Type          string   `json:"type"`           // "requirement" | "parameter" | "definition" | "tbd"
    ChunkIndex    int      `json:"chunk_index"`
    SectionPath   string   `json:"section_path"`   // e.g. "3 > 3.2"
    SourcePara    string   `json:"source_para"`    // paragraph label(s), e.g. "P03" or "P03-P05"
    Anchor        string   `json:"anchor"`         // verbatim first ~15 words from source text
    ForwardRefFlag bool    `json:"forward_ref_flag,omitempty"` // true if LLM flagged unresolved ref
    // Type-specific fields added later — use map[string]any for now
    Fields        map[string]any `json:"fields"`
}
```

**Type-specific fields** (`Fields`) are intentionally left open. They will be defined in a separate schema file once the semantic unit types are finalized. For now the LLM is instructed to populate `fields` with whatever structured content it finds relevant for the unit type.

```go
type TermDef struct {
    Term       string `json:"term"`
    Definition string `json:"definition"`
    SourceID   string `json:"source_id"` // ID of the SemanticUnit where this was defined
}

type ForwardRef struct {
    UnitID    string `json:"unit_id"`
    RefText   string `json:"ref_text"`   // the unresolved reference as it appears in source
    Context   string `json:"context"`    // surrounding sentence
}
```

---

## Prompt design

### System prompt (constant across all calls)

```
You are a precision extraction engine for technical procurement documents (RFQ, specifications, standards).
Your task is to identify and extract semantic units from a chunk of a larger document.
A semantic unit is a self-contained piece of information: a requirement, a parameter, a definition, or a similar typed item.
You output only valid JSON. No preamble, no explanation, no markdown fences.
```

### User prompt per chunk (Pass 1)

```
## Document TOC
{toc}

## Accumulated definitions and parameters
{definitions_json}

## Current section
{section_path}

## Source text (paragraph-numbered)
{paragraph_numbered_chunk_text}

## Instructions

Extract all semantic units from the source text above.

For each unit:
- Assign a type: "requirement", "parameter", "definition", or "tbd" if unclear.
- Set source_para to the paragraph label(s) containing the unit (e.g. "P03" or "P03-P05").
- Set anchor to the verbatim first 12–18 words of the source passage.
- Set fields to a JSON object with structured content appropriate for the type.
- If the unit references a term or parameter not yet in the accumulated definitions, set forward_ref_flag to true and add an entry to forward_refs.

Output a single JSON object:
{
  "units": [ ...SemanticUnit... ],
  "new_definitions": [ ...TermDef... ],
  "forward_refs": [ ...ForwardRef... ]
}
```

### User prompt per unresolved reference (Pass 2)

```
## Full definitions and parameters (complete)
{full_definitions_json}

## Semantic unit with unresolved reference
{unit_json}

## Unresolved reference
{forward_ref_json}

Resolve or annotate the reference. Output a JSON object:
{
  "unit_id": "...",
  "resolution": "resolved" | "unresolvable",
  "resolved_term": "...",        // if resolved
  "annotation": "..."            // human-readable note
}
```

---

## API call parameters

```go
const (
    Model      = "claude-sonnet-4-?"
    MaxTokens  = 4096
    APIBase    = "https://api.anthropic.com/v1/messages"
)
```

Use the `ANTHROPIC_API_KEY` environment variable. No key in source code.

Retry logic: on HTTP 529 (overloaded) or 429 (rate limit), wait and retry with exponential backoff, max 3 retries.

---

## Output file

`{input_basename}.su.json` — array of `SemanticUnit`, in source order.

Also write `{input_basename}.defs.json` — the final accumulated `[]TermDef`.

And `{input_basename}.fwdrefs.json` — any forward references that remained unresolvable after Pass 2.

---

## Go package structure

```
mt2su/
  main.go          // CLI entry point, orchestration
  toc.go           // TOC extraction and chunking
  prompt.go        // prompt assembly
  api.go           // Anthropic API client, retry logic
  extract.go       // ExtractionState, unit accumulation, Pass 1 loop
  fwdref.go        // Pass 2 forward reference resolution
  types.go         // SemanticUnit, TermDef, ForwardRef, Chunk, Heading
  output.go        // JSON serialization and file writing
```

---

## What is not yet defined (decide before implementing)

1. **Chunk size target:** start with `##` boundaries; if chunks exceed ~10K tokens (≈40K chars), split further at `###`.
2. **Definitions context cap:** if accumulated definitions exceed 3K tokens, pass only the 50 most recently added. Add a note in the prompt that the list may be truncated.
3. **Type-specific fields schema:** deferred. Implement with `map[string]any` for now; replace with typed structs once field definitions are stable.
4. **ID assignment:** sequential `SU-NNNN` assigned by the Go orchestrator, not by the LLM.

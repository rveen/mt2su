package main

import (
	"fmt"
	"strings"
)

const systemPromptText = `You are a precision extraction engine for technical procurement documents (RFQ, specifications, standards).
Extract semantic units: requirements, parameters, definitions.
Output compact pipe-delimited TOON tables only. No JSON, no prose, no markdown fences.`

func BuildSystemPrompt() string { return systemPromptText }

// formatDefs renders up to n most-recent definitions as a compact bullet list.
// n == 0 means no cap.
func formatDefs(defs []TermDef, n int) string {
	if n > 0 && len(defs) > n {
		defs = defs[len(defs)-n:]
	}
	if len(defs) == 0 {
		return "(none)"
	}
	var sb strings.Builder
	for _, d := range defs {
		fmt.Fprintf(&sb, "- %s: %s\n", d.Term, d.Definition)
	}
	return strings.TrimRight(sb.String(), "\n")
}

// formatParams renders up to n most-recent parameters as a compact bullet list.
// n == 0 means no cap.
func formatParams(params []Parameter, n int) string {
	if n > 0 && len(params) > n {
		params = params[len(params)-n:]
	}
	if len(params) == 0 {
		return "(none)"
	}
	var sb strings.Builder
	for _, p := range params {
		sym := ""
		if p.Symbol != "" {
			sym = " [" + p.Symbol + "]"
		}
		cond := ""
		if p.Conditions != "" {
			cond = " (" + p.Conditions + ")"
		}
		fmt.Fprintf(&sb, "- %s%s: %s%s\n", p.Name, sym, p.Value, cond)
	}
	return strings.TrimRight(sb.String(), "\n")
}

const toonRules = `Rules:
- Indent every data row with 2 spaces.
- Separate columns with | (never put | inside a value — rephrase if needed).
- Use - for blank optional values (symbol, conditions).
- N in the header equals the number of data rows that follow.
- Extract parameters embedded in requirement text as separate parameter rows.
- Omit a table entirely if it has no rows.`

const toonSchemaFull = `requirements[N]{section|anchor|verb|subject|predicate}:
  <enclosing heading> | <verbatim first 15 words of source> | MUST/SHALL/SHOULD/MAY/MUST NOT | <subject noun phrase> | <predicate verb phrase>

parameters[N]{section|anchor|parameter|symbol|value|conditions}:
  <enclosing heading> | <verbatim first 15 words of source> | <parameter name> | <symbol or -> | <value with unit> | <conditions or ->

definitions[N]{section|anchor|term|definition}:
  <enclosing heading> | <verbatim first 15 words of source> | <term> | <full definition text>

tbd[N]{section|anchor|text}:
  <enclosing heading> | <verbatim first 15 words of source> | <note on why unclear>

forward_refs[N]{anchor|ref_text|context}:
  <anchor of citing unit> | <unresolved reference> | <surrounding sentence>`

const toonSchemaChunk = `requirements[N]{para|anchor|verb|subject|predicate}:
  [Pxx] | <verbatim first 15 words> | MUST/SHALL/SHOULD/MAY/MUST NOT | <subject> | <predicate>

parameters[N]{para|anchor|parameter|symbol|value|conditions}:
  [Pxx] | <verbatim first 15 words> | <parameter name> | <symbol or -> | <value+unit> | <conditions or ->

definitions[N]{para|anchor|term|definition}:
  [Pxx] | <verbatim first 15 words> | <term> | <definition>

tbd[N]{para|anchor|text}:
  [Pxx] | <verbatim first 15 words> | <note>

forward_refs[N]{para|ref_text|context}:
  [Pxx] | <reference not in known lists> | <surrounding sentence>`

// BuildSinglePassPrompt assembles the prompt for a whole-document single-pass call.
func BuildSinglePassPrompt(toc, text string) string {
	return fmt.Sprintf(`## Document TOC
%s
## Document text
%s

---

Extract all semantic units. Output the tables below.
%s

%s`,
		toc, text, toonRules, toonSchemaFull)
}

// BuildPass1Prompt assembles the prompt for one chunk in the chunked-mode Pass 1.
func BuildPass1Prompt(toc string, defs []TermDef, params []Parameter, sectionPath, numberedText string) string {
	const cap = 15
	defNote, paramNote := "", ""
	if len(defs) > cap {
		defNote = " (last 15)"
	}
	if len(params) > cap {
		paramNote = " (last 15)"
	}

	return fmt.Sprintf(`## Document TOC
%s
## Known definitions%s
%s

## Known parameters%s
%s

## Section: %s

## Source text (paragraph-numbered)
%s

---

Extract semantic units from the source text above. Skip terms/parameters already in the known lists.
%s

%s`,
		toc,
		defNote, formatDefs(defs, cap),
		paramNote, formatParams(params, cap),
		sectionPath,
		numberedText,
		toonRules,
		toonSchemaChunk)
}

// BuildPass2Prompt assembles the prompt for a single forward reference in Pass 2.
// Keeps JSON output — it's a simple 4-field response and Pass 2 is rare.
func BuildPass2Prompt(defs []TermDef, params []Parameter, unitJSON, fwdRefJSON string) string {
	return fmt.Sprintf(`## Full definitions
%s

## Full parameters
%s

## Semantic unit with unresolved reference
%s

## Unresolved reference
%s

Resolve or annotate. Output a JSON object only:
{"unit_id":"...","resolution":"resolved"|"unresolvable","resolved_term":"...","annotation":"..."}`,
		formatDefs(defs, 0), formatParams(params, 0), unitJSON, fwdRefJSON)
}

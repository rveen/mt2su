package main

import (
	"context"
	"fmt"
	"os"
)

// pass1Response is what the LLM returns for each chunk (or for the whole document
// in single-pass mode). Populated by parseTOONResponse.
type pass1Response struct {
	Units          []SemanticUnit
	NewDefinitions []TermDef
	ForwardRefs    []ForwardRef
}

// RunSinglePass sends the entire document in one LLM call.
// Used when the document fits comfortably within the model context window.
// No Pass 2 is needed: the model has full context and can resolve all references.
func RunSinglePass(ctx context.Context, p Provider, data []byte, toc string) (*ExtractionState, error) {
	state := &ExtractionState{}

	tokenEst := len(data) / 4
	fmt.Fprintf(os.Stderr, "mt2su: single-pass: %d tokens\n", tokenEst)

	userMsg := BuildSinglePassPrompt(toc, string(data))
	raw, err := p.Call(ctx, BuildSystemPrompt(), userMsg)
	if err != nil {
		return nil, err
	}

	resp := parseTOONResponse(raw)
	if len(resp.Units) == 0 {
		fmt.Fprintf(os.Stderr, "mt2su: single-pass: warning: no units extracted\n")
	}

	idCounter := 1
	for i := range resp.Units {
		resp.Units[i].ID = fmt.Sprintf("SU-%04d", idCounter)
		idCounter++
	}

	state.Units = resp.Units
	state.Definitions = resp.NewDefinitions
	state.ForwardRefs = resp.ForwardRefs

	for _, u := range resp.Units {
		if u.Type == "parameter" {
			state.Parameters = append(state.Parameters, Parameter{
				Name:       fieldString(u.Fields, "parameter"),
				Symbol:     fieldString(u.Fields, "symbol"),
				Value:      fieldString(u.Fields, "value"),
				Conditions: fieldString(u.Fields, "conditions"),
				SourceID:   u.ID,
			})
		}
	}

	fmt.Fprintf(os.Stderr, "mt2su: single-pass complete: %d units (%d parameters), %d definitions, %d forward refs\n",
		len(state.Units), len(state.Parameters), len(state.Definitions), len(state.ForwardRefs))
	return state, nil
}

// RunPass1 processes chunks sequentially, used when the document exceeds the
// single-pass token threshold. Builds up ExtractionState chunk by chunk.
func RunPass1(ctx context.Context, p Provider, chunks []Chunk, toc string) (*ExtractionState, error) {
	state := &ExtractionState{}
	idCounter := 1
	var carry string // text from a too-small chunk, prepended to the next one

	for i, chunk := range chunks {
		text := chunk.Text
		if carry != "" {
			text = carry + "\n\n" + text
			carry = ""
		}

		tokenEst := len(text) / 4
		isLast := i == len(chunks)-1
		if tokenEst < 50 && !isLast {
			fmt.Fprintf(os.Stderr, "mt2su: chunk %d/%d (%d tokens) — carrying forward\n",
				chunk.Index+1, len(chunks), tokenEst)
			carry = text
			continue
		}

		fmt.Fprintf(os.Stderr, "mt2su: chunk %d/%d (%d tokens est)\n",
			chunk.Index+1, len(chunks), tokenEst)

		numberedText, _ := NumberParagraphs(text)
		userMsg := BuildPass1Prompt(toc, state.Definitions, state.Parameters, chunk.SectionPath, numberedText)

		raw, err := p.Call(ctx, BuildSystemPrompt(), userMsg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "mt2su: chunk %d/%d: LLM error: %v\n", chunk.Index+1, len(chunks), err)
			continue
		}

		resp := parseTOONResponse(raw)
		if len(resp.Units) == 0 {
			fmt.Fprintf(os.Stderr, "mt2su: chunk %d/%d: no units extracted\n", chunk.Index+1, len(chunks))
		}

		lastID := ""
		for i := range resp.Units {
			resp.Units[i].ID = fmt.Sprintf("SU-%04d", idCounter)
			resp.Units[i].ChunkIndex = chunk.Index
			if resp.Units[i].SectionPath == "" {
				resp.Units[i].SectionPath = chunk.SectionPath
			}
			lastID = resp.Units[i].ID
			idCounter++
		}

		for i := range resp.NewDefinitions {
			if resp.NewDefinitions[i].SourceID == "" {
				resp.NewDefinitions[i].SourceID = lastID
			}
		}
		for i := range resp.ForwardRefs {
			if resp.ForwardRefs[i].UnitID == "" {
				resp.ForwardRefs[i].UnitID = lastID
			}
		}

		state.Units = append(state.Units, resp.Units...)
		state.Definitions = append(state.Definitions, resp.NewDefinitions...)
		state.ForwardRefs = append(state.ForwardRefs, resp.ForwardRefs...)

		for _, u := range resp.Units {
			if u.Type == "parameter" {
				state.Parameters = append(state.Parameters, Parameter{
					Name:       fieldString(u.Fields, "parameter"),
					Symbol:     fieldString(u.Fields, "symbol"),
					Value:      fieldString(u.Fields, "value"),
					Conditions: fieldString(u.Fields, "conditions"),
					SourceID:   u.ID,
				})
			}
		}
	}

	fmt.Fprintf(os.Stderr, "mt2su: Pass 1 complete: %d units (%d parameters), %d definitions, %d forward refs\n",
		len(state.Units), len(state.Parameters), len(state.Definitions), len(state.ForwardRefs))
	return state, nil
}

func fieldString(fields map[string]any, key string) string {
	if v, ok := fields[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

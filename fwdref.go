package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
)

// pass2Response is what the LLM returns for each forward reference.
type pass2Response struct {
	UnitID       string `json:"unit_id"`
	Resolution   string `json:"resolution"`
	ResolvedTerm string `json:"resolved_term"`
	Annotation   string `json:"annotation"`
}

// RunPass2 resolves all forward references sequentially to stay within rate limits.
func RunPass2(ctx context.Context, p Provider, state *ExtractionState) error {
	if len(state.ForwardRefs) == 0 {
		return nil
	}

	fmt.Fprintf(os.Stderr, "mt2su: Pass 2: resolving %d forward refs\n", len(state.ForwardRefs))

	for i := range state.ForwardRefs {
		ref := state.ForwardRefs[i]
		fmt.Fprintf(os.Stderr, "mt2su: Pass 2: ref %d/%d (%s)\n", i+1, len(state.ForwardRefs), ref.UnitID)

		unit := findUnit(state.Units, ref.UnitID)
		unitJSON, _ := json.Marshal(unit)
		refJSON, _ := json.Marshal(ref)

		userMsg := BuildPass2Prompt(state.Definitions, state.Parameters, string(unitJSON), string(refJSON))
		raw, err := p.Call(ctx, BuildSystemPrompt(), userMsg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "mt2su: fwdref %s: LLM error: %v\n", ref.UnitID, err)
			continue
		}

		resp := parsePass2Response(raw)
		state.ForwardRefs[i].Resolution = resp.Resolution
		state.ForwardRefs[i].ResolvedTo = resp.ResolvedTerm
		state.ForwardRefs[i].Annotation = resp.Annotation
	}

	fmt.Fprintf(os.Stderr, "mt2su: Pass 2 complete\n")
	return nil
}

func findUnit(units []SemanticUnit, id string) *SemanticUnit {
	for i := range units {
		if units[i].ID == id {
			return &units[i]
		}
	}
	return nil
}

func parsePass2Response(raw string) pass2Response {
	raw = StripCodeFence(raw)
	var resp pass2Response
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		fmt.Fprintf(os.Stderr, "mt2su: pass2 parse error: %v\n", err)
	}
	return resp
}

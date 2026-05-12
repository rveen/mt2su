package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// WriteOutputs writes extraction results as TOON tables in .mt files.
func WriteOutputs(baseName string, state *ExtractionState) error {
	sorted := make([]SemanticUnit, len(state.Units))
	copy(sorted, state.Units)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].ChunkIndex != sorted[j].ChunkIndex {
			return sorted[i].ChunkIndex < sorted[j].ChunkIndex
		}
		return sorted[i].SourcePara < sorted[j].SourcePara
	})

	if err := writeUnitsMT(baseName+".su.mt", sorted); err != nil {
		return err
	}
	if err := writeDefsMT(baseName+".defs.mt", state.Definitions); err != nil {
		return err
	}

	var unresolved []ForwardRef
	for _, r := range state.ForwardRefs {
		if r.Resolution != "resolved" {
			unresolved = append(unresolved, r)
		}
	}
	if err := writeFwdrefsMT(baseName+".fwdrefs.mt", unresolved); err != nil {
		return err
	}

	fmt.Fprintf(os.Stderr, "mt2su: wrote %s.su.mt (%d units), %s.defs.mt (%d defs), %s.fwdrefs.mt (%d unresolved)\n",
		baseName, len(sorted),
		baseName, len(state.Definitions),
		baseName, len(unresolved))
	return nil
}

// col returns the field value for a column name, looking in u.Fields for type-specific columns.
func col(u SemanticUnit, name string) string {
	switch name {
	case "id":
		return u.ID
	case "section":
		return u.SectionPath
	case "para":
		return u.SourcePara
	case "anchor":
		return u.Anchor
	}
	if v, ok := u.Fields[name]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// toonRow formats one data row from a SemanticUnit given a column list.
// Pipes inside values are replaced with / to keep the format unambiguous.
func toonRow(u SemanticUnit, columns []string) string {
	vals := make([]string, len(columns))
	for i, c := range columns {
		v := strings.ReplaceAll(col(u, c), "|", "/")
		if v == "" {
			v = "-"
		}
		vals[i] = v
	}
	return "  " + strings.Join(vals, " | ")
}

// typeSpec defines the plural table name and ordered columns for each unit type.
var typeSpec = map[string]struct {
	table   string
	columns []string
}{
	"requirement": {"requirements", []string{"id", "section", "para", "anchor", "verb", "subject", "predicate"}},
	"parameter":   {"parameters", []string{"id", "section", "para", "anchor", "parameter", "symbol", "value", "conditions"}},
	"definition":  {"definitions", []string{"id", "section", "para", "anchor", "term", "definition"}},
	"tbd":         {"tbd", []string{"id", "section", "para", "anchor", "text"}},
}

// typeOrder controls the order tables appear in the output file.
var typeOrder = []string{"requirement", "parameter", "definition", "tbd"}

func writeUnitsMT(path string, units []SemanticUnit) error {
	// Group units by type, preserving source order within each group.
	byType := make(map[string][]SemanticUnit)
	for _, u := range units {
		byType[u.Type] = append(byType[u.Type], u)
	}

	var sb strings.Builder
	written := map[string]bool{}

	// Write known types in fixed order first.
	for _, t := range typeOrder {
		group := byType[t]
		if len(group) == 0 {
			continue
		}
		spec := typeSpec[t]
		fmt.Fprintf(&sb, "%s[%d]{%s}:\n", spec.table, len(group), strings.Join(spec.columns, "|"))
		for _, u := range group {
			fmt.Fprintln(&sb, toonRow(u, spec.columns))
		}
		sb.WriteByte('\n')
		written[t] = true
	}

	// Any unknown types: generic table with all fields serialised as key=val pairs.
	for _, u := range units {
		if written[u.Type] {
			continue
		}
		// Collect unknown type into its own group (handled by the loop below).
		_ = u
	}
	// Write remaining unknown types.
	unknownSeen := map[string]bool{}
	for _, t := range collectUnknownTypes(units, written) {
		if unknownSeen[t] {
			continue
		}
		unknownSeen[t] = true
		cols := []string{"id", "section", "para", "anchor", "fields"}
		var group []SemanticUnit
		for _, u := range units {
			if u.Type == t {
				group = append(group, u)
			}
		}
		fmt.Fprintf(&sb, "%s[%d]{%s}:\n", t, len(group), strings.Join(cols, "|"))
		for _, u := range group {
			fields := serializeFields(u.Fields)
			row := "  " + strings.Join([]string{u.ID, u.SectionPath, u.SourcePara, u.Anchor, fields}, " | ")
			fmt.Fprintln(&sb, row)
		}
		sb.WriteByte('\n')
	}

	return os.WriteFile(path, []byte(sb.String()), 0o644)
}

func collectUnknownTypes(units []SemanticUnit, known map[string]bool) []string {
	seen := map[string]bool{}
	var result []string
	for _, u := range units {
		if !known[u.Type] && !seen[u.Type] {
			seen[u.Type] = true
			result = append(result, u.Type)
		}
	}
	return result
}

func serializeFields(fields map[string]any) string {
	if len(fields) == 0 {
		return "-"
	}
	var parts []string
	for k, v := range fields {
		s := fmt.Sprintf("%v", v)
		s = strings.ReplaceAll(s, "|", "/")
		s = strings.ReplaceAll(s, ";", ",")
		parts = append(parts, k+"="+s)
	}
	return strings.Join(parts, ";")
}

func writeDefsMT(path string, defs []TermDef) error {
	var sb strings.Builder
	fmt.Fprintf(&sb, "definitions[%d]{term|definition|source_id}:\n", len(defs))
	for _, d := range defs {
		term := strings.ReplaceAll(d.Term, "|", "/")
		def := strings.ReplaceAll(d.Definition, "|", "/")
		src := d.SourceID
		if src == "" {
			src = "-"
		}
		fmt.Fprintf(&sb, "  %s | %s | %s\n", term, def, src)
	}
	return os.WriteFile(path, []byte(sb.String()), 0o644)
}

func writeFwdrefsMT(path string, refs []ForwardRef) error {
	var sb strings.Builder
	fmt.Fprintf(&sb, "forward_refs[%d]{unit_id|ref_text|context|resolution|annotation}:\n", len(refs))
	for _, r := range refs {
		resolution := r.Resolution
		if resolution == "" {
			resolution = "-"
		}
		annotation := strings.ReplaceAll(r.Annotation, "|", "/")
		if annotation == "" {
			annotation = "-"
		}
		context := strings.ReplaceAll(r.Context, "|", "/")
		fmt.Fprintf(&sb, "  %s | %s | %s | %s | %s\n",
			r.UnitID, r.RefText, context, resolution, annotation)
	}
	return os.WriteFile(path, []byte(sb.String()), 0o644)
}

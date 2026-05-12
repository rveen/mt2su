package main

import "strings"

// toonTable holds one parsed TOON table block from LLM output.
type toonTable struct {
	name    string
	columns []string
	rows    []map[string]string
}

// parseTOONTables finds all TOON table blocks in raw text.
//
// Header format (non-indented, ends with colon):
//
//	tablename[N]{col1|col2|...}:
//
// Data rows (indented with spaces or tab):
//
//	  val1 | val2 | ...
func parseTOONTables(raw string) []toonTable {
	var tables []toonTable
	var cur *toonTable

	for _, line := range strings.Split(raw, "\n") {
		if len(line) == 0 {
			continue
		}
		isIndented := line[0] == ' ' || line[0] == '\t'
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		if !isIndented && strings.Contains(trimmed, "{") && strings.HasSuffix(trimmed, ":") {
			// Table header line.
			name := trimmed
			if i := strings.IndexAny(name, "[{"); i >= 0 {
				name = name[:i]
			}
			var cols []string
			if s := strings.Index(trimmed, "{"); s >= 0 {
				rest := trimmed[s+1:]
				if e := strings.Index(rest, "}"); e >= 0 {
					for _, c := range strings.Split(rest[:e], "|") {
						cols = append(cols, strings.TrimSpace(c))
					}
				}
			}
			tables = append(tables, toonTable{name: strings.TrimSpace(name), columns: cols})
			cur = &tables[len(tables)-1]
			continue
		}

		if isIndented && cur != nil {
			parts := strings.Split(trimmed, "|")
			if len(parts) < 2 {
				continue
			}
			row := make(map[string]string, len(cur.columns))
			for i, col := range cur.columns {
				if i < len(parts) {
					v := strings.TrimSpace(parts[i])
					if v != "-" { // dash means intentionally blank
						row[col] = v
					}
				}
			}
			cur.rows = append(cur.rows, row)
		}
	}

	return tables
}

// toonBaseFields are columns extracted to SemanticUnit struct fields, not to Fields map.
var toonBaseFields = map[string]bool{"section": true, "para": true, "anchor": true}

// parseTOONResponse converts LLM TOON table output into a pass1Response.
func parseTOONResponse(raw string) pass1Response {
	tables := parseTOONTables(raw)
	var resp pass1Response

	for _, t := range tables {
		name := strings.ToLower(strings.TrimSpace(t.name))

		switch name {
		case "requirements", "parameters", "definitions", "tbd":
			unitType := name
			switch name {
			case "requirements":
				unitType = "requirement"
			case "parameters":
				unitType = "parameter"
			case "definitions":
				unitType = "definition"
			}

			for _, row := range t.rows {
				u := SemanticUnit{
					Type:        unitType,
					SectionPath: row["section"],
					SourcePara:  row["para"],
					Anchor:      row["anchor"],
					Fields:      make(map[string]any),
				}
				for _, col := range t.columns {
					if toonBaseFields[col] {
						continue
					}
					if v := row[col]; v != "" {
						u.Fields[col] = v
					}
				}
				resp.Units = append(resp.Units, u)

				if name == "definitions" {
					resp.NewDefinitions = append(resp.NewDefinitions, TermDef{
						Term:       row["term"],
						Definition: row["definition"],
					})
				}
			}

		case "forward_refs", "fwdrefs":
			for _, row := range t.rows {
				resp.ForwardRefs = append(resp.ForwardRefs, ForwardRef{
					RefText: row["ref_text"],
					Context: row["context"],
				})
			}
		}
	}

	return resp
}

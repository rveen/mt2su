package main

// Heading represents a parsed ATX heading from the MT document.
type Heading struct {
	Level  int
	Text   string
	Offset int // byte offset in source file
}

// Chunk is a section of the document ready for LLM processing.
type Chunk struct {
	Index       int
	StartOffset int      // absolute byte offset in the source document
	SectionPath string   // e.g. "3 > 3.2 > 3.2.1"
	Headings    []string // heading texts present in this chunk
	Text        string   // raw source text (un-numbered)
	TokenEst    int      // rough estimate: len(Text)/4
}

// SemanticUnit is one extracted item from the document.
type SemanticUnit struct {
	ID             string         `json:"id"`
	Type           string         `json:"type"`
	ChunkIndex     int            `json:"chunk_index"`
	SectionPath    string         `json:"section_path"`
	SourcePara     string         `json:"source_para"`
	Anchor         string         `json:"anchor"`
	ForwardRefFlag bool           `json:"forward_ref_flag,omitempty"`
	Fields         map[string]any `json:"fields"`
}

// TermDef is an accumulated textual definition extracted during Pass 1.
type TermDef struct {
	Term       string `json:"term"`
	Definition string `json:"definition"`
	SourceID   string `json:"source_id"`
}

// Parameter is a named numeric or symbolic parameter extracted during Pass 1.
// It is propagated as context to subsequent chunks.
type Parameter struct {
	Name       string `json:"parameter"`
	Symbol     string `json:"symbol,omitempty"`
	Value      string `json:"value"`
	Conditions string `json:"conditions,omitempty"`
	SourceID   string `json:"source_id"`
}

// ForwardRef records an unresolved reference flagged during Pass 1.
type ForwardRef struct {
	UnitID     string `json:"unit_id"`
	RefText    string `json:"ref_text"`
	Context    string `json:"context"`
	Resolution string `json:"resolution,omitempty"`   // filled by Pass 2
	ResolvedTo string `json:"resolved_term,omitempty"` // filled by Pass 2
	Annotation string `json:"annotation,omitempty"`    // filled by Pass 2
}

// ExtractionState accumulates results across all chunks.
type ExtractionState struct {
	Units       []SemanticUnit
	Definitions []TermDef
	Parameters  []Parameter
	ForwardRefs []ForwardRef
}

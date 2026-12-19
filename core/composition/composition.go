package composition

// ClauseKind identifies the conversion state of a preedit segment.
type ClauseKind uint8

const (
	// ClauseRaw is unconverted input.
	ClauseRaw ClauseKind = iota
	// ClauseConverted is converted but not selected.
	ClauseConverted
	// ClauseTarget is selected for conversion.
	ClauseTarget
)

// Clause covers [Start, End) in UTF-8 bytes of preedit text.
type Clause struct {
	Start, End int
	Kind       ClauseKind
}

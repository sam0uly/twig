// Package harness implements the token-for-token comparison of crayon, glint,
// chroma, and tree-sitter (gotreesitter) over a checked-in corpus.
//
// Everything here goes through the public APIs of the four engines. No engine
// internals are referenced and no package in the parent module other than
// samouly.fun/twig/crayon is imported, so the benchmark keeps building as the
// rest of the repository changes.
package harness

// Coarse is the semantic token class used to compare engines that each have
// their own native class vocabulary. It is deliberately smaller than any of
// them: every engine mapping is a total function onto these 13 values.
type Coarse uint8

const (
	Plain Coarse = iota
	Keyword
	Directive
	Type
	Function
	Builtin
	String
	Number
	Comment
	Operator
	Tag
	Attribute
	Heading
)

// CoarseName returns the display name of c.
func (c Coarse) CoarseName() string {
	if int(c) < len(coarseNames) {
		return coarseNames[c]
	}
	return "Unknown"
}

// Fallback returns the coarse fallback grouping used for the AvgCoarse /
// PercentCoarse metrics. It folds distinctions that highlight queries and
// lexers commonly disagree on: Attribute folds into Directive, and Builtin
// folds into Function (matching the Function/Builtin/Macro grouping). All
// other classes, including Plain, are unchanged.
func (c Coarse) Fallback() Coarse {
	switch c {
	case Attribute:
		return Directive
	case Builtin:
		return Function
	default:
		return c
	}
}

var coarseNames = [...]string{
	Plain:     "Plain",
	Keyword:   "Keyword",
	Directive: "Directive",
	Type:      "Type",
	Function:  "Function",
	Builtin:   "Builtin",
	String:    "String",
	Number:    "Number",
	Comment:   "Comment",
	Operator:  "Operator",
	Tag:       "Tag",
	Attribute: "Attribute",
	Heading:   "Heading",
}

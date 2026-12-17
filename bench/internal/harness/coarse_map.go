package harness

import (
	"github.com/alecthomas/chroma/v2"
	"samouly.fun/twig/crayon"
	"tuios.dev/glint"
)

// FromTreeSitterCapture maps a tree-sitter highlight capture name to a coarse
// class. Prefix and exact matches follow the capture taxonomy documented at
// https://tree-sitter.github.io/tree-sitter/3-syntax-highlighting.html and the
// query files bundled with gotreesitter; the exact rules are:
//
//	keyword.directive, preproc*, define, attribute* -> Directive
//	keyword.type                                     -> Type
//	keyword.operator                                 -> Operator
//	keyword*, conditional, repeat, include, exception -> Keyword
//	type*, constructor, module*, namespace*          -> Type
//	function*, method*                               -> Function
//	variable.builtin                                 -> Builtin
//	string.special.key                               -> Attribute
//	string*, character*, markup.raw*, text.literal,
//	text.strong, text.emphasis                       -> String
//	markup.heading*, text.title                      -> Heading
//	number*, float, boolean, constant*               -> Number
//	comment*                                         -> Comment
//	operator, punctuation*                           -> Operator
//	tag.attribute, property, field, variable.member* -> Attribute
//	tag.delimiter                                    -> Operator
//	tag*                                             -> Tag
//	anything else                                    -> Plain
func FromTreeSitterCapture(cap string) Coarse {
	switch {
	case hasAnyPrefix(cap, "keyword.directive", "preproc", "attribute") || cap == "define":
		return Directive
	case cap == "keyword.type":
		return Type
	case cap == "keyword.operator":
		return Operator
	case hasAnyPrefix(cap, "keyword") || cap == "conditional" || cap == "repeat" || cap == "include" || cap == "exception":
		return Keyword
	case hasAnyPrefix(cap, "type", "module", "namespace") || cap == "constructor":
		return Type
	case hasAnyPrefix(cap, "function", "method"):
		return Function
	case cap == "variable.builtin":
		return Builtin
	case cap == "string.special.key":
		return Attribute
	case hasAnyPrefix(cap, "string", "character", "markup.raw") || cap == "text.literal" || cap == "text.strong" || cap == "text.emphasis":
		return String
	case hasAnyPrefix(cap, "markup.heading") || cap == "text.title":
		return Heading
	case hasAnyPrefix(cap, "number", "constant") || cap == "float" || cap == "boolean":
		return Number
	case hasAnyPrefix(cap, "comment"):
		return Comment
	case cap == "operator" || hasAnyPrefix(cap, "punctuation"):
		return Operator
	case cap == "tag.attribute" || cap == "property" || cap == "field" || hasAnyPrefix(cap, "variable.member"):
		return Attribute
	case cap == "tag.delimiter":
		return Operator
	case hasAnyPrefix(cap, "tag"):
		return Tag
	}
	return Plain
}

// FromCrayon maps a crayon token class to a coarse class. Key and Property
// collapse to Attribute because tree-sitter distinguishes mapping keys from
// member properties only in some grammars; keeping both under one coarse class
// means a correct crayon Property is never punished for the query's choice.
func FromCrayon(c crayon.Class) Coarse {
	switch c {
	case crayon.Keyword:
		return Keyword
	case crayon.Directive, crayon.Attribute:
		return Directive
	case crayon.Type:
		return Type
	case crayon.Function, crayon.Macro:
		return Function
	case crayon.Builtin:
		return Builtin
	case crayon.String, crayon.Escape, crayon.Regex:
		return String
	case crayon.Number, crayon.Constant, crayon.Boolean:
		return Number
	case crayon.Key, crayon.Property:
		return Attribute
	case crayon.Tag, crayon.Label:
		return Tag
	case crayon.Comment, crayon.Doc:
		return Comment
	case crayon.Operator, crayon.Punct:
		return Operator
	case crayon.Heading:
		return Heading
	}
	return Plain
}

// FromGlint maps a glint token class to a coarse class.
func FromGlint(c glint.Class) Coarse {
	switch {
	case c == glint.CommentPreproc || c == glint.CommentPreprocFile || c == glint.NameDecorator:
		return Directive
	case c.Category() == glint.Comment:
		return Comment
	case c == glint.KeywordType || c == glint.NameClass || c == glint.NameException || c == glint.NameNamespace:
		return Type
	case c == glint.KeywordConstant || c == glint.NameConstant:
		return Number
	case c.Category() == glint.Keyword:
		return Keyword
	case c == glint.NameFunction || c == glint.NameFunctionMagic || c == glint.NameBuiltin:
		return Function
	case c == glint.NameBuiltinPseudo:
		return Builtin
	case c == glint.NameTag:
		return Tag
	case c == glint.NameAttribute || c == glint.NameProperty:
		return Attribute
	case c.Category() == glint.String || c == glint.Literal || c == glint.LiteralDate:
		return String
	case c.Category() == glint.Number:
		return Number
	case c.Category() == glint.Operator || c.Category() == glint.Punctuation:
		return Operator
	case c == glint.GenericHeading || c == glint.GenericSubheading:
		return Heading
	}
	return Plain
}

// FromChroma maps a chroma token type to a coarse class.
func FromChroma(t chroma.TokenType) Coarse {
	switch {
	case t == chroma.CommentPreproc || t == chroma.CommentPreprocFile || t == chroma.NameDecorator:
		return Directive
	case t.InCategory(chroma.Comment):
		return Comment
	case t == chroma.KeywordType || t == chroma.NameClass || t == chroma.NameException || t == chroma.NameNamespace:
		return Type
	case t == chroma.KeywordConstant || t == chroma.NameConstant:
		return Number
	case t.InCategory(chroma.Keyword):
		return Keyword
	case t == chroma.NameFunction || t == chroma.NameFunctionMagic || t == chroma.NameBuiltin:
		return Function
	case t == chroma.NameBuiltinPseudo:
		return Builtin
	case t == chroma.NameTag:
		return Tag
	case t == chroma.NameAttribute || t == chroma.NameProperty:
		return Attribute
	case t.InSubCategory(chroma.LiteralString) || t == chroma.Literal || t == chroma.LiteralDate:
		return String
	case t.InSubCategory(chroma.LiteralNumber):
		return Number
	case t.InCategory(chroma.Operator) || t == chroma.Punctuation:
		return Operator
	case t == chroma.GenericHeading || t == chroma.GenericSubheading:
		return Heading
	}
	return Plain
}

func hasAnyPrefix(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if len(s) >= len(p) && s[:len(p)] == p {
			return true
		}
	}
	return false
}

// Package core is the dialect-free machinery behind estilo.
package core

import "iter"

// Span is a half-open range of byte offsets into the parsed source.
type Span struct {
	Start int
	End   int
}

// TokenKind is the kind of a token.
type TokenKind uint8

const (
	// WhitespaceToken is a run of spaces, tabs and newlines.
	WhitespaceToken TokenKind = iota
	// CommentToken is a /* */ comment, unclosed ones included.
	CommentToken
	// IdentToken is an identifier such as color or --main-color.
	IdentToken
	// FunctionToken is an identifier and the ( that follows it, such as rgb(.
	FunctionToken
	// AtKeywordToken is @ and an identifier, such as @media.
	AtKeywordToken
	// HashToken is # and a name, such as #fff or #main.
	HashToken
	// StringToken is a quoted string with its quotes, or up to the end of the source when unclosed.
	StringToken
	// BadStringToken is a string that a newline ends before its closing quote.
	BadStringToken
	// URLToken is an unquoted url(…), from url( through the ).
	URLToken
	// BadURLToken is an unquoted url(…) holding a character that url forbids.
	BadURLToken
	// DelimToken is a single code point that starts no other token, such as > or !.
	DelimToken
	// NumberToken is a number such as 1, -0.5 or 1e3.
	NumberToken
	// PercentageToken is a number followed by %.
	PercentageToken
	// DimensionToken is a number followed by a unit, such as 10px.
	DimensionToken
	// CDOToken is <!--.
	CDOToken
	// CDCToken is -->.
	CDCToken
	// ColonToken is :.
	ColonToken
	// SemicolonToken is ;.
	SemicolonToken
	// CommaToken is ,.
	CommaToken
	// OpenSquareToken is [.
	OpenSquareToken
	// CloseSquareToken is ].
	CloseSquareToken
	// OpenParenToken is (.
	OpenParenToken
	// CloseParenToken is ).
	CloseParenToken
	// OpenCurlyToken is {.
	OpenCurlyToken
	// CloseCurlyToken is }.
	CloseCurlyToken
	// LineCommentToken is a // comment through the end of its line, with Dialect.LineComments.
	LineCommentToken
	// InterpolationToken is the #{ that opens an interpolation, with Dialect.Interpolation.
	InterpolationToken
	// VariableToken is $ and an identifier, such as $main-color, with Dialect.Variables.
	VariableToken
)

// String returns the name CSS Syntax Level 3 gives the token type, such as ident or [.
func (kind TokenKind) String() string {
	names := [...]string{
		WhitespaceToken:    "whitespace",
		CommentToken:       "comment",
		IdentToken:         "ident",
		FunctionToken:      "function",
		AtKeywordToken:     "at-keyword",
		HashToken:          "hash",
		StringToken:        "string",
		BadStringToken:     "bad-string",
		URLToken:           "url",
		BadURLToken:        "bad-url",
		DelimToken:         "delim",
		NumberToken:        "number",
		PercentageToken:    "percentage",
		DimensionToken:     "dimension",
		CDOToken:           "CDO",
		CDCToken:           "CDC",
		ColonToken:         "colon",
		SemicolonToken:     "semicolon",
		CommaToken:         "comma",
		OpenSquareToken:    "[",
		CloseSquareToken:   "]",
		OpenParenToken:     "(",
		CloseParenToken:    ")",
		OpenCurlyToken:     "{",
		CloseCurlyToken:    "}",
		LineCommentToken:   "line-comment",
		InterpolationToken: "interpolation",
		VariableToken:      "variable",
	}

	if int(kind) >= len(names) {
		return "unknown"
	}

	return names[kind]
}

// Token is a token of the source. Its Span slices the raw text, escapes undecoded.
type Token struct {
	Span

	Kind TokenKind
}

// NodeKind is the kind of a Node.
type NodeKind uint8

const (
	// AtRuleNode is an at-rule such as @media (…) { … } or @import "a.css";.
	AtRuleNode NodeKind = iota
	// RuleNode is a qualified rule: a selector and its block.
	RuleNode
	// DeclarationNode is a property and its value, such as color: red !important.
	DeclarationNode
	// CommentNode is a comment that stands between rules or declarations.
	CommentNode
)

// String returns the kind's name in kebab-case, such as at-rule.
func (kind NodeKind) String() string {
	names := [...]string{
		AtRuleNode:      "at-rule",
		RuleNode:        "rule",
		DeclarationNode: "declaration",
		CommentNode:     "comment",
	}

	if int(kind) >= len(names) {
		return "unknown"
	}

	return names[kind]
}

// Node is an at-rule, rule, declaration or comment.
type Node struct {
	Span

	Kind NodeKind
	// Name is the at-keyword of an at-rule or the property of a declaration.
	Name Span
	// Prelude is the selector, the at-rule prelude or the value without its flags, trimmed.
	Prelude []Token
	// Flags holds each flag after a value, such as !important.
	Flags []Span
	// Block is the span inside the braces, nil when there are none.
	Block    *Span
	Children []Node
}

// Error is a syntax error at a span of the source.
type Error struct {
	Span

	Code ErrorCode
}

// Sheet is the result of Parse. Errors are sorted by start.
type Sheet struct {
	Source string
	Within Span
	Tokens []Token
	Nodes  []Node
	Errors []Error
}

// All yields every node of the sheet in source order, each before its children.
func (sheet *Sheet) All() iter.Seq[*Node] {
	return func(yield func(*Node) bool) {
		yieldNodes(sheet.Nodes, yield)
	}
}

func yieldNodes(nodes []Node, yield func(*Node) bool) bool {
	for index := range nodes {
		if !yield(&nodes[index]) || !yieldNodes(nodes[index].Children, yield) {
			return false
		}
	}

	return true
}

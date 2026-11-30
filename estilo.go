// Package estilo parses CSS, SCSS and Tailwind CSS into tokens and a tree with exact byte
// offsets. Parse never fails: it returns the tree with a list of errors.
package estilo

import (
	"github.com/cstrlcs/estilo/internal/core"
)

type (
	// Span is a half-open range of byte offsets into the parsed source.
	Span = core.Span
	// Token is a token of the source. Its Span slices the raw text, escapes undecoded.
	Token = core.Token
	// TokenKind is the kind of a token.
	TokenKind = core.TokenKind
	// Node is an at-rule, rule, declaration or comment.
	Node = core.Node
	// NodeKind is the kind of a Node.
	NodeKind = core.NodeKind
	// Sheet is the result of Parse.
	Sheet = core.Sheet
	// Call is a function call that Sheet.Calls finds, such as v-bind(color).
	Call = core.Call
	// Error is a syntax error at a span of the source.
	Error = core.Error
	// ErrorCode names a syntax error in kebab-case.
	ErrorCode = core.ErrorCode
	// Dialect describes how a style language differs from CSS Syntax Level 3.
	Dialect = core.Dialect
	// AtRule describes where an at-rule may stand and what it holds.
	AtRule = core.AtRule
	// Presence says whether an at-rule has a block.
	Presence = core.Presence
	// Contents is what a block holds besides comments.
	Contents = core.Contents
	// Placement says where an at-rule may stand.
	Placement = core.Placement
	// Order places an at-rule among the top-level rules of a sheet.
	Order = core.Order
)

// The token kinds.
const (
	// WhitespaceToken is a run of spaces, tabs and newlines.
	WhitespaceToken = core.WhitespaceToken
	// CommentToken is a /* */ comment, unclosed ones included.
	CommentToken = core.CommentToken
	// IdentToken is an identifier such as color or --main-color.
	IdentToken = core.IdentToken
	// FunctionToken is an identifier and the ( that follows it, such as rgb(.
	FunctionToken = core.FunctionToken
	// AtKeywordToken is @ and an identifier, such as @media.
	AtKeywordToken = core.AtKeywordToken
	// HashToken is # and a name, such as #fff or #main.
	HashToken = core.HashToken
	// StringToken is a quoted string with its quotes, or up to the end of the source when unclosed.
	StringToken = core.StringToken
	// BadStringToken is a string that a newline ends before its closing quote.
	BadStringToken = core.BadStringToken
	// URLToken is an unquoted url(…), from url( through the ).
	URLToken = core.URLToken
	// BadURLToken is an unquoted url(…) holding a character that url forbids.
	BadURLToken = core.BadURLToken
	// DelimToken is a single code point that starts no other token, such as > or !.
	DelimToken = core.DelimToken
	// NumberToken is a number such as 1, -0.5 or 1e3.
	NumberToken = core.NumberToken
	// PercentageToken is a number followed by %.
	PercentageToken = core.PercentageToken
	// DimensionToken is a number followed by a unit, such as 10px.
	DimensionToken = core.DimensionToken
	// CDOToken is <!--.
	CDOToken = core.CDOToken
	// CDCToken is -->.
	CDCToken = core.CDCToken
	// ColonToken is :.
	ColonToken = core.ColonToken
	// SemicolonToken is ;.
	SemicolonToken = core.SemicolonToken
	// CommaToken is ,.
	CommaToken = core.CommaToken
	// OpenSquareToken is [.
	OpenSquareToken = core.OpenSquareToken
	// CloseSquareToken is ].
	CloseSquareToken = core.CloseSquareToken
	// OpenParenToken is (.
	OpenParenToken = core.OpenParenToken
	// CloseParenToken is ).
	CloseParenToken = core.CloseParenToken
	// OpenCurlyToken is {.
	OpenCurlyToken = core.OpenCurlyToken
	// CloseCurlyToken is }.
	CloseCurlyToken = core.CloseCurlyToken
	// LineCommentToken is a // comment through the end of its line, with Dialect.LineComments.
	LineCommentToken = core.LineCommentToken
	// InterpolationToken is the #{ that opens an interpolation, with Dialect.Interpolation.
	InterpolationToken = core.InterpolationToken
	// VariableToken is $ and an identifier, such as $main-color, with Dialect.Variables.
	VariableToken = core.VariableToken
)

// The node kinds.
const (
	// AtRuleNode is an at-rule such as @media (…) { … } or @import "a.css";.
	AtRuleNode = core.AtRuleNode
	// RuleNode is a qualified rule: a selector and its block.
	RuleNode = core.RuleNode
	// DeclarationNode is a property and its value, such as color: red !important.
	DeclarationNode = core.DeclarationNode
	// CommentNode is a comment that stands between rules or declarations.
	CommentNode = core.CommentNode
)

// The presences of an at-rule's block.
const (
	// Optional lets the at-rule end with a block or a semicolon.
	Optional = core.Optional
	// Required reports an at-rule without a block, such as @media screen;.
	Required = core.Required
	// Forbidden reports an at-rule with a block, such as @import "a.css" {}.
	Forbidden = core.Forbidden
)

// The contents of an at-rule's block.
const (
	// Mixed holds declarations, qualified rules and at-rules, as the block of a style rule does.
	Mixed = core.Mixed
	// Inherited holds what the block around the at-rule holds, as @media does.
	Inherited = core.Inherited
	// Declarations holds declarations and the at-rules whose Within names it, as @page does.
	Declarations = core.Declarations
	// Rules holds qualified rules and the at-rules whose Within names it, as @keyframes does.
	Rules = core.Rules
)

// The placements of an at-rule.
const (
	// Anywhere lets the at-rule stand wherever the contents of the block around it allow.
	Anywhere = core.Anywhere
	// OutsideStyleRules reports the at-rule inside a style rule at any depth, as @font-face is.
	OutsideStyleRules = core.OutsideStyleRules
	// TopLevel reports the at-rule anywhere but the top level of the sheet.
	TopLevel = core.TopLevel
	// First reports the at-rule anywhere but at the start of the sheet, as @charset is.
	First = core.First
)

// The orders of an at-rule among the top-level rules.
const (
	// Unordered neither is checked nor constrains the rules after it.
	Unordered = core.Unordered
	// Ordinary ends the leading rules, as every qualified rule does.
	Ordinary = core.Ordinary
	// Interleaved may stand before the leading rules, but after one it ends them.
	Interleaved = core.Interleaved
	// Leading is the lowest leading order; Leading+1 must come before it, and so on.
	Leading = core.Leading
)

// The error codes.
const (
	// ErrBadString is a string that a newline ends before its closing quote.
	ErrBadString = core.ErrBadString
	// ErrBadURL is an unquoted url(…) holding a character or escape that url forbids.
	ErrBadURL = core.ErrBadURL
	// ErrInvalidEscape is a \ before a newline outside a string and an unquoted url(…).
	ErrInvalidEscape = core.ErrInvalidEscape
	// ErrUnclosedComment is a /* comment that the source ends inside.
	ErrUnclosedComment = core.ErrUnclosedComment
	// ErrUnclosedEscape is a \ at the end of the source outside a string.
	ErrUnclosedEscape = core.ErrUnclosedEscape
	// ErrUnclosedString is a string that the source ends inside.
	ErrUnclosedString = core.ErrUnclosedString
	// ErrUnclosedURL is an unquoted url(…) that the source ends inside.
	ErrUnclosedURL = core.ErrUnclosedURL
	// ErrInvalidDeclaration is text that reads as neither a declaration nor a rule.
	ErrInvalidDeclaration = core.ErrInvalidDeclaration
	// ErrInvalidRule is a qualified rule the tree builder drops, or an at-rule its dialect rejects.
	ErrInvalidRule = core.ErrInvalidRule
	// ErrNestingTooDeep is a {, (, [ or function nested more than 512 levels deep.
	ErrNestingTooDeep = core.ErrNestingTooDeep
	// ErrUnclosedBlock is a {, (, [ or function that the source ends inside.
	ErrUnclosedBlock = core.ErrUnclosedBlock
	// ErrUnmatchedBracket is a }, ) or ] that closes nothing.
	ErrUnmatchedBracket = core.ErrUnmatchedBracket
	// ErrMisplacedAtRule is an at-rule that stands where its dialect does not let it.
	ErrMisplacedAtRule = core.ErrMisplacedAtRule
	// ErrMisplacedDeclaration is a declaration in a block that admits none.
	ErrMisplacedDeclaration = core.ErrMisplacedDeclaration
	// ErrMisplacedRule is a qualified rule in a block that admits none.
	ErrMisplacedRule = core.ErrMisplacedRule
	// ErrMissingBlock is an at-rule without the block, or the contents, its dialect requires.
	ErrMissingBlock = core.ErrMissingBlock
	// ErrUnexpectedBlock is an at-rule with a block, or contents, its dialect forbids.
	ErrUnexpectedBlock = core.ErrUnexpectedBlock
	// ErrUnclosedInterpolation is a #{ that the source ends inside.
	ErrUnclosedInterpolation = core.ErrUnclosedInterpolation
	// ErrInvalidExpression is a value its dialect reads as an expression that does not parse.
	ErrInvalidExpression = core.ErrInvalidExpression
	// ErrInvalidPrelude is an at-rule prelude that does not follow its dialect's grammar.
	ErrInvalidPrelude = core.ErrInvalidPrelude
	// ErrInvalidFlag is a flag after a value that its declaration does not take.
	ErrInvalidFlag = core.ErrInvalidFlag
)

// Parse reads the whole source in dialect; nil means the zero Dialect.
func Parse(source string, dialect *Dialect) *Sheet {
	return core.Parse(source, Span{Start: 0, End: len(source)}, dialect)
}

// ParseWithin reads only the window within of source, such as the body of a <style> element.
// Offsets stay absolute in source.
func ParseWithin(source string, within Span, dialect *Dialect) *Sheet {
	return core.Parse(source, within, dialect)
}

// Unescape decodes the CSS escapes of an identifier, turning NUL and invalid UTF-8 into U+FFFD.
func Unescape(text string) string {
	return core.Unescape(text)
}

// ErrorCodes returns every ErrorCode the parser reports, in a new slice.
func ErrorCodes() []ErrorCode {
	return core.ErrorCodes()
}

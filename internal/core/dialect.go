package core

// Dialect describes how a style language differs from CSS Syntax Level 3. The zero value is
// CSS with nesting and no at-rule table.
type Dialect struct {
	// TopLevelDeclarations reads name: value; outside any rule as a declaration.
	TopLevelDeclarations bool
	// TopLevelSemicolons ends a top-level statement at a ;, as a block does.
	TopLevelSemicolons bool
	// WildcardProperties reads a custom property name ending in *, such as --color-*.
	WildcardProperties bool
	// LineComments reads // through the end of the line as a comment.
	LineComments bool
	// Interpolation reads #{…} in selectors, names, values, preludes, strings and url(…).
	Interpolation bool
	// Variables reads $name as a variable and $name: value; as a declaration in any block.
	Variables bool
	// URLFunctions reads a url( whose contents are not an unquoted URL as a function.
	URLFunctions bool
	// TrailingEscapes reads a \ that ends the source as U+FFFD, without an error.
	TrailingEscapes bool
	// Flags lists the names a ! may put after a value; nil means important alone.
	Flags []string
	// NestedProperties reads font: { family: x } as a declaration with a block.
	NestedProperties bool
	// PropertyHacks reads a name after *, ., : or #, such as *zoom, as a property.
	PropertyHacks bool
	// AtRules describes an at-rule by its name without the @; nil leaves every at-rule generic.
	AtRules func(name string) AtRule

	grammar func(sheet *Sheet) []Error
}

// WithGrammar returns a copy of dialect that adds the errors of grammar to every sheet.
func WithGrammar(dialect Dialect, grammar func(sheet *Sheet) []Error) *Dialect {
	dialect.grammar = grammar

	return &dialect
}

// AtRule describes where an at-rule may stand and what it holds.
type AtRule struct {
	// Block says whether the at-rule has a block.
	Block Presence
	// Contents is what the block holds.
	Contents Contents
	// RuleContents is what the blocks of the rules in the block hold, as in @keyframes.
	RuleContents Contents
	// Placement says where the at-rule may stand.
	Placement Placement
	// Within names the at-rules whose block it must stand in directly, as margin rules in @page.
	Within []string
	// InDeclarations lets the at-rule stand wherever a declaration may.
	InDeclarations bool
	// RawDeclarations names the declarations whose values are raw at any depth of the block.
	RawDeclarations []string
	// PlainStrings reads the strings of the prelude without interpolation, as in @use.
	PlainStrings bool
	// Order places the at-rule among the top-level rules.
	Order Order
	// StatementOrder replaces Order when the at-rule has no block; zero keeps Order.
	StatementOrder Order
}

// Presence says whether an at-rule has a block.
type Presence uint8

const (
	// Optional lets the at-rule end with a block or a semicolon.
	Optional Presence = iota
	// Required reports an at-rule without a block, such as @media screen;.
	Required
	// Forbidden reports an at-rule with a block, such as @import "a.css" {}.
	Forbidden
)

// Contents is what a block holds besides comments.
type Contents uint8

const (
	// Mixed holds declarations, qualified rules and at-rules, as the block of a style rule does.
	Mixed Contents = iota
	// Inherited holds what the block around the at-rule holds, as @media does.
	Inherited
	// Declarations holds declarations and the at-rules whose Within names it, as @page does.
	Declarations
	// Rules holds qualified rules and the at-rules whose Within names it, as @keyframes does.
	Rules
)

// Placement says where an at-rule may stand.
type Placement uint8

const (
	// Anywhere lets the at-rule stand wherever the contents of the block around it allow.
	Anywhere Placement = iota
	// OutsideStyleRules reports the at-rule inside a style rule at any depth, as @font-face is.
	OutsideStyleRules
	// TopLevel reports the at-rule anywhere but the top level of the sheet.
	TopLevel
	// First reports the at-rule anywhere but at the start of the sheet, as @charset is.
	First
)

// Order places an at-rule among the top-level rules of a sheet.
type Order int

const (
	// Unordered neither is checked nor constrains the rules after it.
	Unordered Order = iota
	// Ordinary ends the leading rules, as every qualified rule does.
	Ordinary
	// Interleaved may stand before the leading rules, but after one it ends them, as @layer x; does.
	Interleaved
	// Leading is the lowest leading order; Leading+1 must come before it, and so on.
	Leading
)

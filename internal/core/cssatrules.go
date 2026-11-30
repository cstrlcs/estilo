package core

import "strings"

const (
	namespaceOrder = Leading
	importOrder    = Leading + 1
)

// CSSAtRules describes the at-rules of the CSS modules.
//
//nolint:cyclop // a lookup table: one case per kind of at-rule, no logic
func CSSAtRules(name string) AtRule {
	switch strings.Map(asciiLower, Unescape(name)) {
	case "charset":
		return AtRule{Block: Forbidden, Placement: First}
	case "import":
		return AtRule{Block: Forbidden, Placement: TopLevel, Order: importOrder}
	case "namespace":
		return AtRule{Block: Forbidden, Placement: TopLevel, Order: namespaceOrder}
	case "layer":
		return AtRule{Contents: Inherited, Order: Ordinary, StatementOrder: Interleaved}
	case "media", "supports", "container", "starting-style":
		return AtRule{Block: Required, Contents: Inherited, Order: Ordinary}
	case "scope":
		return AtRule{Block: Required, Order: Ordinary}
	case "supports-condition":
		return AtRule{Block: Required}
	case "font-face", "font-palette-values", "counter-style", "color-profile", "view-transition",
		"position-try", "page", "font-feature-values":
		return AtRule{
			Block:     Required,
			Contents:  Declarations,
			Placement: OutsideStyleRules,
			Order:     Ordinary,
		}
	case "top-left-corner", "top-left", "top-center", "top-right", "top-right-corner",
		"bottom-left-corner", "bottom-left", "bottom-center", "bottom-right",
		"bottom-right-corner", "left-top", "left-middle", "left-bottom", "right-top",
		"right-middle", "right-bottom":
		return AtRule{Block: Required, Contents: Declarations, Within: []string{"page"}}
	case "stylistic", "historical-forms", "styleset", "character-variant", "swash", "ornaments",
		"annotation":
		return AtRule{
			Block:    Required,
			Contents: Declarations,
			Within:   []string{"font-feature-values"},
		}
	case "property":
		return AtRule{Contents: Declarations, Placement: OutsideStyleRules, Order: Ordinary}
	case "keyframes":
		return AtRule{
			Block:        Required,
			Contents:     Rules,
			RuleContents: Declarations,
			Placement:    OutsideStyleRules,
			Order:        Ordinary,
		}
	case "custom-media":
		return AtRule{Block: Forbidden, Placement: OutsideStyleRules, Order: Ordinary}
	default:
		return AtRule{}
	}
}

func asciiLower(char rune) rune {
	if char < 'A' || char > 'Z' {
		return char
	}

	return char + 'a' - 'A'
}

// Package scss is the dialect of SCSS as Dart Sass 1.108.2 parses it. It checks syntax only,
// without evaluating anything.
package scss

import "github.com/cstrlcs/estilo/internal/core"

// Dialect returns a new SCSS dialect.
func Dialect() *core.Dialect {
	tokenOptions := core.Dialect{
		LineComments:  true,
		Interpolation: true,
		Variables:     true,
		URLFunctions:  true,
	}
	dialect := tokenOptions
	dialect.TopLevelSemicolons = true
	dialect.Flags = []string{"important", defaultFlag, "global"}
	dialect.NestedProperties = true
	dialect.PropertyHacks = true
	dialect.TrailingEscapes = true
	rules := atRules([]string{"result"})
	dialect.AtRules = rules

	return core.WithGrammar(dialect, func(sheet *core.Sheet) []core.Error {
		return grammar(sheet, tokenOptions, rules)
	})
}

// Package css is the dialect of current CSS, the CSS Syntax Level 3 Editor's Draft with nesting.
package css

import (
	"strings"

	"github.com/cstrlcs/estilo/internal/core"
)

const (
	declarationStart = `@charset "`
	declarationEnd   = `";`
	sniffedBytes     = 1024
	lastASCII        = 0x7f
)

// Dialect returns a new CSS dialect.
func Dialect() *core.Dialect {
	return core.WithGrammar(core.Dialect{AtRules: core.CSSAtRules}, grammar)
}

func grammar(sheet *core.Sheet) []core.Error {
	var errors []core.Error

	for node := range sheet.All() {
		if node.Kind != core.AtRuleNode || node.Block != nil ||
			!core.NamesInclude(
				[]string{"charset"},
				sheet.Source[node.Name.Start+len("@"):node.Name.End],
			) {
			continue
		}

		if !isEncodingDeclaration(sheet.Source[node.Start:node.End], node.End-sheet.Within.Start) {
			errors = append(errors, core.Error{Span: node.Span, Code: core.ErrInvalidRule})
		}
	}

	return errors
}

func isEncodingDeclaration(text string, end int) bool {
	label, ok := strings.CutPrefix(text, declarationStart)
	if !ok || end > sniffedBytes {
		return false
	}

	label, ok = strings.CutSuffix(label, declarationEnd)
	if !ok {
		return false
	}

	for index := range len(label) {
		if label[index] == '"' || label[index] > lastASCII {
			return false
		}
	}

	return true
}

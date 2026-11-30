package core

import (
	"cmp"
	"slices"
)

// Parse reads the window within of source in dialect; nil means the zero Dialect.
func Parse(source string, within Span, dialect *Dialect) *Sheet {
	if dialect == nil {
		dialect = &Dialect{}
	}

	within.End = min(max(within.End, 0), len(source))
	within.Start = min(max(within.Start, 0), within.End)

	tokens, errors := Tokenize(source, within, dialect)
	sheet := &Sheet{Source: source, Within: within, Tokens: tokens}
	tooDeep := slices.ContainsFunc(errors, func(found Error) bool {
		return found.Code == ErrNestingTooDeep
	})
	errors = append(errors, build(sheet, dialect, tooDeep)...)
	sheet.Errors = errors
	checkAtRules(sheet, dialect)

	if dialect.grammar != nil {
		sortErrors(sheet.Errors)
		sheet.Errors = append(sheet.Errors, dialect.grammar(sheet)...)
	}

	sortErrors(sheet.Errors)
	sheet.Errors = dropDuplicates(sheet.Errors)

	return sheet
}

func sortErrors(errors []Error) {
	slices.SortStableFunc(errors, func(left, right Error) int {
		return cmp.Compare(left.Start, right.Start)
	})
}

func dropDuplicates(errors []Error) []Error {
	kept := errors[:0]
	run := 0

	for _, found := range errors {
		if len(kept) > 0 && kept[len(kept)-1].Start != found.Start {
			run = len(kept)
		}

		if !slices.Contains(kept[run:], found) {
			kept = append(kept, found)
		}
	}

	return kept
}

package scss

import (
	"strings"

	"github.com/cstrlcs/estilo/internal/core"
)

func (check *checker) mediaRule(node *core.Node, around context) {
	p := check.preludeParser(node)
	p.mediaQueryList()
	p.expectEnd(core.ErrInvalidPrelude)
	check.finish(p)
	check.block(node.Children, around)
}

func (p *parser) expectWhitespace() bool {
	if p.pos >= len(p.tokens) || !core.IsTrivia(p.kind(p.pos)) {
		return p.fail(core.ErrInvalidPrelude, p.pos)
	}

	p.skip()

	return true
}

func (p *parser) mediaQueryList() {
	for !p.failed {
		p.skip()
		p.mediaQuery()
		p.skip()

		if p.kind(p.pos) != core.CommaToken {
			break
		}

		p.pos++
	}
}

func (p *parser) mediaQuery() {
	if p.kind(p.pos) == core.OpenParenToken {
		p.mediaInParens()
		p.mediaLogic()

		return
	}

	first, ok := p.interpolatedIdentifier()
	if !ok {
		return
	}

	if strings.EqualFold(first.plain, notWord) {
		if !p.expectWhitespace() {
			return
		}

		if !p.startsInterpolatedIdentifier(p.pos) {
			p.mediaOrInterpolation()

			return
		}
	}

	p.skip()

	if !p.startsInterpolatedIdentifier(p.pos) {
		return
	}

	p.mediaType()
}

func (p *parser) mediaType() {
	second, ok := p.interpolatedIdentifier()
	if !ok {
		return
	}

	if !strings.EqualFold(second.plain, andWord) && !p.scanKeyword(andWord) {
		return
	}

	if !p.expectWhitespace() {
		return
	}

	if p.keyword(p.pos, notWord) {
		p.pos++

		if p.expectWhitespace() {
			p.mediaOrInterpolation()
		}

		return
	}

	p.mediaSequence(andWord)
}

func (p *parser) mediaLogic() {
	switch {
	case p.scanKeyword(andWord):
		if p.expectWhitespace() {
			p.mediaSequence(andWord)
		}
	case p.scanKeyword(orWord):
		if p.expectWhitespace() {
			p.mediaSequence(orWord)
		}
	default:
	}
}

func (p *parser) mediaSequence(operator string) {
	for !p.failed {
		p.mediaOrInterpolation()

		if !p.scanKeyword(operator) {
			return
		}

		p.expectWhitespace()
	}
}

func (p *parser) mediaOrInterpolation() {
	p.skip()

	if p.kind(p.pos) == core.InterpolationToken {
		p.interpolation()

		return
	}

	p.mediaInParens()
}

func (p *parser) mediaInParens() {
	if !p.descend() {
		return
	}

	defer p.ascend()

	p.skip()

	if p.kind(p.pos) != core.OpenParenToken {
		p.fail(core.ErrInvalidPrelude, p.pos)

		return
	}

	p.pos++
	p.skip()

	switch {
	case p.kind(p.pos) == core.OpenParenToken:
		p.mediaInParens()
		p.mediaLogic()
	case p.keyword(p.pos, notWord):
		p.pos++

		if p.expectWhitespace() {
			p.mediaOrInterpolation()
		}
	default:
		p.mediaFeature()
	}

	p.expect(core.CloseParenToken)
}

func (p *parser) mediaFeature() {
	if !p.expression(stopComparison, false) {
		return
	}

	if p.kind(p.pos) == core.ColonToken {
		p.pos++
		p.expression(stopNever, false)

		return
	}

	first := p.comparison()
	if first == "" || !p.expression(stopComparison, false) {
		return
	}

	if first != "=" && p.isDelim(p.pos, first) {
		p.comparison()
		p.expression(stopComparison, false)
	}
}

func (p *parser) comparison() string {
	operator := p.text(p.pos)
	if !p.isDelim(p.pos, "<") && !p.isDelim(p.pos, ">") && !p.isDelim(p.pos, "=") {
		return ""
	}

	p.pos++

	if operator != "=" && p.adjacentDelim(p.pos, "=") {
		p.pos++
	}

	return operator
}

func (check *checker) supportsRule(node *core.Node, around context) {
	p := check.preludeParser(node)
	p.supportsCondition()
	p.expectEnd(core.ErrInvalidPrelude)
	check.finish(p)
	check.block(node.Children, around)
}

func (p *parser) supportsCondition() {
	if p.scanKeyword(notWord) {
		p.supportsInParens()

		return
	}

	p.supportsInParens()

	operator := ""

	for !p.failed {
		p.skip()

		if p.kind(p.pos) != core.IdentToken {
			return
		}

		word := strings.ToLower(p.text(p.pos))
		if operator == "" && word == orWord {
			operator = word
		} else if operator == "" {
			operator = andWord
		}

		if word != operator {
			p.fail(core.ErrInvalidPrelude, p.pos)

			return
		}

		p.pos++
		p.supportsInParens()
	}
}

func (p *parser) supportsInParens() {
	if !p.descend() {
		return
	}

	defer p.ascend()

	p.skip()

	if p.kind(p.pos) == core.URLToken {
		p.pos++
		p.embedded(p.pos - 1)

		return
	}

	if p.startsInterpolatedIdentifier(p.pos) {
		p.supportsFunction()

		return
	}

	if p.kind(p.pos) != core.OpenParenToken {
		p.fail(core.ErrInvalidPrelude, p.pos)

		return
	}

	p.pos++
	p.skip()

	switch {
	case p.scanKeyword(notWord):
		p.supportsInParens()
	case p.kind(p.pos) == core.OpenParenToken:
		p.supportsCondition()
	default:
		p.supportsDeclaration()
	}

	p.expect(core.CloseParenToken)
}

func (p *parser) supportsFunction() {
	start := p.pos

	found, ok := p.interpolatedIdentifier()
	if !ok {
		return
	}

	if strings.EqualFold(found.plain, notWord) {
		p.fail(core.ErrInvalidPrelude, start)

		return
	}

	if p.adjacentKind(p.pos, core.OpenParenToken) {
		p.pos++
		p.rawValue(rawOptions{semicolons: true})
		p.expect(core.CloseParenToken)

		return
	}

	if !found.interpolation || found.pieces > 1 {
		p.fail(core.ErrInvalidPrelude, start)
	}
}

func (p *parser) supportsDeclaration() {
	start := p.save()
	nameStart := p.next(p.pos)

	if p.expression(stopNever, false) && p.kind(p.pos) == core.ColonToken {
		p.pos++
		p.supportsValue(nameStart)

		return
	}

	failure := p.save()
	p.restore(start)

	if !p.supportsAnything() {
		return
	}

	p.rawValue(rawOptions{semicolons: true, noColons: true})

	if p.kind(p.pos) == core.ColonToken {
		p.restore(failure)

		if !p.failed {
			p.fail(core.ErrInvalidPrelude, p.pos)
		}
	}
}

func (p *parser) supportsAnything() bool {
	p.skip()

	if p.kind(p.pos) == core.URLToken {
		p.pos++

		return p.embedded(p.pos - 1)
	}

	found, ok := p.interpolatedIdentifier()

	return ok && (!found.interpolation || found.pieces != 1 || !p.supportsOperation())
}

func (p *parser) supportsValue(nameStart int) {
	if p.kind(nameStart) == core.IdentToken &&
		strings.HasPrefix(p.text(nameStart), "--") && p.next(nameStart+1) == p.pos-1 {
		if !p.rawValue(rawOptions{}) {
			p.fail(core.ErrInvalidPrelude, p.pos)
		}

		return
	}

	p.expression(stopNever, false)
}

func (p *parser) supportsOperation() bool {
	saved := p.save()
	operator := ""

	for !p.failed {
		p.skip()

		word := strings.ToLower(p.text(p.pos))
		if p.kind(p.pos) != core.IdentToken || operator == "" && word != andWord && word != orWord {
			break
		}

		if operator == "" {
			operator = word
		}

		if word != operator {
			p.fail(core.ErrInvalidPrelude, p.pos)

			return true
		}

		p.pos++
		p.supportsInParens()
	}

	if operator == "" {
		p.restore(saved)

		return false
	}

	return true
}

func (p *parser) importSupports() {
	p.skip()

	switch {
	case p.scanKeyword(notWord):
		p.supportsInParens()
	case p.kind(p.pos) == core.OpenParenToken:
		p.supportsCondition()
	case p.startsInterpolatedIdentifier(p.pos) && p.importSupportsFunction():
	default:
		nameStart := p.next(p.pos)
		if p.expression(stopNever, false) && p.expect(core.ColonToken) {
			p.supportsValue(nameStart)
		}
	}
}

func (p *parser) importSupportsFunction() bool {
	saved := p.save()

	if _, ok := p.interpolatedIdentifier(); !ok || !p.adjacentKind(p.pos, core.OpenParenToken) {
		p.restore(saved)

		return false
	}

	p.pos++
	p.rawValue(rawOptions{semicolons: true})
	p.expect(core.CloseParenToken)

	return true
}

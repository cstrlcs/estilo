package scss

import "github.com/cstrlcs/estilo/internal/core"

type argumentList struct {
	names      names
	positional int
	rest       bool
	done       bool
}

func (p *parser) arguments(allowEmptySecond, mixin bool) bool {
	list := argumentList{names: p.check.names()}
	ok := p.argumentList(&list, allowEmptySecond, mixin)
	list.names.release()

	return ok
}

func (p *parser) argumentList(list *argumentList, allowEmptySecond, mixin bool) bool {
	p.pos++
	p.skip()

	for !list.done && p.lookingAtExpression() {
		if !p.argument(list, mixin) {
			return false
		}

		if list.done || p.kind(p.pos) != core.CommaToken {
			break
		}

		p.pos++
		p.skip()

		if allowEmptySecond && list.onlyFirst() && p.kind(p.pos) == core.CloseParenToken {
			break
		}
	}

	return p.expect(core.CloseParenToken)
}

func (list *argumentList) onlyFirst() bool {
	return list.positional == 1 && list.names.empty() && !list.rest
}

func (p *parser) argument(list *argumentList, mixin bool) bool {
	start := p.pos
	if !p.expression(stopComma, !mixin) {
		return false
	}

	variable, name := p.singleVariable(start)

	switch {
	case variable && p.kind(p.pos) == core.ColonToken:
		if !list.names.add(name) {
			return p.fail(core.ErrInvalidExpression, start)
		}

		p.pos++

		return p.expression(stopComma, !mixin)
	case p.isDelim(p.pos, "."):
		return p.restArgument(list)
	case !list.names.empty():
		return p.fail(core.ErrInvalidExpression, start)
	default:
		list.positional++

		return true
	}
}

func (p *parser) restArgument(list *argumentList) bool {
	if !p.ellipsis() {
		return false
	}

	list.done = list.rest
	list.rest = true

	if list.done {
		p.skipComma()
	}

	return true
}

func (p *parser) skipComma() {
	p.skip()

	if p.kind(p.pos) == core.CommaToken {
		p.pos++
	}
}

func (p *parser) singleVariable(start int) (bool, string) {
	first := p.next(start)
	last := first

	if p.kind(first) == core.IdentToken && p.adjacentDelim(first+1, ".") {
		last = first + namespaceTokens
	}

	if p.kind(last) != core.VariableToken || p.next(last+1) != p.pos ||
		last != first && !p.adjacent(last) {
		return false, ""
	}

	return true, normalized(p.text(last)[len("$"):])
}

func (p *parser) ellipsis() bool {
	for index := p.pos; index < p.pos+ellipsisTokens; index++ {
		if !p.isDelim(index, ".") {
			return p.fail(core.ErrInvalidExpression, index)
		}
	}

	p.pos += ellipsisTokens

	return true
}

func (p *parser) parameters() bool {
	p.skip()

	if p.kind(p.pos) != core.OpenParenToken {
		return p.fail(core.ErrInvalidPrelude, p.pos)
	}

	p.pos++
	p.skip()

	seen := p.check.names()

	for !p.failed && (p.kind(p.pos) == core.VariableToken || p.isDelim(p.pos, "$")) {
		if !p.parameter(&seen) {
			break
		}
	}

	seen.release()

	p.skip()

	if p.kind(p.pos) != core.CloseParenToken {
		return p.fail(core.ErrInvalidPrelude, p.pos)
	}

	p.pos++

	return !p.failed
}

func (p *parser) parameter(names *names) bool {
	index := p.pos
	if p.kind(index) != core.VariableToken {
		return p.fail(core.ErrInvalidPrelude, index)
	}

	name := normalized(p.text(index)[len("$"):])
	if !names.add(name) {
		return p.fail(core.ErrInvalidPrelude, index)
	}

	p.pos++
	p.skip()

	switch {
	case p.kind(p.pos) == core.ColonToken:
		p.pos++

		if !p.expression(stopComma, false) {
			return false
		}
	case p.isDelim(p.pos, "."):
		if p.ellipsis() {
			p.skipComma()
		}

		return false
	default:
	}

	p.skip()

	if p.kind(p.pos) != core.CommaToken {
		return false
	}

	p.pos++
	p.skip()

	return true
}

package scss

import (
	"strings"

	"github.com/cstrlcs/estilo/internal/core"
)

type stop uint8

const (
	stopNever stop = iota
	stopComma
	stopComparison
	stopForKeyword
)

const (
	minHexDigits   = 3
	maxRangeDigits = 6
)

func (p *parser) stopsAt(until stop) bool {
	index := p.next(p.pos)

	switch until {
	case stopComma:
		return p.kind(index) == core.CommaToken
	case stopComparison:
		if p.isDelim(index, "=") {
			return !p.adjacentDelim(index+1, "=")
		}

		return p.isDelim(index, "<") || p.isDelim(index, ">")
	case stopForKeyword:
		return p.keyword(index, "to") || p.keyword(index, "through")
	default:
		return false
	}
}

type progress uint8

const (
	ended progress = iota
	afterOperand
	afterComma
)

func (p *parser) expression(until stop, singleEquals bool) bool {
	if !p.descend() {
		return false
	}

	defer p.ascend()

	p.skip()

	if p.stopsAt(until) {
		return p.fail(core.ErrInvalidExpression, p.pos)
	}

	for state := p.operand(); state != ended && !p.failed; {
		p.skip()

		if p.pos >= len(p.tokens) || p.stopsAt(until) {
			break
		}

		state = p.continuation(state == afterOperand, singleEquals)
	}

	return !p.failed
}

func (p *parser) operand() progress {
	p.single()

	return afterOperand
}

func (p *parser) continuation(operand, singleEquals bool) progress {
	index := p.pos

	switch p.kind(index) {
	case core.CommaToken:
		if !operand {
			p.fail(core.ErrInvalidExpression, index)
		}

		p.pos++

		return afterComma
	case core.DelimToken:
		return p.delimContinuation(operand, singleEquals)
	case core.IdentToken:
		if p.isOperatorKeyword(index) {
			return p.operator(operand, false)
		}

		return p.operand()
	default:
		if !p.startsOperand(index) {
			return ended
		}

		return p.operand()
	}
}

func (p *parser) startsOperand(index int) bool {
	switch p.kind(index) {
	case core.OpenParenToken, core.OpenSquareToken, core.VariableToken, core.StringToken,
		core.BadStringToken, core.URLToken, core.BadURLToken, core.HashToken,
		core.InterpolationToken, core.NumberToken, core.PercentageToken, core.DimensionToken,
		core.IdentToken:
		return true
	default:
		return false
	}
}

func (p *parser) isOperatorKeyword(index int) bool {
	name := core.Unescape(p.text(index))

	return name[0] == 'a' && strings.EqualFold(name, andWord) ||
		name[0] == 'o' && strings.EqualFold(name, orWord)
}

func (p *parser) delimContinuation(operand, singleEquals bool) progress {
	index := p.pos

	switch p.text(index) {
	case "=":
		return p.equals(operand, singleEquals)
	case "!":
		return p.bang(operand)
	case "<", ">", "*", "%":
		return p.binary(operand)
	default:
		return p.signedContinuation(operand)
	}
}

func (p *parser) binary(operand bool) progress {
	operator := p.text(p.pos)
	if operator != "*" && operator != "%" && p.adjacentDelim(p.pos+1, "=") {
		p.pos++
	}

	return p.operator(operand, operator == "%")
}

func (p *parser) signedContinuation(operand bool) progress {
	index := p.pos

	switch p.text(index) {
	case "+", "/":
		return p.signOrOperator(operand)
	case "-":
		return p.minus(operand)
	case ".":
		return p.dot()
	default:
		if p.isNonASCIIDelim(index) || p.isDelim(index, "&") || p.isDelim(index, "$") ||
			p.isDelim(index, "#") {
			return p.operand()
		}

		return ended
	}
}

func (p *parser) signOrOperator(operand bool) progress {
	if !operand {
		return p.operand()
	}

	return p.operator(operand, false)
}

func (p *parser) dot() progress {
	if !p.adjacentDelim(p.pos+1, ".") {
		p.fail(core.ErrInvalidExpression, p.pos)
	}

	return ended
}

func (p *parser) equals(operand, singleEquals bool) progress {
	index := p.pos
	if p.adjacentDelim(index+1, "=") {
		p.pos++

		return p.operator(operand, false)
	}

	if !singleEquals {
		p.fail(core.ErrInvalidExpression, index)

		return ended
	}

	return p.operator(operand, false)
}

func (p *parser) bang(operand bool) progress {
	index := p.pos
	if p.adjacentDelim(index+1, "=") {
		p.pos++

		return p.operator(operand, false)
	}

	if !p.startsImportant(index) {
		return ended
	}

	return p.operand()
}

func (p *parser) startsImportant(bang int) bool {
	next := bang + 1
	if next >= len(p.tokens) {
		return false
	}

	if p.kind(next) == core.WhitespaceToken {
		return true
	}

	if p.kind(next) != core.IdentToken {
		return false
	}

	first := core.Unescape(p.text(next))[0]

	return first == 'i' || first == 'I'
}

func (p *parser) minus(operand bool) progress {
	index := p.pos

	switch {
	case p.adjacentDelim(index+1, "."):
		p.fail(core.ErrInvalidExpression, index)

		return ended
	case p.adjacentKind(index+1, core.InterpolationToken), !operand:
		return p.operand()
	default:
		return p.operator(operand, false)
	}
}

func (p *parser) operator(operand, modulo bool) progress {
	if !operand {
		p.fail(core.ErrInvalidExpression, p.pos)

		return ended
	}

	p.pos++
	p.skip()

	if modulo && !p.lookingAtExpression() {
		return afterOperand
	}

	return p.operand()
}

func (p *parser) lookingAtExpression() bool {
	index := p.next(p.pos)
	if p.startsOperand(index) {
		return true
	}

	if p.kind(index) != core.DelimToken {
		return false
	}

	switch p.text(index) {
	case ".":
		return !p.adjacentDelim(index+1, ".")
	case "!":
		return index+1 >= len(p.tokens) || p.startsImportant(index)
	case "/", "+", "-", "$", "&", "%", "#":
		return true
	default:
		return p.isNonASCIIDelim(index)
	}
}

func (p *parser) single() bool {
	p.skip()

	switch p.kind(p.pos) {
	case core.OpenParenToken:
		return p.parentheses()
	case core.OpenSquareToken:
		return p.bracketed()
	case core.HashToken:
		return p.hash()
	case core.NumberToken, core.PercentageToken, core.DimensionToken:
		return p.number()
	case core.IdentToken, core.InterpolationToken:
		if p.startsUnicodeRange(p.pos) {
			return p.unicodeRange()
		}

		return p.identifierLike()
	case core.DelimToken:
		return p.singleDelim()
	default:
		return p.literal()
	}
}

func (p *parser) literal() bool {
	index := p.pos

	switch p.kind(index) {
	case core.StringToken, core.URLToken:
		p.pos++

		return p.embedded(index)
	case core.VariableToken, core.BadStringToken, core.BadURLToken:
		p.pos++

		return true
	default:
		return p.fail(core.ErrInvalidExpression, index)
	}
}

func (p *parser) singleDelim() bool {
	index := p.pos

	switch p.text(index) {
	case "&", "%":
		p.pos++

		return true
	case "/":
		return p.unary()
	case "+", "-":
		if p.adjacentDelim(index+1, ".") {
			return p.fail(core.ErrInvalidExpression, index)
		}

		if p.text(index) == "-" && p.adjacentKind(index+1, core.InterpolationToken) {
			return p.identifierLike()
		}

		return p.unary()
	case "!":
		return p.important()
	default:
		if p.isNonASCIIDelim(index) {
			return p.identifierLike()
		}

		return p.fail(core.ErrInvalidExpression, index)
	}
}

func (p *parser) unary() bool {
	p.pos++

	return p.single()
}

func (p *parser) important() bool {
	p.pos++
	p.skip()

	if p.kind(p.pos) != core.IdentToken ||
		!strings.EqualFold(core.Unescape(p.text(p.pos)), "important") {
		return p.fail(core.ErrInvalidExpression, p.pos)
	}

	p.pos++

	return true
}

func (p *parser) parentheses() bool {
	p.pos++
	p.skip()

	if !p.lookingAtExpression() {
		return p.expect(core.CloseParenToken)
	}

	if !p.expression(stopComma, false) {
		return false
	}

	switch p.kind(p.pos) {
	case core.ColonToken:
		p.pos++

		return p.mapPairs()
	case core.CommaToken:
		p.pos++

		return p.listItems()
	default:
		return p.expect(core.CloseParenToken)
	}
}

func (p *parser) listItems() bool {
	for p.lookingAtExpression() {
		if !p.expression(stopComma, false) {
			return false
		}

		if p.kind(p.pos) != core.CommaToken {
			break
		}

		p.pos++
	}

	return p.expect(core.CloseParenToken)
}

func (p *parser) mapPairs() bool {
	if !p.expression(stopComma, false) {
		return false
	}

	for p.kind(p.pos) == core.CommaToken {
		p.pos++

		if !p.lookingAtExpression() {
			break
		}

		if !p.expression(stopComma, false) || !p.expect(core.ColonToken) ||
			!p.expression(stopComma, false) {
			return false
		}
	}

	return p.expect(core.CloseParenToken)
}

func (p *parser) bracketed() bool {
	p.pos++
	p.skip()

	if p.kind(p.pos) == core.CloseSquareToken {
		p.pos++

		return true
	}

	return p.expression(stopNever, false) && p.expect(core.CloseSquareToken)
}

func (p *parser) interpolation() bool {
	p.pos++

	return p.expression(stopNever, false) && p.expect(core.CloseCurlyToken)
}

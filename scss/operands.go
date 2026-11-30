package scss

import (
	"strings"
	"unicode/utf8"

	"github.com/cstrlcs/estilo/internal/core"
)

type identifier struct {
	plain         string
	interpolation bool
	pieces        int
}

func (p *parser) number() bool {
	index := p.pos
	text := p.text(index)

	if p.kind(index) == core.DimensionToken && p.malformedExponent(index) {
		return p.fail(core.ErrInvalidExpression, index)
	}

	p.pos++

	if (text[0] == '+' || text[0] == '-') && p.adjacentDelim(p.pos, ".") {
		return p.fail(core.ErrInvalidExpression, p.pos)
	}

	return true
}

func (p *parser) malformedExponent(index int) bool {
	text := p.text(index)
	unit := text[numberLength(text):]

	if strings.HasPrefix(unit, "e-") || strings.HasPrefix(unit, "E-") {
		return true
	}

	return (unit == "e" || unit == "E") && p.adjacent(index+1) &&
		strings.HasPrefix(p.text(index+1), "+")
}

func numberLength(text string) int {
	index := 0
	if text[0] == '+' || text[0] == '-' {
		index++
	}

	index = digitsEnd(text, index)

	if index+1 < len(text) && text[index] == '.' && isDigit(text[index+1]) {
		index = digitsEnd(text, index+1)
	}

	return exponentEnd(text, index)
}

func exponentEnd(text string, index int) int {
	if index+1 >= len(text) || text[index]|0x20 != 'e' {
		return index
	}

	exponent := index + 1
	if text[exponent] == '+' || text[exponent] == '-' {
		exponent++
	}

	if exponent >= len(text) || !isDigit(text[exponent]) {
		return index
	}

	return digitsEnd(text, exponent)
}

func digitsEnd(text string, index int) int {
	for index < len(text) && isDigit(text[index]) {
		index++
	}

	return index
}

func isDigit(char byte) bool {
	return '0' <= char && char <= '9'
}

func isHex(char byte) bool {
	return isDigit(char) || 'a' <= char|0x20 && char|0x20 <= 'f'
}

func (p *parser) hash() bool {
	index := p.pos
	name := p.text(index)[len("#"):]

	if isDigit(name[0]) && !isHexColor(name) || p.malformedHashName(index, name) {
		return p.fail(core.ErrInvalidExpression, index)
	}

	p.pos++

	if !isDigit(name[0]) {
		p.identifierRest(&identifier{pieces: 1})
	}

	return !p.failed
}

func isHexColor(name string) bool {
	digits := 0
	for digits < len(name) && isHex(name[digits]) {
		digits++
	}

	return digits >= minHexDigits && digits != 5 && digits != 7
}

func (p *parser) malformedHashName(index int, name string) bool {
	if name[0] != '-' {
		return false
	}

	if len(name) == 1 {
		return !p.adjacentKind(index+1, core.InterpolationToken)
	}

	return isDigit(name[1])
}

func (p *parser) startsUnicodeRange(index int) bool {
	text := p.text(index)

	return (text == "u" || text == "U") && p.adjacent(index+1) &&
		strings.HasPrefix(p.text(index+1), "+")
}

func (p *parser) unicodeRange() bool {
	index := p.pos
	offset := p.tokens[index+1].Start + len("+")

	end, ok := unicodeRangeEnd(p.source, offset)
	if !ok {
		return p.fail(core.ErrInvalidExpression, index)
	}

	for p.pos < len(p.tokens) && p.tokens[p.pos].Start < end {
		p.pos++
	}

	return true
}

func unicodeRangeEnd(source string, offset int) (int, bool) {
	end := hexEnd(source, offset)
	question := end

	for question < len(source) && source[question] == '?' {
		question++
	}

	digits := question - offset
	if digits == 0 || digits > maxRangeDigits {
		return question, false
	}

	if question > end {
		return question, true
	}

	if end < len(source) && source[end] == '-' {
		second := hexEnd(source, end+1)
		if second == end+1 || second-end-1 > maxRangeDigits {
			return second, false
		}

		end = second
	}

	return end, !continuesIdentifier(source, end)
}

func hexEnd(source string, offset int) int {
	for offset < len(source) && isHex(source[offset]) {
		offset++
	}

	return offset
}

func continuesIdentifier(source string, offset int) bool {
	if offset >= len(source) {
		return false
	}

	char := source[offset]

	return char == '_' || char == '-' || char == '\\' || char >= utf8.RuneSelf ||
		isDigit(char) || 'a' <= char|0x20 && char|0x20 <= 'z' ||
		strings.HasPrefix(source[offset:], "#{")
}

func (p *parser) interpolatedIdentifier() (identifier, bool) {
	p.skip()

	index := p.pos
	found := identifier{pieces: 1}

	switch {
	case p.kind(index) == core.IdentToken:
		found.plain = p.text(index)
		p.pos++
	case p.kind(index) == core.InterpolationToken:
		found.interpolation = true
		if !p.interpolation() {
			return found, false
		}
	case p.isDelim(index, "-") && p.adjacentKind(index+1, core.InterpolationToken),
		p.isNonASCIIDelim(index):
		p.pos++
	default:
		return found, p.fail(core.ErrInvalidExpression, index)
	}

	p.identifierRest(&found)

	return found, !p.failed
}

func (p *parser) identifierRest(found *identifier) {
	for !p.failed && p.adjacent(p.pos) {
		index := p.pos

		switch kind := p.kind(index); {
		case kind == core.InterpolationToken:
			found.interpolation = true
			p.interpolation()
		case kind == core.IdentToken, p.isDelim(index, "-"), p.isNonASCIIDelim(index),
			(kind == core.NumberToken || kind == core.DimensionToken) &&
				!strings.ContainsAny(p.text(index), ".+"):
			p.pos++
		default:
			return
		}

		found.plain = ""
		found.pieces++
	}
}

func (p *parser) identifierLike() bool {
	start := p.pos

	found, ok := p.interpolatedIdentifier()
	if !ok {
		return false
	}

	if found.pieces > 1 || found.plain == "" {
		return p.afterIdentifier(found, "")
	}

	return p.plainIdentifier(found, start)
}

func (p *parser) plainIdentifier(found identifier, start int) bool {
	plain := core.Unescape(found.plain)
	lower := strings.ToLower(plain)
	paren := p.adjacentKind(p.pos, core.OpenParenToken)

	switch {
	case lower == "if" && paren:
		return p.ifFunction(plain == "if")
	case plain == notWord:
		return p.single()
	case isNullHack(found.plain, plain), !paren && isLiteral(plain, lower):
		return true
	case isSpecialFunction(lower, paren):
		return p.rawArguments()
	case core.Unvendor(lower) == "progid" && p.adjacentKind(p.pos, core.ColonToken):
		return p.progid(start)
	default:
		return p.afterIdentifier(found, lower)
	}
}

func isNullHack(raw, plain string) bool {
	return plain == "\uFFFD" && strings.HasPrefix(raw, `\0`)
}

func isLiteral(plain, lower string) bool {
	return plain == "true" || plain == "false" || plain == "null" || isColorName(lower)
}

func isSpecialFunction(lower string, paren bool) bool {
	if !paren {
		return false
	}

	name := core.Unvendor(lower)
	vendored := name != lower

	switch name {
	case "type":
		return !vendored
	case "calc":
		return vendored
	case "expression", "element":
		return true
	default:
		return false
	}
}

func (p *parser) afterIdentifier(found identifier, lower string) bool {
	index := p.pos

	switch {
	case p.adjacentDelim(index, "."):
		if p.adjacentDelim(index+1, ".") {
			return true
		}

		if found.plain == "" {
			return p.fail(core.ErrInvalidExpression, index)
		}

		p.pos++

		return p.namespaced()
	case p.adjacent(index) && p.kind(index) == core.NumberToken && p.text(index)[0] == '.':
		return p.fail(core.ErrInvalidExpression, index)
	case p.adjacentKind(index, core.OpenParenToken):
		return p.arguments(lower == varWord, false)
	default:
		return true
	}
}

func (p *parser) namespaced() bool {
	index := p.pos

	switch {
	case p.adjacentKind(index, core.VariableToken):
		if isPrivate(p.text(index)[len("$"):]) {
			return p.fail(core.ErrInvalidExpression, index)
		}

		p.pos++

		return true
	case p.adjacentKind(index, core.IdentToken):
		if isPrivate(p.text(index)) || !p.adjacentKind(index+1, core.OpenParenToken) {
			return p.fail(core.ErrInvalidExpression, index)
		}

		p.pos++

		return p.arguments(false, false)
	default:
		return p.fail(core.ErrInvalidExpression, index)
	}
}

func (p *parser) progid(start int) bool {
	offset := p.tokens[p.pos].End
	for offset < len(p.source) && (isLetter(p.source[offset]) || p.source[offset] == '.') {
		offset++
	}

	for p.pos < len(p.tokens) && p.tokens[p.pos].Start < offset {
		p.pos++
	}

	if p.kind(p.pos) != core.OpenParenToken || p.tokens[p.pos].Start != offset {
		return p.fail(core.ErrInvalidExpression, start)
	}

	return p.rawArguments()
}

func isLetter(char byte) bool {
	return 'a' <= char|0x20 && char|0x20 <= 'z'
}

func (p *parser) rawArguments() bool {
	p.pos++
	p.rawValue(rawOptions{})

	return p.expect(core.CloseParenToken)
}

type rawOptions struct {
	semicolons bool
	noColons   bool
}

func (p *parser) rawValue(options rawOptions) bool {
	depth, found := 0, false

	for !p.failed && p.pos < len(p.tokens) {
		index := p.pos

		if depth == 0 && p.endsRaw(index, options) {
			break
		}

		switch p.rawToken() {
		case core.OpenParenToken, core.OpenSquareToken, core.OpenCurlyToken:
			depth++
		case core.CloseParenToken, core.CloseSquareToken, core.CloseCurlyToken:
			depth--
		default:
		}

		found = found || p.kind(index) != core.LineCommentToken
	}

	return found
}

func (p *parser) endsRaw(index int, options rawOptions) bool {
	switch p.kind(index) {
	case core.CloseParenToken, core.CloseSquareToken, core.CloseCurlyToken:
		return true
	case core.SemicolonToken:
		return !options.semicolons
	case core.ColonToken:
		return options.noColons
	default:
		return false
	}
}

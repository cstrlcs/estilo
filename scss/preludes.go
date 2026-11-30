package scss

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/cstrlcs/estilo/internal/core"
)

func (p *parser) variableName() bool {
	p.skip()

	if p.kind(p.pos) != core.VariableToken {
		return p.fail(core.ErrInvalidPrelude, p.pos)
	}

	p.pos++

	return true
}

func (p *parser) expectKeyword(word string) bool {
	if !p.scanKeyword(word) {
		return p.fail(core.ErrInvalidPrelude, p.pos)
	}

	return true
}

func (check *checker) eachRule(node *core.Node, around context) {
	p := check.preludeParser(node)

	if p.variableName() {
		for p.skip(); p.kind(p.pos) == core.CommaToken; p.skip() {
			p.pos++
			p.variableName()
		}
	}

	if p.expectKeyword("in") {
		p.expression(stopNever, false)
		p.expectEnd(core.ErrInvalidExpression)
	}

	check.finish(p)
	check.controlBlock(node, around)
}

func (check *checker) forRule(node *core.Node, around context) {
	p := check.preludeParser(node)

	if p.variableName() && p.expectKeyword("from") && p.expression(stopForKeyword, false) {
		if p.stopsAt(stopForKeyword) {
			p.skip()
			p.pos++
			p.expression(stopNever, false)
			p.expectEnd(core.ErrInvalidExpression)
		} else {
			p.fail(core.ErrInvalidPrelude, p.pos)
		}
	}

	check.finish(p)
	check.controlBlock(node, around)
}

func (p *parser) callableName() (string, bool) {
	p.skip()

	if p.kind(p.pos) == core.URLToken {
		return p.emptyURLName()
	}

	if p.kind(p.pos) != core.IdentToken {
		return "", p.fail(core.ErrInvalidPrelude, p.pos)
	}

	p.pos++

	return core.Unescape(p.text(p.pos - 1)), true
}

func (p *parser) emptyURLName() (string, bool) {
	name, arguments, _ := strings.Cut(p.text(p.pos), "(")
	if strings.TrimSpace(strings.TrimSuffix(arguments, ")")) != "" {
		return "", p.fail(core.ErrInvalidPrelude, p.pos)
	}

	p.pos++

	return core.Unescape(name), true
}

func (check *checker) mixinRule(node *core.Node, around context) {
	p := check.preludeParser(node)

	if name, ok := p.callableName(); ok {
		if strings.HasPrefix(name, "--") {
			p.fail(core.ErrInvalidPrelude, p.pos-1)
		}

		p.skip()

		if p.kind(p.pos) == core.OpenParenToken {
			p.parameters()
		}

		p.expectEnd(core.ErrInvalidPrelude)
	}

	check.finish(p)

	inner := around
	inner.mixin, inner.noDeclarations = true, false
	check.block(node.Children, inner)
}

func (check *checker) functionRule(node *core.Node, around context) {
	if check.isCSSFunction(node) {
		check.unknownRule(node, around)

		return
	}

	if node.Block == nil {
		check.report(node.Span, core.ErrMissingBlock)
	}

	p := check.preludeParser(node)
	p.skip()
	emptyParameters := p.kind(p.pos) == core.URLToken

	if name, ok := p.callableName(); ok {
		if isReservedFunction(name) {
			p.fail(core.ErrInvalidPrelude, p.pos-1)
		}

		if emptyParameters || p.parameters() {
			p.expectEnd(core.ErrInvalidPrelude)
		}
	}

	check.finish(p)

	inner := around
	inner.function, inner.properties, inner.noDeclarations = true, false, false
	check.block(node.Children, inner)
}

func isReservedFunction(name string) bool {
	switch name {
	case "expression", urlWord, andWord, orWord, notWord:
		return true
	default:
		return strings.EqualFold(name, "type") || core.Unvendor(name) == "element"
	}
}

func (check *checker) includeRule(node *core.Node, around context) {
	p := check.preludeParser(node)
	using := p.includePrelude()
	check.finish(p)

	if using && node.Block == nil && !p.failed {
		check.report(node.Span, core.ErrMissingBlock)
	}

	inner := around
	inner.contentBlock, inner.properties, inner.noDeclarations = true, false, false
	check.block(node.Children, inner)
}

func (p *parser) includePrelude() bool {
	p.skip()

	if p.kind(p.pos) == core.URLToken {
		return p.urlInclude()
	}

	if _, ok := p.callableName(); !ok {
		return false
	}

	if p.adjacentDelim(p.pos, ".") {
		p.pos++

		if !p.adjacentKind(p.pos, core.IdentToken) || isPrivate(p.text(p.pos)) {
			return p.fail(core.ErrInvalidPrelude, p.pos)
		}

		p.pos++
	}

	p.skip()

	if p.kind(p.pos) == core.OpenParenToken && !p.arguments(false, true) {
		return false
	}

	using := p.scanKeyword("using")
	if using {
		p.parameters()
	}

	p.expectEnd(core.ErrInvalidPrelude)

	return using
}

func (p *parser) urlInclude() bool {
	token := p.tokens[p.pos]
	open := token.Start + strings.IndexByte(p.source[token.Start:token.End], '(')
	tokens, _ := core.Tokenize(p.source, core.Span{Start: open, End: token.End}, &p.check.dialect)
	child := &parser{
		check:    p.check,
		source:   p.source,
		tokens:   splitOwned(tokens),
		fallback: token.Span,
	}

	if child.arguments(false, true) {
		child.expectEnd(core.ErrInvalidPrelude)
	}

	p.pos++

	if !p.adopt(child) {
		return false
	}

	using := p.scanKeyword("using")
	if using {
		p.parameters()
	}

	p.expectEnd(core.ErrInvalidPrelude)

	return using
}

func (check *checker) contentRule(node *core.Node, _ context) {
	p := check.preludeParser(node)
	p.skip()

	if p.kind(p.pos) == core.OpenParenToken {
		p.arguments(false, true)
	}

	p.expectEnd(core.ErrInvalidPrelude)
	check.finish(p)
}

func (check *checker) extendRule(node *core.Node, _ context) {
	p := check.preludeParser(node)

	for p.pos < len(p.tokens) && !p.failed && !p.isDelim(p.pos, "!") {
		p.rawToken()
	}

	if p.isDelim(p.pos, "!") {
		if !strings.EqualFold(p.flagName(p.pos), "optional") {
			p.failFlag(p.pos)
		}

		p.pos += flagTokens
	}

	p.expectEnd(core.ErrInvalidPrelude)
	check.finish(p)
}

func (check *checker) atRootRule(node *core.Node, around context) {
	p := check.preludeParser(node)
	p.skip()

	inner := around
	inner.properties = false

	switch {
	case p.kind(p.pos) == core.OpenParenToken:
		p.atRootQuery()

		inner.noDeclarations = !around.allowsDeclarations()
	case p.pos >= len(p.tokens):
		inner.noDeclarations = !around.allowsDeclarations()
	default:
		p.raw(true)

		inner.styleRule, inner.noDeclarations = true, false
	}

	check.finish(p)
	check.block(node.Children, inner)
}

func (p *parser) atRootQuery() bool {
	p.pos++

	if !p.expression(stopNever, false) {
		return false
	}

	if p.kind(p.pos) == core.ColonToken {
		p.pos++

		if !p.expression(stopNever, false) {
			return false
		}
	}

	return p.expect(core.CloseParenToken) && p.expectEnd(core.ErrInvalidPrelude)
}

func (check *checker) charsetRule(node *core.Node) {
	p := check.preludeParser(node)
	p.skip()

	if check.name(node) != "@charset" || p.kind(p.pos) != core.StringToken {
		p.fail(core.ErrInvalidPrelude, p.pos)
	}

	p.pos++

	if p.kind(p.pos) == core.WhitespaceToken {
		p.fail(core.ErrInvalidPrelude, p.pos-1)
	}

	p.expectEnd(core.ErrInvalidPrelude)
	check.finish(p)

	if node.Block != nil && !p.failed {
		check.report(node.Span, core.ErrUnexpectedBlock)
	}
}

func (check *checker) mozDocumentRule(node *core.Node, around context) {
	p := check.preludeParser(node)

	for !p.failed {
		p.skip()

		if !p.documentFunction() {
			break
		}

		p.skip()

		if p.kind(p.pos) != core.CommaToken {
			p.expectEnd(core.ErrInvalidPrelude)

			break
		}

		p.pos++
	}

	check.finish(p)
	check.block(node.Children, around)
}

func (p *parser) documentFunction() bool {
	index := p.pos

	switch {
	case p.kind(index) == core.InterpolationToken:
		return p.interpolation()
	case p.kind(index) == core.URLToken:
		name, _, _ := strings.Cut(p.text(index), "(")
		if name != urlWord && name != urlPrefixWord {
			return p.fail(core.ErrInvalidPrelude, index)
		}

		p.pos++

		return p.embedded(index)
	case p.adjacentKind(index+1, core.OpenParenToken) && slices.Contains(
		[]string{urlWord, urlPrefixWord, "domain", "regexp"}, p.text(index),
	):
		p.pos++

		return p.documentArgument(p.text(index) == "regexp")
	default:
		return p.fail(core.ErrInvalidPrelude, index)
	}
}

func (p *parser) documentArgument(regexp bool) bool {
	open := p.pos
	closer := p.matchingParen(open)

	if !regexp && closer < len(p.tokens) &&
		p.isRawURL(p.tokens[open].End, p.tokens[closer].Start) {
		p.pos++
		p.rawValue(rawOptions{})

		return p.expect(core.CloseParenToken)
	}

	p.pos++

	if !regexp {
		p.skip()
	}

	if p.kind(p.pos) != core.StringToken || p.kind(p.pos+1) != core.CloseParenToken {
		return p.fail(core.ErrInvalidPrelude, p.pos)
	}

	p.pos++
	p.embedded(p.pos - 1)
	p.pos++

	return !p.failed
}

func (p *parser) matchingParen(open int) int {
	depth := 0

	for index := open; index < len(p.tokens); index++ {
		switch p.kind(index) {
		case core.OpenParenToken, core.OpenSquareToken, core.OpenCurlyToken,
			core.InterpolationToken:
			depth++
		case core.CloseParenToken, core.CloseSquareToken, core.CloseCurlyToken:
			depth--
			if depth == 0 {
				return index
			}
		default:
		}
	}

	return len(p.tokens)
}

func (p *parser) isRawURL(start, end int) bool {
	text := strings.TrimLeft(p.source[start:end], whitespace)
	start = end - len(text)

	for index := 0; index < len(text); index++ {
		switch char := text[index]; {
		case char == '\\':
			index++
		case strings.HasPrefix(text[index:], "#{"):
			tokens, _ := p.check.interpolations.Tokens(start+index, end)
			index = tokens[len(tokens)-1].End - start - 1
		case strings.IndexByte(whitespace, char) >= 0:
			return strings.TrimLeft(text[index:], whitespace) == ""
		case !isURLByte(char):
			return false
		default:
		}
	}

	return true
}

func isURLByte(char byte) bool {
	return char == '!' || char == '%' || char == '&' || char == '#' ||
		'*' <= char && char <= '~' || char >= utf8.RuneSelf
}

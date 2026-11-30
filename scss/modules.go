package scss

import (
	"net/url"
	"strings"

	"github.com/cstrlcs/estilo/internal/core"
)

const minPlainImportLength = 5

func (check *checker) useRule(node *core.Node, _ context) {
	p := check.preludeParser(node)

	if location, ok := p.location(); ok {
		switch {
		case p.scanKeyword("as"):
			p.skip()

			if p.kind(p.pos) != core.IdentToken && !p.isDelim(p.pos, "*") {
				p.fail(core.ErrInvalidPrelude, p.pos)
			}

			p.pos++
		case !isIdentifier(defaultNamespace(location)):
			p.fail(core.ErrInvalidPrelude, p.pos-1)
		default:
		}

		p.configuration(false)
		p.expectEnd(core.ErrInvalidPrelude)
	}

	check.finish(p)
}

func (check *checker) forwardRule(node *core.Node, _ context) {
	p := check.preludeParser(node)

	if _, ok := p.location(); ok {
		if p.scanKeyword("as") {
			p.skip()

			if p.kind(p.pos) != core.IdentToken || !p.adjacentDelim(p.pos+1, "*") {
				p.fail(core.ErrInvalidPrelude, p.pos)
			}

			p.pos += prefixTokens
		}

		if p.scanKeyword("show") || p.scanKeyword("hide") {
			p.members()
		}

		p.configuration(true)
		p.expectEnd(core.ErrInvalidPrelude)
	}

	check.finish(p)
}

func (p *parser) location() (string, bool) {
	p.skip()

	if p.kind(p.pos) != core.StringToken {
		return "", p.fail(core.ErrInvalidPrelude, p.pos)
	}

	location := stringValue(p.text(p.pos))
	if !isValidURL(location) {
		return "", p.fail(core.ErrInvalidPrelude, p.pos)
	}

	p.pos++

	return location, true
}

func stringValue(text string) string {
	body := text[1:]
	if body != "" && body[len(body)-1] == text[0] {
		body = body[:len(body)-1]
	}

	return core.Unescape(body)
}

func defaultNamespace(location string) string {
	path := urlPath(location)
	if path == "" {
		return ""
	}

	basename := path[strings.LastIndexByte(path, '/')+1:]
	basename = strings.TrimPrefix(basename, "_")

	if dot := strings.IndexByte(basename, '.'); dot >= 0 {
		basename = basename[:dot]
	}

	return basename
}

func urlPath(location string) string {
	parsed, err := url.Parse(location)
	if err != nil {
		return rawPath(location)
	}

	if parsed.Opaque == "" {
		return parsed.Path
	}

	opaque, err := url.PathUnescape(parsed.Opaque)
	if err != nil {
		return parsed.Opaque
	}

	return opaque
}

func rawPath(location string) string {
	if colon := strings.IndexByte(location, ':'); colon > 0 && isScheme(location[:colon]) {
		location = location[colon+1:]
	}

	if end := strings.IndexAny(location, "?#"); end >= 0 {
		location = location[:end]
	}

	return location
}

func isScheme(text string) bool {
	if !isLetter(text[0]) {
		return false
	}

	for index := range len(text) {
		char := text[index]
		if !isLetter(char) && !isDigit(char) && char != '+' && char != '-' && char != '.' {
			return false
		}
	}

	return true
}

func isIdentifier(text string) bool {
	tokens, errors := core.Tokenize(text, core.Span{End: len(text)}, nil)

	return len(errors) == 0 && len(tokens) == 1 && tokens[0].Kind == core.IdentToken
}

func (p *parser) members() bool {
	for !p.failed {
		p.skip()

		if p.kind(p.pos) != core.IdentToken && p.kind(p.pos) != core.VariableToken {
			return p.fail(core.ErrInvalidPrelude, p.pos)
		}

		p.pos++
		p.skip()

		if p.kind(p.pos) != core.CommaToken {
			break
		}

		p.pos++
	}

	return !p.failed
}

func (p *parser) configuration(guarded bool) {
	if !p.scanKeyword("with") {
		return
	}

	p.skip()

	if p.kind(p.pos) != core.OpenParenToken {
		p.fail(core.ErrInvalidPrelude, p.pos)

		return
	}

	p.pos++

	seen := p.check.names()

	more := true
	for more && !p.failed {
		more = p.configured(&seen, guarded)
	}

	seen.release()
	p.expect(core.CloseParenToken)
}

func (p *parser) configured(names *names, guarded bool) bool {
	start := p.next(p.pos)
	if !p.variableName() {
		return false
	}

	name := normalized(p.text(start)[len("$"):])
	if !p.expect(core.ColonToken) || !p.expression(stopComma, false) {
		return false
	}

	if guarded && p.isDelim(p.pos, "!") {
		if p.flagName(p.pos) != defaultFlag {
			return p.failFlag(p.pos)
		}

		p.pos += flagTokens
	}

	if !names.add(name) {
		return p.fail(core.ErrInvalidPrelude, start)
	}

	p.skip()

	if p.kind(p.pos) != core.CommaToken {
		return false
	}

	p.pos++

	return p.lookingAtExpression()
}

func (check *checker) importRule(node *core.Node, around context) {
	p := check.preludeParser(node)

	for !p.failed {
		dynamic := p.importArgument()
		if dynamic && (around.control || around.mixin) {
			p.fail(core.ErrMisplacedAtRule, 0)
			p.err.Span = node.Span
		}

		p.skip()

		if p.kind(p.pos) != core.CommaToken {
			break
		}

		p.pos++
	}

	p.expectEnd(core.ErrInvalidPrelude)
	check.finish(p)
}

func (p *parser) importArgument() bool {
	p.skip()

	index := p.pos

	switch {
	case p.kind(index) == core.URLToken:
		p.pos++
		p.embedded(index)
	case p.keyword(index, urlWord) && p.adjacentKind(index+1, core.OpenParenToken):
		p.pos++
		p.arguments(false, false)
	case p.kind(index) == core.StringToken:
		p.pos++
		p.skip()

		location := stringValue(p.text(index))
		dynamic := !p.importModifiers() && !isPlainImport(location)

		if dynamic && !isValidImportURL(location) {
			p.fail(core.ErrInvalidPrelude, index)
		}

		return dynamic
	default:
		p.fail(core.ErrInvalidPrelude, index)
	}

	p.skip()
	p.importModifiers()

	return false
}

func isPlainImport(location string) bool {
	return len(location) >= minPlainImportLength && (strings.HasSuffix(location, ".css") ||
		strings.HasPrefix(location, "//") || strings.HasPrefix(location, "http://") ||
		strings.HasPrefix(location, "https://"))
}

func isValidImportURL(location string) bool {
	switch {
	case strings.HasPrefix(location, `\\`):
		return isValidUNCHost(location)
	case strings.HasPrefix(location, `\`), len(location) >= len(`C:\`) && isLetter(location[0]) &&
		location[1] == ':' && (location[2] == '/' || location[2] == '\\'):
		return true
	default:
		return isValidURL(location)
	}
}

func (p *parser) importModifiers() bool {
	p.skip()

	if !p.startsInterpolatedIdentifier(p.pos) && p.kind(p.pos) != core.OpenParenToken {
		return false
	}

	for !p.failed {
		p.skip()

		switch {
		case p.startsInterpolatedIdentifier(p.pos):
			if p.importModifier() {
				return true
			}
		case p.kind(p.pos) == core.OpenParenToken:
			p.mediaQueryList()

			return true
		default:
			return true
		}
	}

	return true
}

func (p *parser) importModifier() bool {
	found, ok := p.interpolatedIdentifier()
	if !ok {
		return true
	}

	name := strings.ToLower(found.plain)

	if name != andWord && p.adjacentKind(p.pos, core.OpenParenToken) {
		p.pos++

		if name == "supports" {
			p.importSupports()
		} else {
			p.rawValue(rawOptions{semicolons: true})
		}

		p.expect(core.CloseParenToken)

		return false
	}

	p.skip()

	if p.kind(p.pos) != core.CommaToken {
		return false
	}

	p.pos++
	p.mediaQueryList()

	return true
}

func (p *parser) startsInterpolatedIdentifier(index int) bool {
	switch p.kind(index) {
	case core.IdentToken, core.InterpolationToken:
		return true
	case core.DelimToken:
		return p.isDelim(index, "-") && p.adjacentKind(index+1, core.InterpolationToken) ||
			p.isNonASCIIDelim(index)
	default:
		return false
	}
}

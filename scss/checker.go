package scss

import (
	"cmp"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/cstrlcs/estilo/internal/core"
)

const (
	scratchTokens = 64
	scratchNames  = 16
)

type checker struct {
	sheet      *core.Sheet
	errors     []core.Error
	lowestEnds []int
	scratch    []core.Token
	seen       []string
	indexed    map[scopedName]struct{}
	region     parser
	dialect    core.Dialect

	interpolations core.Interpolations
	atRules        func(name string) core.AtRule
	ifCalls        map[ifCall]state
	legacyIfs      int
	depth          int

	tokenBuffer [scratchTokens]core.Token
	nameBuffer  [scratchNames]string
}

type names struct {
	check *checker
	base  int
}

type scopedName struct {
	base int
	name string
}

func (check *checker) names() names {
	return names{check: check, base: len(check.seen)}
}

func (set *names) add(name string) bool {
	check := set.check
	added := check.seen[set.base:]

	if len(added) < scratchNames {
		if slices.Contains(added, name) {
			return false
		}

		check.seen = append(check.seen, name)

		return true
	}

	if check.indexed == nil {
		check.indexed = make(map[scopedName]struct{})
	}

	if len(added) == scratchNames {
		for _, seen := range added {
			check.indexed[scopedName{base: set.base, name: seen}] = struct{}{}
		}
	}

	key := scopedName{base: set.base, name: name}
	if _, found := check.indexed[key]; found {
		return false
	}

	check.indexed[key] = struct{}{}
	check.seen = append(check.seen, name)

	return true
}

func (set *names) empty() bool {
	return len(set.check.seen) == set.base
}

func (set *names) release() {
	added := set.check.seen[set.base:]
	if len(added) >= scratchNames {
		for _, name := range added {
			delete(set.check.indexed, scopedName{base: set.base, name: name})
		}
	}

	set.check.seen = set.check.seen[:set.base]
}

func (check *checker) report(span core.Span, code core.ErrorCode) {
	check.errors = append(check.errors, core.Error{Span: span, Code: code})
}

func (check *checker) finish(p *parser) {
	if !p.failed {
		return
	}

	within := p.err.Span
	if p.atEnd {
		within = p.fallback
	}

	if check.reportedWithin(within) {
		return
	}

	check.errors = append(check.errors, p.err)
}

func (check *checker) reportedWithin(within core.Span) bool {
	errors := check.sheet.Errors
	if check.lowestEnds == nil {
		check.lowestEnds = make([]int, len(errors)+1)
		check.lowestEnds[len(errors)] = math.MaxInt

		for index := len(errors) - 1; index >= 0; index-- {
			check.lowestEnds[index] = min(errors[index].End, check.lowestEnds[index+1])
		}
	}

	first, _ := slices.BinarySearchFunc(
		errors,
		within.Start,
		func(found core.Error, start int) int {
			return cmp.Compare(found.Start, start)
		},
	)

	return check.lowestEnds[first] <= within.End
}

func (check *checker) index(offset int) int {
	tokens := check.sheet.Tokens

	return sort.Search(len(tokens), func(index int) bool { return tokens[index].Start >= offset })
}

func (check *checker) parser(tokens tokenRange, fallback core.Span) *parser {
	check.scratch = split(
		check.scratch[:0],
		check.sheet.Tokens[tokens.from:max(tokens.from, tokens.to)],
	)
	clear(check.ifCalls)
	check.region = parser{
		check:    check,
		source:   check.sheet.Source,
		tokens:   check.scratch,
		fallback: fallback,
	}

	return &check.region
}

func split(dst, tokens []core.Token) []core.Token {
	for _, token := range tokens {
		if token.Kind != core.FunctionToken {
			dst = append(dst, token)

			continue
		}

		paren := token.End - len("(")
		dst = append(dst,
			core.Token{Span: core.Span{Start: token.Start, End: paren}, Kind: core.IdentToken},
			core.Token{Span: core.Span{Start: paren, End: token.End}, Kind: core.OpenParenToken},
		)
	}

	return dst
}

func (check *checker) name(node *core.Node) string {
	return check.sheet.Source[node.Name.Start:node.Name.End]
}

func (check *checker) ruleName(node *core.Node) string {
	name := check.name(node)
	if strings.Contains(name, "#{") || strings.IndexByte(name, '\\') < 0 {
		return name
	}

	return "@" + core.Unescape(name[len("@"):])
}

type tokenRange struct {
	from int
	to   int
}

func (check *checker) prelude(node *core.Node) tokenRange {
	from := check.index(node.Name.End)
	if node.Block != nil {
		return tokenRange{from: from, to: check.index(node.Block.Start - len("{"))}
	}

	return tokenRange{from: from, to: check.statementEnd(node)}
}

func (check *checker) statementEnd(node *core.Node) int {
	end := check.index(node.End)
	if end > 0 && check.sheet.Tokens[end-1].Kind == core.SemicolonToken &&
		check.sheet.Tokens[end-1].End == node.End {
		end--
	}

	return end
}

func (check *checker) value(node *core.Node) tokenRange {
	from := check.index(node.Name.End)
	for from < len(check.sheet.Tokens) && check.sheet.Tokens[from].Kind != core.ColonToken {
		from++
	}

	from++

	if node.Block != nil {
		return tokenRange{from: from, to: check.index(node.Block.Start - len("{"))}
	}

	return tokenRange{from: from, to: max(from, check.statementEnd(node))}
}

func (p *parser) embedded(index int) bool {
	token := p.tokens[index]
	text := p.source[token.Start:token.End]

	for offset := 0; offset < len(text); offset++ {
		if text[offset] == '\\' {
			offset++

			continue
		}

		if !strings.HasPrefix(text[offset:], "#{") {
			continue
		}

		end, ok := p.embeddedInterpolation(index, token.Start+offset)
		if !ok {
			return false
		}

		offset = end - token.Start - 1
	}

	return true
}

func (p *parser) embeddedInterpolation(index, start int) (int, bool) {
	end := p.contentEnd(index)

	tokens, closed := p.check.interpolations.Tokens(start, end)
	if !closed {
		return end, p.kind(index) != core.CommentToken || p.fail(core.ErrInvalidExpression, index)
	}

	closer := tokens[len(tokens)-1]
	child := &parser{
		check:    p.check,
		source:   p.source,
		tokens:   splitOwned(tokens),
		fallback: core.Span{Start: start, End: closer.End},
	}

	child.interpolation()

	return closer.End, p.adopt(child)
}

func (p *parser) contentEnd(index int) int {
	token := p.tokens[index]
	text := p.source[token.Start:token.End]

	switch {
	case token.Kind == core.CommentToken && strings.HasSuffix(text, "*/"):
		return token.End - len("*/")
	case token.Kind == core.StringToken && len(text) > 1 && text[len(text)-1] == text[0],
		token.Kind == core.URLToken:
		return token.End - len(")")
	default:
		return token.End
	}
}

func splitOwned(tokens []core.Token) []core.Token {
	if !slices.ContainsFunc(tokens, func(token core.Token) bool {
		return token.Kind == core.FunctionToken
	}) {
		return tokens
	}

	return split(nil, tokens)
}

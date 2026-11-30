package scss

import (
	"strings"

	"github.com/cstrlcs/estilo/internal/core"
)

type context struct {
	root           bool
	styleRule      bool
	mixin          bool
	contentBlock   bool
	control        bool
	unknown        bool
	function       bool
	properties     bool
	noDeclarations bool
	raw            []string
}

func grammar(
	sheet *core.Sheet, dialect core.Dialect, atRules func(name string) core.AtRule,
) []core.Error {
	check := &checker{sheet: sheet, dialect: dialect, atRules: atRules}
	check.interpolations = core.NewInterpolations(sheet.Source, &check.dialect)
	check.scratch, check.seen = check.tokenBuffer[:0], check.nameBuffer[:0]
	check.statements(sheet.Nodes, context{root: true})

	return check.errors
}

func (around context) allowsDeclarations() bool {
	return around.styleRule || around.unknown || around.mixin || around.contentBlock
}

func (check *checker) statements(nodes []core.Node, around context) {
	unterminated := false

	for index := range nodes {
		node := &nodes[index]

		switch node.Kind {
		case core.AtRuleNode:
			check.atRule(nodes, index, around)
		case core.RuleNode:
			check.rule(node, around)
		case core.DeclarationNode:
			check.declaration(node, around)
		default:
			if !unterminated {
				check.comment(node)
			}

			continue
		}

		unterminated = node.Block == nil && check.statementEnd(node) == check.index(node.End)
	}
}

func (check *checker) comment(node *core.Node) {
	text := check.sheet.Source[node.Start:node.End]
	if !strings.HasPrefix(text, "/*") || !strings.Contains(text, "#{") {
		return
	}

	index := check.index(node.Start)
	p := check.parser(tokenRange{from: index, to: index + 1}, node.Span)
	p.embedded(0)
	check.finish(p)
}

func (check *checker) rule(node *core.Node, around context) {
	if around.function {
		check.report(node.Span, core.ErrMisplacedRule)

		return
	}

	selector := tokenRange{
		from: check.index(node.Start),
		to:   check.index(node.Block.Start - len("{")),
	}
	p := check.parser(selector, node.Span)
	p.raw(true)
	check.finish(p)

	inner := around
	inner.styleRule, inner.properties, inner.noDeclarations = true, false, false
	check.block(node.Children, inner)
}

func (p *parser) raw(selector bool) {
	for p.pos < len(p.tokens) && !p.failed {
		if selector && (p.isDelim(p.pos, "!") || p.kind(p.pos) == core.SemicolonToken) {
			p.fail(core.ErrInvalidRule, p.pos)

			return
		}

		p.rawToken()
	}
}

func (p *parser) rawToken() core.TokenKind {
	index := p.pos
	kind := p.kind(index)

	switch kind {
	case core.InterpolationToken:
		p.interpolation()
	case core.StringToken, core.URLToken:
		p.pos++
		p.embedded(index)
	default:
		p.pos++
	}

	return kind
}

func (check *checker) declaration(node *core.Node, around context) {
	name := check.name(node)
	variable := strings.HasPrefix(name, "$") || strings.Contains(name, ".$")

	switch {
	case variable:
		check.variable(node, name)
	case around.function, around.noDeclarations,
		around.properties && strings.HasPrefix(name, "--"):
		check.report(node.Span, core.ErrMisplacedDeclaration)
	default:
		check.property(node, around)
	}
}

func (check *checker) variable(node *core.Node, name string) {
	_, variable, namespaced := strings.Cut(name, ".$")
	p := check.parser(check.value(node), node.Span)

	if namespaced && isPrivate(variable) {
		p.fail(core.ErrInvalidExpression, 0)
		p.err.Span = node.Name
	}

	if p.expression(stopNever, false) {
		p.flags(namespaced)
	}

	check.finish(p)
}

func (p *parser) flags(namespaced bool) {
	for !p.failed {
		p.skip()

		if p.pos >= len(p.tokens) {
			return
		}

		bang := p.pos
		name := p.flagName(bang)

		if !p.isDelim(bang, "!") || name == "" {
			p.fail(core.ErrInvalidExpression, bang)

			return
		}

		switch name {
		case defaultFlag:
		case "global":
			if namespaced {
				p.failFlag(bang)
			}
		default:
			p.failFlag(bang)
		}

		p.pos = bang + flagTokens
	}
}

func (p *parser) flagName(bang int) string {
	if !p.adjacentKind(bang+1, core.IdentToken) {
		return ""
	}

	return core.Unescape(p.text(bang + 1))
}

func (check *checker) property(node *core.Node, around context) {
	name := check.name(node)
	value := check.value(node)

	p := check.parser(tokenRange{from: check.index(node.Name.Start), to: value.from}, node.Span)
	p.raw(false)
	check.finish(p)

	if p.failed {
		return
	}

	p = check.parser(value, node.Span)

	switch {
	case strings.HasPrefix(name, "--"),
		core.NamesInclude(around.raw, name):
		p.raw(false)
	case node.Block != nil && p.exhausted():
	default:
		p.expression(stopNever, false)
		p.expectEnd(core.ErrInvalidExpression)
	}

	check.finish(p)

	if node.Block != nil {
		inner := around
		inner.properties, inner.noDeclarations = true, false
		check.block(node.Children, inner)
	}
}

func (check *checker) block(nodes []core.Node, around context) {
	around.root = false
	check.statements(nodes, around)
}

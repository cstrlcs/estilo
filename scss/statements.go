package scss

import (
	"slices"
	"strings"

	"github.com/cstrlcs/estilo/internal/core"
)

func (check *checker) atRule(nodes []core.Node, index int, around context) {
	node := &nodes[index]
	name := check.ruleName(node)

	if strings.Contains(name, "#{") {
		check.atRuleName(node)
	}

	if (name == elseName || name == elseIfName) && check.continuesIf(nodes, index) {
		check.elseRule(node, name, around)

		return
	}

	if !check.allowed(node, name, around) {
		check.report(node.Span, core.ErrMisplacedAtRule)

		return
	}

	if around.root && strings.HasPrefix(check.name(node), "@charset") {
		check.charsetRule(node)

		return
	}

	ruleFor(name)(check, node, around)
}

func (check *checker) allowed(node *core.Node, name string, around context) bool {
	switch {
	case around.function:
		return among(name,
			"@debug", "@each", "@error", "@for", ifName, "@return", "@warn", "@while")
	case around.properties && !among(name,
		"@content", "@debug", "@each", "@error", "@for", ifName, "@include", "@warn", "@while"):
		return false
	default:
		return check.allowedHere(node, name, around)
	}
}

func (check *checker) allowedHere(node *core.Node, name string, around context) bool {
	switch name {
	case elseName, "@return":
		return false
	case "@content":
		return around.mixin
	case "@extend":
		return around.styleRule || around.mixin || around.contentBlock
	case "@mixin":
		return around.declaresCallables()
	case "@function":
		return around.declaresCallables() || check.isCSSFunction(node)
	default:
		return true
	}
}

func (around context) declaresCallables() bool {
	return !around.mixin && !around.contentBlock && !around.control
}

func among(name string, names ...string) bool {
	return slices.Contains(names, name)
}

func (check *checker) isCSSFunction(node *core.Node) bool {
	return len(node.Prelude) > 0 &&
		strings.HasPrefix(check.sheet.Source[node.Prelude[0].Start:], "--")
}

func (check *checker) continuesIf(nodes []core.Node, index int) bool {
	previous := index - 1
	for previous >= 0 && nodes[previous].Kind == core.CommentNode {
		previous--
	}

	if previous < 0 || !check.opensElse(&nodes[previous]) {
		return false
	}

	between := check.sheet.Tokens[check.index(nodes[previous].End):check.index(nodes[index].Start)]

	return !slices.ContainsFunc(between, func(token core.Token) bool {
		return !core.IsTrivia(token.Kind)
	})
}

func (check *checker) opensElse(node *core.Node) bool {
	if node.Kind != core.AtRuleNode {
		return false
	}

	switch check.ruleName(node) {
	case ifName, elseIfName:
		return true
	case elseName:
		return check.elseIf(node)
	default:
		return false
	}
}

func (check *checker) elseIf(node *core.Node) bool {
	if check.ruleName(node) == elseIfName {
		return true
	}

	if len(node.Prelude) == 0 {
		return false
	}

	first := node.Prelude[0]
	word := check.sheet.Source[first.Start:first.End]

	if first.Kind == core.FunctionToken {
		word = strings.TrimSuffix(word, "(")
	} else if first.Kind != core.IdentToken {
		return false
	}

	return strings.EqualFold(core.Unescape(word), "if")
}

func (check *checker) elseRule(node *core.Node, name string, around context) {
	if node.Block == nil && name == elseIfName {
		check.report(node.Span, core.ErrMissingBlock)
	}

	p := check.preludeParser(node)

	if name == elseIfName || p.scanKeyword("if") {
		p.expression(stopNever, false)
	}

	p.expectEnd(core.ErrInvalidPrelude)
	check.finish(p)
	check.controlBlock(node, around)
}

func (check *checker) controlBlock(node *core.Node, around context) {
	inner := around
	inner.control = true
	check.block(node.Children, inner)
}

type ruleChecker func(check *checker, node *core.Node, around context)

//nolint:cyclop // a lookup table: one case per kind of at-rule, no logic
func ruleFor(name string) ruleChecker {
	switch name {
	case "@if", "@while", "@return", "@debug", "@warn", "@error":
		return (*checker).expressionRule
	case "@each":
		return (*checker).eachRule
	case "@for":
		return (*checker).forRule
	case "@mixin":
		return (*checker).mixinRule
	case "@function":
		return (*checker).functionRule
	case "@include":
		return (*checker).includeRule
	case "@content":
		return (*checker).contentRule
	case "@extend":
		return (*checker).extendRule
	case "@at-root":
		return (*checker).atRootRule
	case "@use":
		return (*checker).useRule
	case "@forward":
		return (*checker).forwardRule
	case "@import":
		return (*checker).importRule
	case "@media":
		return (*checker).mediaRule
	case "@supports":
		return (*checker).supportsRule
	case "@-moz-document":
		return (*checker).mozDocumentRule
	default:
		return (*checker).unknownRule
	}
}

func (check *checker) preludeParser(node *core.Node) *parser {
	return check.parser(check.prelude(node), node.Span)
}

func (check *checker) expressionRule(node *core.Node, around context) {
	p := check.preludeParser(node)
	p.expression(stopNever, false)
	p.expectEnd(core.ErrInvalidExpression)
	check.finish(p)

	if name := check.ruleName(node); name == ifName || name == "@while" {
		check.controlBlock(node, around)
	}
}

func (check *checker) unknownRule(node *core.Node, around context) {
	p := check.preludeParser(node)
	p.skip()

	if p.isDelim(p.pos, "!") {
		p.fail(core.ErrInvalidPrelude, p.pos)
	}

	p.raw(false)
	check.finish(p)

	inner := around
	inner.unknown, inner.noDeclarations = true, false

	if raw := check.atRules(check.name(node)[len("@"):]).RawDeclarations; raw != nil {
		inner.raw = raw
	}

	check.block(node.Children, inner)
}

func (check *checker) atRuleName(node *core.Node) {
	from := check.index(node.Name.Start)
	p := check.parser(tokenRange{from: from, to: check.index(node.Name.End)}, node.Span)
	p.raw(false)
	check.finish(p)
}

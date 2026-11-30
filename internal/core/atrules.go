package core

import (
	"math"
	"strings"
)

const noBar = Order(math.MaxInt)

type atRuleCheck struct {
	sheet     *Sheet
	atRules   func(name string) AtRule
	variables bool
}

type scope struct {
	parent       string
	ruleContents Contents
	declarations bool
	rules        bool
	atRules      bool
	topLevel     bool
	inStyleRule  bool
}

func checkAtRules(sheet *Sheet, dialect *Dialect) {
	if dialect.AtRules == nil || len(sheet.Nodes) == 0 {
		return
	}

	check := &atRuleCheck{sheet: sheet, atRules: dialect.AtRules, variables: dialect.Variables}
	topLevel := scope{
		declarations: dialect.TopLevelDeclarations,
		rules:        true,
		atRules:      true,
		topLevel:     true,
	}
	bar := noBar

	for index := range sheet.Nodes {
		node := &sheet.Nodes[index]

		order := check.node(node, topLevel)
		if order == Unordered {
			continue
		}

		if order >= Leading && bar < order {
			check.report(node, ErrMisplacedAtRule)
		}

		if order == Interleaved {
			if bar != noBar {
				bar = min(bar, Ordinary)
			}

			continue
		}

		bar = min(bar, order)
	}
}

func (check *atRuleCheck) nodes(nodes []Node, around scope) {
	for index := range nodes {
		check.node(&nodes[index], around)
	}
}

func (check *atRuleCheck) node(node *Node, around scope) Order {
	switch node.Kind {
	case AtRuleNode:
		return check.atRule(node, around)
	case RuleNode:
		if !around.rules {
			check.report(node, ErrMisplacedRule)
		}

		check.nodes(node.Children, around.ruleBlock())

		return Ordinary
	case DeclarationNode:
		if !around.declarations && !check.isVariable(node) {
			check.report(node, ErrMisplacedDeclaration)
		}

		return Unordered
	default:
		return Unordered
	}
}

func (check *atRuleCheck) atRule(node *Node, around scope) Order {
	name := check.sheet.Source[node.Name.Start+len("@") : node.Name.End]
	rule := check.atRules(name)

	misplaced := check.misplaced(node, &rule, around)
	if misplaced {
		check.report(node, ErrMisplacedAtRule)
	}

	blockError := blockError(node, &rule)
	if blockError != "" {
		check.report(node, blockError)
	}

	check.nodes(node.Children, around.atRuleBlock(name, &rule))

	if misplaced || blockError != "" {
		return Unordered
	}

	if node.Block == nil && rule.StatementOrder != Unordered {
		return rule.StatementOrder
	}

	return rule.Order
}

func (check *atRuleCheck) isVariable(node *Node) bool {
	name := check.sheet.Source[node.Name.Start:node.Name.End]

	return check.variables && (strings.HasPrefix(name, "$") || strings.Contains(name, ".$"))
}

func blockError(node *Node, rule *AtRule) ErrorCode {
	if rule.Block == Required && node.Block == nil {
		return ErrMissingBlock
	}

	if rule.Block == Forbidden && node.Block != nil {
		return ErrUnexpectedBlock
	}

	return ""
}

func (check *atRuleCheck) misplaced(node *Node, rule *AtRule, around scope) bool {
	if !around.admits(rule) {
		return true
	}

	switch rule.Placement {
	case OutsideStyleRules:
		return around.inStyleRule
	case TopLevel:
		return !around.topLevel
	case First:
		return node.Start != check.sheet.Tokens[0].Start
	default:
		return false
	}
}

func (around scope) admits(rule *AtRule) bool {
	if rule.Within != nil {
		return NamesInclude(rule.Within, around.parent)
	}

	return around.atRules || rule.InDeclarations && around.declarations
}

func (around scope) atRuleBlock(name string, rule *AtRule) scope {
	inner := scope{parent: name, inStyleRule: around.inStyleRule}

	switch rule.Contents {
	case Inherited:
		inner.declarations, inner.rules, inner.atRules = around.declarations, around.rules,
			around.atRules
		inner.ruleContents = around.ruleContents

		return inner
	case Declarations:
		inner.declarations = true
	case Rules:
		inner.rules = true
	default:
		inner.declarations, inner.rules, inner.atRules = true, true, true
	}

	inner.ruleContents = rule.RuleContents

	return inner
}

func (around scope) ruleBlock() scope {
	inner := scope{inStyleRule: true}

	switch around.ruleContents {
	case Declarations:
		inner.declarations = true
	case Rules:
		inner.rules = true
	default:
		inner.declarations, inner.rules, inner.atRules = true, true, true
	}

	return inner
}

func (check *atRuleCheck) report(node *Node, code ErrorCode) {
	check.sheet.Errors = append(check.sheet.Errors, Error{Span: node.Span, Code: code})
}

// Package tailwind is the dialect of Tailwind CSS 4.3.5.
package tailwind

import (
	"bytes"
	"strings"
	"unicode"

	"github.com/cstrlcs/estilo/internal/core"
)

const (
	customPrefix  = "--"
	keyframesName = "@keyframes"
	space         = ' '
	tab           = '\t'
	lineFeed      = '\n'

	nextLine = '\u0085'
)

// Dialect returns a new Tailwind CSS dialect.
func Dialect() *core.Dialect {
	return core.WithGrammar(
		core.Dialect{
			TopLevelDeclarations: true,
			TopLevelSemicolons:   true,
			WildcardProperties:   true,
			AtRules:              atRules,
		},
		grammar,
	)
}

func atRules(name string) core.AtRule {
	switch name {
	case "import", "reference":
		return core.AtRule{}
	case "utility":
		return core.AtRule{Block: core.Required, Placement: core.TopLevel}
	case "custom-variant", "source", "config":
		return core.AtRule{Placement: core.TopLevel}
	case "plugin":
		return core.AtRule{Contents: core.Declarations, Placement: core.TopLevel}
	case "apply":
		return core.AtRule{InDeclarations: true}
	case "keyframes":
		keyframes := core.CSSAtRules(name)
		keyframes.Placement = core.Anywhere

		return keyframes
	default:
		return core.CSSAtRules(name)
	}
}

type checker struct {
	sheet  *core.Sheet
	errors []core.Error
}

type context struct {
	parent      string
	topLevel    bool
	inStyleRule bool
	inKeyframes bool
}

func grammar(sheet *core.Sheet) []core.Error {
	check := &checker{sheet: sheet}
	check.nodes(sheet.Nodes, context{topLevel: true})

	return check.errors
}

func (check *checker) nodes(nodes []core.Node, around context) {
	for index := range nodes {
		check.node(&nodes[index], around)
	}
}

func (check *checker) node(node *core.Node, around context) {
	switch node.Kind {
	case core.RuleNode:
		check.nodes(node.Children, context{inStyleRule: true, inKeyframes: around.inKeyframes})
	case core.AtRuleNode:
		check.atRule(node, around)
	default:
	}
}

func (check *checker) atRule(node *core.Node, around context) {
	name := check.name(node)

	if around.topLevel && check.isCustomVariant(node, name) {
		check.customVariant(node)

		return
	}

	switch name {
	case "@utility":
		check.utility(node, around)
	case "@theme":
		check.theme(node)
	case "@source", "@config":
		check.sourceOrConfig(node)
	case "@apply":
		check.apply(node, around)
	case keyframesName:
		check.keyframes(node, around)
	default:
	}

	check.nodes(node.Children, context{
		parent:      name,
		inStyleRule: around.inStyleRule,
		inKeyframes: around.inKeyframes || name == keyframesName,
	})
}

func (check *checker) isCustomVariant(node *core.Node, name string) bool {
	switch name {
	case "@custom-variant":
		return true
	case "@variant":
		return !hasContents(node) || check.holdsSlot(node.Children)
	default:
		return false
	}
}

func (check *checker) customVariant(node *core.Node) {
	body, selector := hasContents(node), check.hasSelector(node)

	if body && selector {
		check.report(node, core.ErrUnexpectedBlock)
	}

	if !body && !selector {
		check.report(node, core.ErrMissingBlock)
	}
}

func (check *checker) holdsSlot(nodes []core.Node) bool {
	for index := range nodes {
		node := &nodes[index]
		if node.Kind == core.AtRuleNode && check.name(node) == "@slot" {
			return true
		}

		if check.holdsSlot(node.Children) {
			return true
		}
	}

	return false
}

func (check *checker) theme(node *core.Node) {
	for index := range node.Children {
		child := &node.Children[index]

		switch child.Kind {
		case core.DeclarationNode:
			if !strings.HasPrefix(check.name(child), customPrefix) {
				check.report(child, core.ErrMisplacedDeclaration)
			}
		case core.RuleNode:
			check.report(child, core.ErrMisplacedRule)
		case core.AtRuleNode:
			if check.name(child) != keyframesName {
				check.report(child, core.ErrMisplacedAtRule)
			}
		default:
		}
	}
}

func (check *checker) sourceOrConfig(node *core.Node) {
	if hasContents(node) {
		check.report(node, core.ErrUnexpectedBlock)
	}
}

func (check *checker) utility(node *core.Node, around context) {
	if around.topLevel && node.Block != nil && !hasContents(node) {
		check.report(node, core.ErrMissingBlock)
	}
}

func (check *checker) keyframes(node *core.Node, around context) {
	if around.inStyleRule && around.parent != "@theme" {
		check.report(node, core.ErrMisplacedAtRule)
	}
}

func (check *checker) apply(node *core.Node, around context) {
	if around.inKeyframes || around.parent == "@plugin" {
		check.report(node, core.ErrMisplacedAtRule)

		return
	}

	custom, utilities := false, false

	for part := range strings.FieldsFuncSeq(check.params(node, false), isJSWhitespace) {
		if strings.HasPrefix(part, customPrefix) {
			custom = true

			continue
		}

		utilities = true
	}

	if custom == utilities {
		check.report(node, core.ErrInvalidRule)

		return
	}

	if utilities && hasContents(node) {
		check.report(node, core.ErrUnexpectedBlock)
	}
}

func (check *checker) hasSelector(node *core.Node) bool {
	params := check.params(node, true)

	separator := topLevelSpace(params)
	if separator < 0 {
		return false
	}

	selector := params[separator+1:]

	return selector != "" && selector[0] != space
}

func topLevelSpace(params string) int {
	closers := []byte{}

	for index := 0; index < len(params); index++ {
		char := params[index]
		if len(closers) == 0 && char == space {
			return index
		}

		switch char {
		case '\\':
			index++
		case '"', '\'':
			index = closingQuote(params, index)
		case '(', '[', '{':
			closers = append(closers, closerOf(char))
		case ')', ']', '}':
			closers, _ = bytes.CutSuffix(closers, []byte{char})
		default:
		}
	}

	return -1
}

func closingQuote(text string, open int) int {
	index := open + 1
	for ; index < len(text); index++ {
		if text[index] == '\\' {
			index++

			continue
		}

		if text[index] == text[open] {
			return index
		}
	}

	return index
}

func closerOf(opener byte) byte {
	switch opener {
	case '(':
		return ')'
	case '[':
		return ']'
	default:
		return '}'
	}
}

func (check *checker) params(node *core.Node, collapse bool) string {
	var params strings.Builder

	for _, token := range node.Prelude {
		text := check.sheet.Source[token.Start:token.End]

		switch {
		case token.Kind == core.CommentToken:
		case token.Kind == core.WhitespaceToken && collapse:
			collapseWhitespace(&params, text, check.sheet.Source[token.End:])
		default:
			params.WriteString(text)
		}
	}

	return strings.TrimSpace(params.String())
}

func collapseWhitespace(params *strings.Builder, text, after string) {
	for index := range len(text) {
		next := after
		if index+1 < len(text) {
			next = text[index+1:]
		}

		char := text[index]
		if isCollapsible(char) && startsWithCollapsible(next) {
			continue
		}

		if char != lineFeed {
			params.WriteByte(char)

			continue
		}

		written := params.String()
		if written != "" && !isCollapsible(written[len(written)-1]) {
			params.WriteByte(space)
		}
	}
}

func startsWithCollapsible(text string) bool {
	return text != "" && isCollapsible(text[0]) || strings.HasPrefix(text, "\r\n")
}

func isCollapsible(char byte) bool {
	return char == space || char == tab || char == lineFeed
}

func hasContents(node *core.Node) bool {
	for index := range node.Children {
		if node.Children[index].Kind != core.CommentNode {
			return true
		}
	}

	return false
}

func (check *checker) name(node *core.Node) string {
	return check.sheet.Source[node.Name.Start:node.Name.End]
}

func isJSWhitespace(char rune) bool {
	return char == core.ByteOrderMark || char != nextLine && unicode.IsSpace(char)
}

func (check *checker) report(node *core.Node, code core.ErrorCode) {
	check.errors = append(check.errors, core.Error{Span: node.Span, Code: code})
}

package core

import (
	"iter"
	"slices"
	"sort"
	"strings"
)

// Call is a function call such as v-bind(color) or url(a.png).
type Call struct {
	Span

	Name Span
	// Arguments is the text inside the parentheses, without the quotes of a lone string.
	Arguments Span
}

type callFinder struct {
	sheet  *Sheet
	tokens []Token
	calls  []Call
	open   []openBlock
}

type openBlock struct {
	closer TokenKind
	call   int
	first  int
	count  int
}

// Text returns the raw text of span, which must lie within the source.
func (sheet *Sheet) Text(span Span) string {
	return sheet.Source[span.Start:span.End]
}

// Normalized returns the text of the tokens within span without comments, with whitespace
// collapsed and trimmed.
func (sheet *Sheet) Normalized(span Span) string {
	if span.Start >= span.End {
		return ""
	}

	tokens := sheet.Tokens[sort.Search(len(sheet.Tokens), func(index int) bool {
		return sheet.Tokens[index].End > span.Start
	}):]

	var text strings.Builder

	space := false

	for _, token := range tokens {
		if token.Start >= span.End {
			break
		}

		switch token.Kind {
		case CommentToken, LineCommentToken:
			continue
		case WhitespaceToken:
			space = text.Len() > 0

			continue
		default:
		}

		if space {
			text.WriteByte(' ')

			space = false
		}

		text.WriteString(sheet.Source[max(token.Start, span.Start):min(token.End, span.End)])
	}

	return text.String()
}

// PreludeText returns the Normalized text of node's Prelude, or the raw value of a custom property.
func (sheet *Sheet) PreludeText(node *Node) string {
	if node.Kind == DeclarationNode && strings.HasPrefix(Unescape(sheet.Text(node.Name)), "--") {
		return sheet.Text(sheet.customPropertyValue(node))
	}

	if len(node.Prelude) == 0 {
		return ""
	}

	return sheet.Normalized(
		Span{Start: node.Prelude[0].Start, End: node.Prelude[len(node.Prelude)-1].End},
	)
}

func (sheet *Sheet) customPropertyValue(node *Node) Span {
	tokens := sheet.Tokens

	first := sort.Search(len(tokens), func(index int) bool {
		return tokens[index].Start >= node.Name.End
	})
	for first < len(tokens) && tokens[first].Kind != ColonToken {
		first++
	}

	first = min(first+1, len(tokens))
	valueEnd := node.Name.End

	if len(node.Prelude) > 0 {
		valueEnd = node.Prelude[len(node.Prelude)-1].End
	}

	end := first
	for end < len(tokens) && (IsTrivia(tokens[end].Kind) || tokens[end].End <= valueEnd) {
		end++
	}

	value := trimWhitespace(tokens[first:end])
	if len(value) == 0 {
		return Span{Start: node.Name.End, End: node.Name.End}
	}

	return Span{Start: value[0].Start, End: value[len(value)-1].End}
}

func trimWhitespace(tokens []Token) []Token {
	for len(tokens) > 0 && tokens[0].Kind == WhitespaceToken {
		tokens = tokens[1:]
	}

	for len(tokens) > 0 && tokens[len(tokens)-1].Kind == WhitespaceToken {
		tokens = tokens[:len(tokens)-1]
	}

	return tokens
}

// Calls yields each function call in tokens, at any depth and in source order.
func (sheet *Sheet) Calls(tokens []Token) iter.Seq[Call] {
	return func(yield func(Call) bool) {
		for _, call := range sheet.findCalls(tokens) {
			if !yield(call) {
				return
			}
		}
	}
}

func (sheet *Sheet) findCalls(tokens []Token) []Call {
	finder := callFinder{sheet: sheet, tokens: tokens}

	for index, token := range tokens {
		if !IsTrivia(token.Kind) {
			finder.consume(index)
		}
	}

	if len(tokens) == 0 {
		return finder.calls
	}

	end := tokens[len(tokens)-1].End
	for _, block := range finder.open {
		finder.close(block, Span{Start: end, End: end})
	}

	return finder.calls
}

func (finder *callFinder) consume(index int) {
	token := finder.tokens[index]

	innermost := len(finder.open) - 1
	if innermost >= 0 && token.Kind == finder.open[innermost].closer {
		finder.close(finder.open[innermost], token.Span)
		finder.open = finder.open[:innermost]

		return
	}

	if innermost >= 0 {
		finder.open[innermost].hold(index)
	}

	switch {
	case token.Kind == FunctionToken:
		finder.open = append(
			finder.open,
			openBlock{closer: CloseParenToken, call: len(finder.calls)},
		)
		finder.calls = append(finder.calls, Call{
			Span:      token.Span,
			Name:      Span{Start: token.Start, End: token.End - 1},
			Arguments: Span{Start: token.End, End: token.End},
		})
	case token.Kind == URLToken:
		finder.calls = append(finder.calls, finder.sheet.urlCall(token))
	case isOpener(token.Kind):
		finder.open = append(finder.open, openBlock{closer: closerOf(token.Kind), call: -1})
	default:
	}
}

func (block *openBlock) hold(index int) {
	block.count++
	if block.count > 1 {
		return
	}

	block.first = index
}

func (finder *callFinder) close(block openBlock, closer Span) {
	if block.call < 0 {
		return
	}

	call := &finder.calls[block.call]
	call.End = closer.End
	call.Arguments.End = closer.Start

	if block.count != 1 || finder.tokens[block.first].Kind != StringToken {
		return
	}

	argument := finder.tokens[block.first].Span
	call.Arguments = Span{Start: argument.Start + 1, End: argument.End}

	text := finder.sheet.Text(argument)
	if len(text) > 1 && text[len(text)-1] == text[0] && !isEscaped(text, len(text)-1) {
		call.Arguments.End--
	}
}

func (sheet *Sheet) urlCall(token Token) Call {
	text := sheet.Text(token.Span)
	name := Span{Start: token.Start, End: token.Start + strings.IndexByte(text, '(')}

	contents := Span{Start: name.End + 1, End: token.End}
	if strings.HasSuffix(text, ")") && !isEscaped(text, len(text)-1) {
		contents.End--
	}

	for contents.Start < contents.End && isWhitespaceByte(sheet.Source[contents.Start]) {
		contents.Start++
	}

	for contents.End > contents.Start && isWhitespaceByte(sheet.Source[contents.End-1]) &&
		!isEscaped(sheet.Source, contents.End-1) {
		contents.End--
	}

	return Call{Span: token.Span, Name: name, Arguments: contents}
}

func isEscaped(text string, index int) bool {
	backslashes := 0
	for index > backslashes && text[index-1-backslashes] == '\\' {
		backslashes++
	}

	return backslashes%2 == 1
}

// Classes yields the name of each class selector in the sheet's rules, skipping the arguments of
// the functional pseudo-classes named in skipped, such as global.
func (sheet *Sheet) Classes(skipped ...string) iter.Seq[Span] {
	return func(yield func(Span) bool) {
		for node := range sheet.All() {
			if node.Kind != RuleNode {
				continue
			}

			if !sheet.yieldClasses(node.Prelude, skipped, yield) {
				return
			}
		}
	}
}

func (sheet *Sheet) yieldClasses(prelude []Token, skipped []string, yield func(Span) bool) bool {
	for index := 0; index < len(prelude); index++ {
		token := prelude[index]

		if sheet.isSkipped(prelude, index, skipped) {
			index = blockEnd(prelude, index)

			continue
		}

		if token.Kind != DelimToken || sheet.Source[token.Start] != '.' {
			continue
		}

		next := index + 1
		for next < len(prelude) && prelude[next].Kind == CommentToken {
			next++
		}

		if next == len(prelude) || prelude[next].Kind != IdentToken {
			continue
		}

		index = next
		if !yield(prelude[index].Span) {
			return false
		}
	}

	return true
}

func (sheet *Sheet) isSkipped(prelude []Token, index int, skipped []string) bool {
	if prelude[index].Kind != FunctionToken {
		return false
	}

	previous := index - 1
	for previous >= 0 && prelude[previous].Kind == CommentToken {
		previous--
	}

	if previous < 0 || prelude[previous].Kind != ColonToken {
		return false
	}

	return NamesInclude(skipped, sheet.Source[prelude[index].Start:prelude[index].End-1])
}

func blockEnd(tokens []Token, opener int) int {
	closers := []TokenKind{closerOf(tokens[opener].Kind)}

	for index := opener + 1; index < len(tokens); index++ {
		switch kind := tokens[index].Kind; {
		case isOpener(kind):
			closers = append(closers, closerOf(kind))
		case kind == closers[len(closers)-1]:
			closers = closers[:len(closers)-1]
			if len(closers) == 0 {
				return index
			}
		default:
		}
	}

	return len(tokens)
}

// NamesInclude reports whether name matches one of names as CSS compares names.
func NamesInclude(names []string, name string) bool {
	if len(names) == 0 {
		return false
	}

	name = Unescape(name)

	return slices.ContainsFunc(names, func(candidate string) bool {
		return equalFoldASCII(candidate, name)
	})
}

func equalFoldASCII(left, right string) bool {
	if len(left) != len(right) {
		return false
	}

	for index := range len(left) {
		if asciiLower(rune(left[index])) != asciiLower(rune(right[index])) {
			return false
		}
	}

	return true
}

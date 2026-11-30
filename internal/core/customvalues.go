package core

import "strings"

type customPhase uint8

const (
	outsideCustomName customPhase = iota
	inCustomName
	afterCustomName
)

type customValues struct {
	atRules        func(name string) AtRule
	openers        []TokenKind
	rawBlocks      []rawBlock
	prelude        []string
	blocks         int
	interpolations int
	inside         int
	brackets       int
	phase          customPhase
	statement      bool
	value          bool
	plainStrings   bool
	argumentStart  bool
}

func (t *tokenizer) tokenizeStatements(atRules func(name string) AtRule) {
	values := customValues{atRules: atRules, statement: true}

	for t.pos < len(t.source) {
		token := t.appendToken()

		if values.value {
			values.inValue(token.Kind)
		} else {
			values.outside(token.Kind, t.source[token.Start:token.End])
		}

		t.raw = values.value && values.inside == 0
		t.stringInterpolation = t.interpolation && (!values.plainStrings || !values.argumentStart)
	}
}

func (values *customValues) outside(kind TokenKind, text string) {
	switch {
	case IsTrivia(kind):
		if values.phase == inCustomName && values.interpolations == 0 {
			values.phase = afterCustomName
		}
	case values.interpolations > 0:
		values.inInterpolation(kind)
	case !values.continuesName(kind, text):
		values.next(kind, text)
	default:
	}
}

func (values *customValues) next(kind TokenKind, text string) {
	values.phase = outsideCustomName
	values.inPlainPrelude(kind)

	switch kind {
	case OpenCurlyToken:
		values.openBlock()
	case CloseCurlyToken:
		values.closeBlock()
	case SemicolonToken:
		values.prelude = nil
	case InterpolationToken:
		values.interpolations++
	case AtKeywordToken:
		values.startAtRule(text)
	case IdentToken:
		values.startName(text)
	default:
	}

	values.statement = kind == OpenCurlyToken || kind == CloseCurlyToken ||
		kind == SemicolonToken
}

func (values *customValues) startAtRule(text string) {
	if !values.statement || values.atRules == nil {
		return
	}

	rule := values.atRules(text[len("@"):])
	values.prelude = rule.RawDeclarations
	values.plainStrings, values.argumentStart = rule.PlainStrings, rule.PlainStrings
	values.brackets = 0
}

func (values *customValues) inPlainPrelude(kind TokenKind) {
	values.argumentStart = false

	if !values.plainStrings {
		return
	}

	switch kind {
	case OpenCurlyToken, CloseCurlyToken, SemicolonToken:
		values.plainStrings = false
	case OpenParenToken, OpenSquareToken, FunctionToken:
		values.brackets++
	case CloseParenToken, CloseSquareToken:
		values.brackets = max(values.brackets-1, 0)
	case CommaToken:
		values.argumentStart = values.brackets == 0
	default:
	}
}

func (values *customValues) startName(text string) {
	if !values.statement {
		return
	}

	switch {
	case strings.HasPrefix(text, "--"):
		values.phase = inCustomName
	case NamesInclude(values.rawNames(), text):
		values.phase = afterCustomName
	default:
	}
}

type rawBlock struct {
	names []string
	depth int
}

func (values *customValues) openBlock() {
	values.blocks++

	if values.prelude != nil {
		values.rawBlocks = append(
			values.rawBlocks,
			rawBlock{names: values.prelude, depth: values.blocks},
		)
	}

	values.prelude = nil
}

func (values *customValues) closeBlock() {
	values.prelude = nil

	if values.blocks == 0 {
		return
	}

	if innermost := len(values.rawBlocks) - 1; innermost >= 0 &&
		values.rawBlocks[innermost].depth == values.blocks {
		values.rawBlocks = values.rawBlocks[:innermost]
	}

	values.blocks--
}

func (values *customValues) rawNames() []string {
	if len(values.rawBlocks) == 0 {
		return nil
	}

	return values.rawBlocks[len(values.rawBlocks)-1].names
}

func (values *customValues) inInterpolation(kind TokenKind) {
	switch kind {
	case InterpolationToken, OpenCurlyToken:
		values.interpolations++
	case CloseCurlyToken:
		values.interpolations--
	default:
	}
}

func (values *customValues) continuesName(kind TokenKind, text string) bool {
	if values.phase == outsideCustomName {
		return false
	}

	if kind == ColonToken {
		values.phase = outsideCustomName
		values.value = true
		values.statement = false
		values.openers = values.openers[:0]

		return true
	}

	if values.phase != inCustomName {
		return false
	}

	switch kind {
	case IdentToken, NumberToken, DimensionToken:
		return true
	case InterpolationToken:
		values.interpolations++

		return true
	case DelimToken:
		return text == "-"
	default:
		return false
	}
}

func (values *customValues) inValue(kind TokenKind) {
	switch {
	case isOpener(kind):
		values.openers = append(values.openers, kind)
		if kind == InterpolationToken {
			values.inside++
		}
	case isCloser(kind):
		values.close(kind)
	case kind == SemicolonToken && len(values.openers) == 0:
		values.value = false
		values.statement = true
	default:
	}
}

func (values *customValues) close(kind TokenKind) {
	innermost := len(values.openers) - 1
	if innermost < 0 {
		values.value = false
		values.statement = kind == CloseCurlyToken

		if kind == CloseCurlyToken {
			values.closeBlock()
		}

		return
	}

	opener := values.openers[innermost]
	if closerOf(opener) != kind {
		return
	}

	values.openers = values.openers[:innermost]
	if opener == InterpolationToken {
		values.inside--
	}
}

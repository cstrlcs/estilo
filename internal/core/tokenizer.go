package core

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// ByteOrderMark is U+FEFF, which Tokenize skips at the start of a window.
const ByteOrderMark = '\uFEFF'

const (
	bytesPerToken = 3

	interpolationTokens = 16
	asciiCaseBit        = 0x20
)

type tokenizer struct {
	source              string
	tokens              []Token
	errors              []Error
	scans               []scan
	scanned             map[int]int
	sinks               []int
	pos                 int
	nesting             int
	lineComments        bool
	interpolation       bool
	stringInterpolation bool
	variables           bool
	urlFunctions        bool
	trailingEscapes     bool
	quiet               bool
	raw                 bool
	tooDeep             bool
}

type scan struct {
	items  []scanItem
	start  int
	end    int
	window int
	closed bool
}

type scanItem struct {
	err      Error
	nested   int
	unclosed bool
}

// Tokenize splits the window within of source into tokens that cover every byte but a leading
// U+FEFF.
func Tokenize(source string, within Span, dialect *Dialect) ([]Token, []Error) {
	if dialect == nil {
		dialect = &Dialect{}
	}

	start := within.Start
	if strings.HasPrefix(source[start:within.End], string(ByteOrderMark)) {
		start += len(string(ByteOrderMark))
	}

	t := tokenizer{
		source:              source[:within.End],
		tokens:              make([]Token, 0, (within.End-start)/bytesPerToken),
		pos:                 start,
		lineComments:        dialect.LineComments,
		interpolation:       dialect.Interpolation,
		stringInterpolation: dialect.Interpolation,
		variables:           dialect.Variables,
		urlFunctions:        dialect.URLFunctions,
		trailingEscapes:     dialect.TrailingEscapes,
	}

	t.tokenize(dialect.AtRules)
	slices.SortStableFunc(t.errors, func(left, right Error) int { return left.Start - right.Start })

	return t.tokens, t.errors
}

func (t *tokenizer) tokenize(atRules func(name string) AtRule) {
	if t.lineComments || t.interpolation {
		t.tokenizeStatements(atRules)

		return
	}

	for t.pos < len(t.source) {
		t.appendToken()
	}
}

func (t *tokenizer) appendToken() Token {
	start := t.pos
	kind := t.consumeToken()
	token := Token{Span: Span{Start: start, End: t.pos}, Kind: kind}
	t.tokens = append(t.tokens, token)

	return token
}

func (t *tokenizer) consumeToken() TokenKind {
	first, size := codePointAt(t.source, t.pos)

	switch {
	case isWhitespace(first):
		t.pos = t.whitespaceEnd(t.pos)

		return WhitespaceToken
	case isDigit(first):
		return t.consumeNumeric()
	case isIdentStart(first):
		return t.consumeIdentLike()
	case first >= utf8.RuneSelf:
		t.pos += size

		return DelimToken
	}

	return t.consumePunctuation(t.source[t.pos])
}

func (t *tokenizer) consumePunctuation(first byte) TokenKind {
	switch first {
	case '"', '\'':
		return t.consumeString(first)
	case '#':
		return t.consumeHash()
	case '+', '.':
		return t.consumeSignOrFullStop()
	case '-':
		return t.consumeHyphen()
	case '/':
		return t.consumeSolidus()
	case '<':
		return t.consumeLessThan()
	case '@':
		return t.consumeCommercialAt()
	case '\\':
		return t.consumeReverseSolidus()
	case '$':
		return t.consumeDollar()
	}

	t.pos++

	return punctuationKind(first)
}

func punctuationKind(char byte) TokenKind {
	switch char {
	case '(':
		return OpenParenToken
	case ')':
		return CloseParenToken
	case '[':
		return OpenSquareToken
	case ']':
		return CloseSquareToken
	case '{':
		return OpenCurlyToken
	case '}':
		return CloseCurlyToken
	case ',':
		return CommaToken
	case ':':
		return ColonToken
	case ';':
		return SemicolonToken
	}

	return DelimToken
}

func (t *tokenizer) consumeDelim() TokenKind {
	_, size := codePointAt(t.source, t.pos)
	t.pos += size

	return DelimToken
}

func (t *tokenizer) consumeHash() TokenKind {
	if t.interpolation && t.byteAt(t.pos+1) == '{' {
		t.pos += len("#{")

		return InterpolationToken
	}

	if !isIdent(t.codePoint(t.pos+1)) && !t.startsEscape(t.pos+1) {
		return t.consumeDelim()
	}

	t.pos = t.identSequenceEnd(t.pos + 1)

	return HashToken
}

func (t *tokenizer) consumeSignOrFullStop() TokenKind {
	if !t.startsNumber(t.pos) {
		return t.consumeDelim()
	}

	return t.consumeNumeric()
}

func (t *tokenizer) consumeHyphen() TokenKind {
	switch {
	case t.startsNumber(t.pos):
		return t.consumeNumeric()
	case strings.HasPrefix(t.source[t.pos:], "-->"):
		t.pos += len("-->")

		return CDCToken
	case t.startsIdent(t.pos):
		return t.consumeIdentLike()
	}

	return t.consumeDelim()
}

func (t *tokenizer) consumeSolidus() TokenKind {
	if t.lineComments && !t.raw && t.byteAt(t.pos+1) == '/' {
		t.pos = t.lineEnd(t.pos)

		return LineCommentToken
	}

	if t.byteAt(t.pos+1) != '*' {
		return t.consumeDelim()
	}

	length := strings.Index(t.source[t.pos+len("/*"):], "*/")
	if length < 0 {
		t.report(ErrUnclosedComment, t.pos, len(t.source))
		t.pos = len(t.source)

		return CommentToken
	}

	t.pos += len("/*") + length + len("*/")

	return CommentToken
}

func (t *tokenizer) consumeLessThan() TokenKind {
	if !strings.HasPrefix(t.source[t.pos:], "<!--") {
		return t.consumeDelim()
	}

	t.pos += len("<!--")

	return CDOToken
}

func (t *tokenizer) consumeCommercialAt() TokenKind {
	if !t.startsIdent(t.pos + 1) {
		return t.consumeDelim()
	}

	t.pos = t.identSequenceEnd(t.pos + 1)

	return AtKeywordToken
}

func (t *tokenizer) consumeDollar() TokenKind {
	if !t.variables || !t.startsIdent(t.pos+1) {
		return t.consumeDelim()
	}

	t.pos = t.identSequenceEnd(t.pos + 1)

	return VariableToken
}

func (t *tokenizer) consumeReverseSolidus() TokenKind {
	if t.startsEscape(t.pos) {
		return t.consumeIdentLike()
	}

	t.report(ErrInvalidEscape, t.pos, t.pos+1)

	return t.consumeDelim()
}

func (t *tokenizer) consumeNumeric() TokenKind {
	end := t.numberEnd(t.pos)

	switch {
	case t.startsIdent(end):
		t.pos = t.identSequenceEnd(end)

		return DimensionToken
	case t.byteAt(end) == '%':
		t.pos = end + 1

		return PercentageToken
	}

	t.pos = end

	return NumberToken
}

func (t *tokenizer) consumeIdentLike() TokenKind {
	start := t.pos
	t.pos = t.identSequenceEnd(start)

	if t.byteAt(t.pos) != '(' {
		return IdentToken
	}

	t.pos++

	if !t.isURLName(t.source[start : t.pos-1]) {
		return FunctionToken
	}

	if quote := t.byteAt(t.whitespaceEnd(t.pos)); quote == '"' || quote == '\'' {
		return FunctionToken
	}

	return t.consumeURL(start)
}

func (t *tokenizer) consumeURL(start int) TokenKind {
	reported, tooDeep := t.reported(), t.tooDeep

	kind := t.consumeURLContents(start)
	if kind != FunctionToken {
		return kind
	}

	t.tooDeep = tooDeep
	t.dropReportedFrom(reported)

	return FunctionToken
}

func (t *tokenizer) reported() int {
	if len(t.sinks) == 0 {
		return len(t.errors)
	}

	return len(t.scans[t.sinks[len(t.sinks)-1]].items)
}

func (t *tokenizer) dropReportedFrom(reported int) {
	if len(t.sinks) == 0 {
		t.errors = t.errors[:reported]

		return
	}

	sink := &t.scans[t.sinks[len(t.sinks)-1]]
	sink.items = sink.items[:reported]
}

func (t *tokenizer) consumeURLContents(start int) TokenKind {
	index := t.whitespaceEnd(t.pos)

	for index < len(t.source) {
		char := t.source[index]

		switch {
		case char == ')':
			t.pos = index + 1

			return URLToken
		case isWhitespaceByte(char):
			return t.consumeURLAfterWhitespace(start, index)
		case t.interpolation && t.startsInterpolation(index):
			index, _ = t.interpolationEnd(index, true)
		case t.isBadURLChar(index):
			return t.consumeBadURL(start, index)
		case char == '\\':
			index = t.escapeEnd(index)
		default:
			index++
		}
	}

	return t.unclosedURL(start)
}

func (t *tokenizer) isBadURLChar(index int) bool {
	char := t.source[index]

	return isBadURLByte(char) || char == '\\' && !t.startsEscape(index) ||
		t.urlFunctions && char == '$'
}

func (t *tokenizer) consumeURLAfterWhitespace(start, index int) TokenKind {
	index = t.whitespaceEnd(index)

	if index == len(t.source) {
		return t.unclosedURL(start)
	}

	if t.source[index] == ')' {
		t.pos = index + 1

		return URLToken
	}

	return t.consumeBadURL(start, index)
}

func (t *tokenizer) unclosedURL(start int) TokenKind {
	if t.urlFunctions {
		return FunctionToken
	}

	t.report(ErrUnclosedURL, start, len(t.source))
	t.pos = len(t.source)

	return URLToken
}

func (t *tokenizer) consumeBadURL(start, index int) TokenKind {
	if t.urlFunctions {
		return FunctionToken
	}

	end := t.badURLRemnantsEnd(index)
	t.report(ErrBadURL, start, end)
	t.pos = end

	return BadURLToken
}

func (t *tokenizer) badURLRemnantsEnd(index int) int {
	for index < len(t.source) {
		switch {
		case t.source[index] == ')':
			return index + 1
		case t.startsEscape(index):
			index = t.escapeEnd(index)
		default:
			index++
		}
	}

	return index
}

func (t *tokenizer) consumeString(quote byte) TokenKind {
	start := t.pos

	for index := start + 1; index < len(t.source); {
		char := t.source[index]

		switch {
		case char == quote:
			t.pos = index + 1

			return StringToken
		case isNewlineByte(char):
			t.report(ErrBadString, start, index)
			t.pos = index

			return BadStringToken
		case char == '\\' && index+1 < len(t.source):
			_, index = decodeEscape(t.source, index)
		case t.stringInterpolation && t.startsInterpolation(index):
			end, closed := t.interpolationEnd(index, true)
			if !closed {
				t.pos = end

				return StringToken
			}

			index = end
		default:
			index++
		}
	}

	t.report(ErrUnclosedString, start, len(t.source))
	t.pos = len(t.source)

	return StringToken
}

func (t *tokenizer) startsInterpolation(index int) bool {
	return t.source[index] == '#' && t.byteAt(index+1) == '{'
}

func (t *tokenizer) interpolationEnd(index int, reportUnclosed bool) (int, bool) {
	found, ok := t.scanned[index]

	switch {
	case ok && t.scans[found].holdsIn(len(t.source)):
	case t.nesting == 0 && !t.quiet:
		return t.scanOutermostInterpolation(index, reportUnclosed)
	case t.nesting >= MaxNesting:
		found = t.tooDeepInterpolation(index)
	default:
		found = t.scanInterpolation(index)
	}

	t.use(found, reportUnclosed)

	return t.scans[found].end, t.scans[found].closed
}

func (t *tokenizer) tooDeepInterpolation(index int) int {
	if !t.tooDeep && !t.quiet {
		t.tooDeep = true
		t.report(ErrNestingTooDeep, index, index+len("#{"))
	}

	found := t.newScan(index)
	t.scans[found].end, t.scans[found].closed = index+1, true

	return found
}

func (t *tokenizer) newScan(index int) int {
	found := len(t.scans)
	t.scans = append(t.scans, scan{start: index, window: len(t.source)})

	if t.scanned == nil {
		t.scanned = map[int]int{}
	}

	t.scanned[index] = found

	return found
}

func (t *tokenizer) scanOutermostInterpolation(index int, reportUnclosed bool) (int, bool) {
	end, closed := t.scanInterpolationBody(index)

	if reportUnclosed && !closed {
		t.report(ErrUnclosedInterpolation, index, index+len("#{"))
	}

	return end, closed
}

func (t *tokenizer) scanInterpolation(index int) int {
	found := t.newScan(index)
	t.sinks = append(t.sinks, found)
	end, closed := t.scanInterpolationBody(index)
	t.sinks = t.sinks[:len(t.sinks)-1]
	t.scans[found].end, t.scans[found].closed = end, closed

	return found
}

func (found *scan) holdsIn(window int) bool {
	return found.closed && found.end <= window || found.window == window
}

func (t *tokenizer) scanInterpolationBody(index int) (int, bool) {
	pos, raw, stringInterpolation := t.pos, t.raw, t.stringInterpolation
	t.pos, t.raw, t.stringInterpolation = index+len("#{"), false, true
	t.nesting++
	end, closed := t.interpolationBodyEnd()
	t.nesting--
	t.pos, t.raw, t.stringInterpolation = pos, raw, stringInterpolation

	return end, closed
}

func (t *tokenizer) interpolationBodyEnd() (int, bool) {
	depth := 0

	for t.pos < len(t.source) {
		start := t.pos

		switch t.consumeToken() {
		case InterpolationToken:
			end, closed := t.interpolationEnd(start, false)
			if !closed {
				return end, false
			}

			t.pos = end
		case OpenCurlyToken:
			depth++
		case CloseCurlyToken:
			if depth == 0 {
				return t.pos, true
			}

			depth--
		default:
		}
	}

	return len(t.source), false
}

// Interpolations reads the interpolations of one source, each nested one read once.
type Interpolations struct {
	source    string
	tokenizer tokenizer
}

// NewInterpolations returns the Interpolations of source in dialect.
func NewInterpolations(source string, dialect *Dialect) Interpolations {
	return Interpolations{
		source: source,
		tokenizer: tokenizer{
			interpolation:       dialect.Interpolation,
			stringInterpolation: dialect.Interpolation,
			variables:           dialect.Variables,
			urlFunctions:        dialect.URLFunctions,
			lineComments:        dialect.LineComments,
			trailingEscapes:     dialect.TrailingEscapes,
			quiet:               true,
		},
	}
}

// Tokens returns the tokens of the interpolation starting at start, read up to end, and whether
// it is closed.
func (in *Interpolations) Tokens(start, end int) ([]Token, bool) {
	t := &in.tokenizer
	t.source, t.pos, t.raw = in.source[:end], start+len("#{"), false
	t.tokens = make([]Token, 1, interpolationTokens)
	t.tokens[0] = Token{Span: Span{Start: start, End: t.pos}, Kind: InterpolationToken}
	depth := 0

	for t.pos < len(t.source) {
		switch t.appendToken().Kind {
		case InterpolationToken, OpenCurlyToken:
			depth++
		case CloseCurlyToken:
			if depth == 0 {
				return t.tokens, true
			}

			depth--
		default:
		}
	}

	return t.tokens, false
}

func (t *tokenizer) use(found int, reportUnclosed bool) {
	if t.quiet {
		return
	}

	if len(t.sinks) > 0 {
		sink := &t.scans[t.sinks[len(t.sinks)-1]]
		sink.items = append(sink.items, scanItem{nested: found + 1, unclosed: reportUnclosed})

		return
	}

	t.replay(found, reportUnclosed)
}

func (t *tokenizer) replay(found int, reportUnclosed bool) {
	for _, item := range t.scans[found].items {
		if item.nested == 0 {
			t.errors = append(t.errors, item.err)

			continue
		}

		t.replay(item.nested-1, item.unclosed)
	}

	if reportUnclosed && !t.scans[found].closed {
		t.errors = append(t.errors, Error{
			Span: Span{Start: t.scans[found].start, End: t.scans[found].start + len("#{")},
			Code: ErrUnclosedInterpolation,
		})
	}
}

func (t *tokenizer) lineEnd(index int) int {
	for index < len(t.source) && !isNewlineByte(t.source[index]) {
		index++
	}

	return index
}

func (t *tokenizer) identSequenceEnd(index int) int {
	for index < len(t.source) {
		char := t.source[index]

		if char < utf8.RuneSelf && (char == 0 || isIdent(rune(char))) {
			index++

			continue
		}

		if t.startsEscape(index) {
			index = t.escapeEnd(index)

			continue
		}

		codePoint, size := codePointAt(t.source, index)
		if !isNonASCIIIdent(codePoint) {
			return index
		}

		index += size
	}

	return index
}

func (t *tokenizer) escapeEnd(index int) int {
	if index+1 == len(t.source) && !t.trailingEscapes {
		t.report(ErrUnclosedEscape, index, index+1)
	}

	_, end := decodeEscape(t.source, index)

	return end
}

func (t *tokenizer) numberEnd(index int) int {
	if sign := t.byteAt(index); sign == '+' || sign == '-' {
		index++
	}

	index = t.digitsEnd(index)

	if t.byteAt(index) == '.' && isDigit(rune(t.byteAt(index+1))) {
		index = t.digitsEnd(index + 1)
	}

	if t.byteAt(index)|asciiCaseBit != 'e' {
		return index
	}

	exponent := index + 1
	if sign := t.byteAt(exponent); sign == '+' || sign == '-' {
		exponent++
	}

	if !isDigit(rune(t.byteAt(exponent))) {
		return index
	}

	return t.digitsEnd(exponent)
}

func (t *tokenizer) digitsEnd(index int) int {
	for index < len(t.source) && isDigit(rune(t.source[index])) {
		index++
	}

	return index
}

func (t *tokenizer) whitespaceEnd(index int) int {
	for index < len(t.source) && isWhitespaceByte(t.source[index]) {
		index++
	}

	return index
}

func (t *tokenizer) startsNumber(index int) bool {
	first := t.byteAt(index)
	if first == '+' || first == '-' {
		index++
		first = t.byteAt(index)
	}

	if first == '.' {
		first = t.byteAt(index + 1)
	}

	return isDigit(rune(first))
}

func (t *tokenizer) startsIdent(index int) bool {
	switch first := t.codePoint(index); first {
	case '-':
		second := t.codePoint(index + 1)

		return second == '-' || isIdentStart(second) || t.startsEscape(index+1)
	case '\\':
		return t.startsEscape(index)
	default:
		return isIdentStart(first)
	}
}

func (t *tokenizer) startsEscape(index int) bool {
	return t.byteAt(index) == '\\' && !isNewlineByte(t.byteAt(index+1))
}

func (t *tokenizer) byteAt(index int) byte {
	if index >= len(t.source) {
		return 0
	}

	return t.source[index]
}

func (t *tokenizer) codePoint(index int) rune {
	if index >= len(t.source) {
		return -1
	}

	codePoint, _ := codePointAt(t.source, index)

	return codePoint
}

func (t *tokenizer) report(code ErrorCode, start, end int) {
	found := Error{Span: Span{Start: start, End: end}, Code: code}

	if t.quiet {
		return
	}

	if len(t.sinks) > 0 {
		sink := &t.scans[t.sinks[len(t.sinks)-1]]
		sink.items = append(sink.items, scanItem{err: found})

		return
	}

	t.errors = append(t.errors, found)
}

func (t *tokenizer) isURLName(name string) bool {
	if isURLName(name) {
		return true
	}

	if !t.urlFunctions {
		return false
	}

	name = Unescape(name)
	if equalFoldASCII(name, "url-prefix") {
		return true
	}

	unvendored := Unvendor(name)

	return unvendored != name && equalFoldASCII(unvendored, "url")
}

// Unvendor returns name without its vendor prefix, such as url for -webkit-url.
func Unvendor(name string) string {
	if len(name) < len("-a") || name[0] != '-' || name[1] == '-' {
		return name
	}

	_, rest, found := strings.Cut(name[len("-a"):], "-")
	if !found {
		return name
	}

	return rest
}

func isURLName(name string) bool {
	if len(name) > len("url") {
		name = Unescape(name)
	}

	return len(name) == len("url") && name[0]|asciiCaseBit == 'u' && name[1]|asciiCaseBit == 'r' &&
		name[2]|asciiCaseBit == 'l'
}

func codePointAt(text string, index int) (rune, int) {
	char := text[index]
	if char >= utf8.RuneSelf {
		return utf8.DecodeRuneInString(text[index:])
	}

	switch char {
	case 0:
		return utf8.RuneError, 1
	case '\r', '\f':
		return '\n', whitespaceLength(text, index)
	default:
		return rune(char), 1
	}
}

func whitespaceLength(text string, index int) int {
	if index >= len(text) || !isWhitespaceByte(text[index]) {
		return 0
	}

	if strings.HasPrefix(text[index:], "\r\n") {
		return len("\r\n")
	}

	return 1
}

func isWhitespaceByte(char byte) bool {
	return char == ' ' || char == '\t' || isNewlineByte(char)
}

func isNewlineByte(char byte) bool {
	return char == '\n' || char == '\r' || char == '\f'
}

func isWhitespace(codePoint rune) bool {
	return codePoint == ' ' || codePoint == '\t' || codePoint == '\n'
}

func isDigit(codePoint rune) bool {
	return '0' <= codePoint && codePoint <= '9'
}

func isHexDigit(char byte) bool {
	lower := char | asciiCaseBit

	return isDigit(rune(char)) || 'a' <= lower && lower <= 'f'
}

func isIdentStart(codePoint rune) bool {
	if codePoint >= utf8.RuneSelf {
		return isNonASCIIIdent(codePoint)
	}

	lower := codePoint | asciiCaseBit

	return 'a' <= lower && lower <= 'z' || codePoint == '_'
}

func isIdent(codePoint rune) bool {
	return isIdentStart(codePoint) || isDigit(codePoint) || codePoint == '-'
}

func isNonASCIIIdent(codePoint rune) bool {
	ranges := [...]struct{ low, high rune }{
		{0xB7, 0xB7},
		{0xC0, 0xD6},
		{0xD8, 0xF6},
		{0xF8, 0x37D},
		{0x37F, 0x1FFF},
		{0x200C, 0x200D},
		{0x203F, 0x2040},
		{0x2070, 0x218F},
		{0x2C00, 0x2FEF},
		{0x3001, 0xD7FF},
		{0xF900, 0xFDCF},
		{0xFDF0, 0xFFFD},
		{0x10000, utf8.MaxRune},
	}

	for _, span := range ranges {
		if codePoint < span.low {
			return false
		}

		if codePoint <= span.high {
			return true
		}
	}

	return false
}

func isBadURLByte(char byte) bool {
	return char == '"' || char == '\'' || char == '(' || isNonPrintable(char)
}

func isNonPrintable(char byte) bool {
	return 0 < char && char <= 0x08 || char == 0x0B || 0x0E <= char && char <= 0x1F ||
		char == 0x7F
}

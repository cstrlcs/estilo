package core_test

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/cstrlcs/estilo/internal/core"
)

type corpusCase struct {
	Name   string        `json:"name"`
	Input  string        `json:"input"`
	Tokens []corpusToken `json:"tokens"`
}

type corpusToken struct {
	Type       string          `json:"type"`
	Raw        string          `json:"raw"`
	Structured json.RawMessage `json:"structured"`
	Start      int             `json:"start"`
	End        int             `json:"end"`
}

func TestTokenizeConformance(t *testing.T) {
	t.Parallel()

	lines, err := os.ReadFile("../../testdata/css-tokenizer-tests/cases.jsonl")
	if err != nil {
		t.Fatal(err)
	}

	kinds := map[string]core.TokenKind{"comment": core.CommentToken}
	for kind := core.WhitespaceToken; kind <= core.CloseCurlyToken; kind++ {
		if kind != core.CommentToken {
			kinds[kind.String()+"-token"] = kind
		}
	}

	count := 0

	for line := range bytes.Lines(lines) {
		var test corpusCase

		err := json.Unmarshal(line, &test)
		if err != nil {
			t.Fatal(err)
		}

		count++

		t.Run(test.Name, func(t *testing.T) {
			t.Parallel()
			checkCorpusCase(t, kinds, test)
		})
	}

	if count != 287 {
		t.Fatalf("read %d corpus cases, want 287", count)
	}
}

func checkCorpusCase(t *testing.T, kinds map[string]core.TokenKind, test corpusCase) {
	t.Helper()

	tokens, _ := core.Tokenize(test.Input, core.Span{Start: 0, End: len(test.Input)}, nil)

	want := make([]core.Token, len(test.Tokens))
	for index, token := range test.Tokens {
		kind, known := kinds[token.Type]
		if !known {
			t.Fatalf("unknown corpus token type %q", token.Type)
		}

		want[index] = core.Token{Span: core.Span{Start: token.Start, End: token.End}, Kind: kind}
	}

	if !slices.Equal(tokens, want) {
		t.Fatalf("Tokenize(%q)\n got %v\nwant %v", test.Input, tokens, want)
	}

	for _, token := range test.Tokens {
		checkValue(t, kinds[token.Type], token)
	}
}

func checkValue(t *testing.T, kind core.TokenKind, token corpusToken) {
	t.Helper()

	var name string

	switch kind {
	case core.IdentToken:
		name = token.Raw
	case core.FunctionToken:
		name = strings.TrimSuffix(token.Raw, "(")
	case core.AtKeywordToken, core.HashToken:
		name = token.Raw[1:]
	default:
		return
	}

	var structured struct {
		Value string `json:"value"`
	}

	err := json.Unmarshal(token.Structured, &structured)
	if err != nil {
		t.Fatal(err)
	}

	if got := core.Unescape(name); got != structured.Value {
		t.Errorf("Unescape(%q) = %q, want %q", name, got, structured.Value)
	}
}

func TestTokenizeErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input string
		want  []core.Error
	}{
		{input: "\"ab\n", want: errors(core.ErrBadString, 0, 3)},
		{input: "'ab\r\n", want: errors(core.ErrBadString, 0, 3)},
		{input: "'ab\rc", want: errors(core.ErrBadString, 0, 3)},
		{input: "'ab\fc", want: errors(core.ErrBadString, 0, 3)},
		{input: "url(a\"b) c", want: errors(core.ErrBadURL, 0, 8)},
		{input: "url(a b) c", want: errors(core.ErrBadURL, 0, 8)},
		{input: "url(a\\\nb) c", want: errors(core.ErrBadURL, 0, 9)},
		{input: "url(a\x01\\)) c", want: errors(core.ErrBadURL, 0, 9)},
		{input: "a \\\n", want: errors(core.ErrInvalidEscape, 2, 3)},
		{input: "a \\\r", want: errors(core.ErrInvalidEscape, 2, 3)},
		{input: "a \\\f", want: errors(core.ErrInvalidEscape, 2, 3)},
		{input: "a /* b", want: errors(core.ErrUnclosedComment, 2, 6)},
		{input: "a /* b */ /*", want: errors(core.ErrUnclosedComment, 10, 12)},
		{input: "a\\", want: errors(core.ErrUnclosedEscape, 1, 2)},
		{input: "#\\", want: errors(core.ErrUnclosedEscape, 1, 2)},
		{input: "'ab", want: errors(core.ErrUnclosedString, 0, 3)},
		{input: "'ab\\", want: errors(core.ErrUnclosedString, 0, 4)},
		{input: "url(a", want: errors(core.ErrUnclosedURL, 0, 5)},
		{input: "url( a ", want: errors(core.ErrUnclosedURL, 0, 7)},
		{
			input: "url(a\\",
			want: []core.Error{
				{Span: core.Span{Start: 0, End: 6}, Code: core.ErrUnclosedURL},
				{Span: core.Span{Start: 5, End: 6}, Code: core.ErrUnclosedEscape},
			},
		},
		{
			input: "url(a'\\",
			want: []core.Error{
				{Span: core.Span{Start: 0, End: 7}, Code: core.ErrBadURL},
				{Span: core.Span{Start: 6, End: 7}, Code: core.ErrUnclosedEscape},
			},
		},
		{input: "a { b: url(c) \"d\\\ne\" }"},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			t.Parallel()

			_, got := core.Tokenize(test.input, core.Span{Start: 0, End: len(test.input)}, nil)
			if !slices.Equal(got, test.want) {
				t.Errorf("Tokenize(%q) errors\n got %v\nwant %v", test.input, got, test.want)
			}
		})
	}
}

func errors(code core.ErrorCode, start, end int) []core.Error {
	return []core.Error{{Span: core.Span{Start: start, End: end}, Code: code}}
}

func TestTokenizeOffsets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		source string
		within core.Span
		want   []core.Token
		errors []core.Error
	}{
		{
			name:   "window in the middle of a larger text",
			source: "<style>a{b:c}</style>",
			within: core.Span{Start: 7, End: 13},
			want: []core.Token{
				token(core.IdentToken, 7, 8),
				token(core.OpenCurlyToken, 8, 9),
				token(core.IdentToken, 9, 10),
				token(core.ColonToken, 10, 11),
				token(core.IdentToken, 11, 12),
				token(core.CloseCurlyToken, 12, 13),
			},
		},
		{
			name:   "window ends inside a string",
			source: "x'ab'",
			within: core.Span{Start: 1, End: 4},
			want:   []core.Token{token(core.StringToken, 1, 4)},
			errors: errors(core.ErrUnclosedString, 1, 4),
		},
		{
			name:   "window ends between CR and LF",
			source: "a\r\nb",
			within: core.Span{Start: 0, End: 2},
			want:   []core.Token{token(core.IdentToken, 0, 1), token(core.WhitespaceToken, 1, 2)},
		},
		{
			name:   "window ends inside a multi-byte sequence",
			source: "a\u00e9",
			within: core.Span{Start: 0, End: 2},
			want:   []core.Token{token(core.IdentToken, 0, 2)},
		},
		{
			name:   "BOM at window start",
			source: "x\uFEFFa",
			within: core.Span{Start: 1, End: 5},
			want:   []core.Token{token(core.IdentToken, 4, 5)},
		},
		{
			name:   "BOM elsewhere is an ident code point",
			source: "a\uFEFF \uFEFF",
			within: core.Span{Start: 0, End: 8},
			want: []core.Token{
				token(core.IdentToken, 0, 4),
				token(core.WhitespaceToken, 4, 5),
				token(core.IdentToken, 5, 8),
			},
		},
		{
			name:   "CRLF in a string escape",
			source: "\"a\\\r\nb\"",
			within: core.Span{Start: 0, End: 7},
			want:   []core.Token{token(core.StringToken, 0, 7)},
		},
		{
			name:   "CRLF after a hex escape",
			source: "\\41\r\nb",
			within: core.Span{Start: 0, End: 6},
			want:   []core.Token{token(core.IdentToken, 0, 6)},
		},
		{
			name:   "CRLF in a bad string",
			source: "\"a\r\nb",
			within: core.Span{Start: 0, End: 5},
			want: []core.Token{
				token(core.BadStringToken, 0, 2),
				token(core.WhitespaceToken, 2, 4),
				token(core.IdentToken, 4, 5),
			},
			errors: errors(core.ErrBadString, 0, 2),
		},
		{
			name:   "NUL in an ident",
			source: "a\x00b c",
			within: core.Span{Start: 0, End: 5},
			want: []core.Token{
				token(core.IdentToken, 0, 3),
				token(core.WhitespaceToken, 3, 4),
				token(core.IdentToken, 4, 5),
			},
		},
		{
			name:   "invalid UTF-8",
			source: "a\xffb \xc3 \xed\xa0\x80",
			within: core.Span{Start: 0, End: 9},
			want: []core.Token{
				token(core.IdentToken, 0, 3),
				token(core.WhitespaceToken, 3, 4),
				token(core.IdentToken, 4, 5),
				token(core.WhitespaceToken, 5, 6),
				token(core.IdentToken, 6, 9),
			},
		},
		{
			name:   "non-ASCII code points outside the ident ranges are delims",
			source: "§×a",
			within: core.Span{Start: 0, End: 5},
			want: []core.Token{
				token(core.DelimToken, 0, 2),
				token(core.DelimToken, 2, 4),
				token(core.IdentToken, 4, 5),
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			tokens, errs := core.Tokenize(test.source, test.within, nil)
			if !slices.Equal(tokens, test.want) {
				t.Errorf("Tokenize(%q, %v)\n got %v\nwant %v", test.source, test.within, tokens,
					test.want)
			}

			if !slices.Equal(errs, test.errors) {
				t.Errorf("Tokenize(%q, %v) errors\n got %v\nwant %v", test.source, test.within,
					errs, test.errors)
			}
		})
	}
}

func TestTokenizeDialectOptions(t *testing.T) {
	t.Parallel()

	sass := &core.Dialect{
		LineComments:  true,
		Interpolation: true,
		Variables:     true,
		URLFunctions:  true,
	}
	plain := *sass
	plain.AtRules = func(name string) core.AtRule {
		return core.AtRule{PlainStrings: name == "a"}
	}

	tests := []struct {
		dialect *core.Dialect
		source  string
		want    string
		errors  []core.Error
	}{
		{source: "a // b c", want: `ident"a" | whitespace | delim"/" | delim"/" | whitespace | ` +
			`ident"b" | whitespace | ident"c"`},
		{dialect: sass, source: "a // b\nc", want: `ident"a" | whitespace | line-comment"// b" | ` +
			`whitespace | ident"c"`},
		{dialect: sass, source: `"a//b" url(c//d)`, want: `string"\"a//b\"" | whitespace | ` +
			`url"url(c//d)"`},
		{
			dialect: sass,
			source:  "{--x: a // b; c: d // e\n}",
			want: `{ | ident"--x" | colon | whitespace | ident"a" | whitespace | delim"/" | delim"/" | ` +
				`whitespace | ident"b" | semicolon | whitespace | ident"c" | colon | whitespace | ` +
				`ident"d" | whitespace | line-comment"// e" | whitespace | }`,
		},
		{
			dialect: sass,
			source:  "--#{$a} : (b // c) #{d // e\n} // f",
			want: `ident"--" | interpolation | variable"$a" | } | whitespace | colon | whitespace | ( | ` +
				`ident"b" | whitespace | delim"/" | delim"/" | whitespace | ident"c" | ) | whitespace | ` +
				`interpolation | ident"d" | whitespace | line-comment"// e" | whitespace | } | ` +
				`whitespace | delim"/" | delim"/" | whitespace | ident"f"`,
		},
		{
			dialect: sass,
			source:  "a: #{--x: b // c\n}",
			want: `ident"a" | colon | whitespace | interpolation | ident"--x" | colon | whitespace | ` +
				`ident"b" | whitespace | line-comment"// c" | whitespace | }`,
		},
		{dialect: sass, source: `#{a}-b "c#{"}"}d"`, want: `interpolation | ident"a" | } | ` +
			`ident"-b" | whitespace | string"\"c#{\"}\"}d\""`},
		{dialect: sass, source: "url(#{a}/b) url($c) url(d e)", want: `url"url(#{a}/b)" | ` +
			`whitespace | function"url(" | variable"$c" | ) | whitespace | function"url(" | ` +
			`ident"d" | whitespace | ident"e" | )`},
		{dialect: sass, source: "$a-b ns.$c $1 $", want: `variable"$a-b" | whitespace | ` +
			`ident"ns" | delim"." | variable"$c" | whitespace | delim"$" | number"1" | whitespace | ` +
			`delim"$"`},
		{
			dialect: sass,
			source:  `"a#{b`,
			want:    `string"\"a#{b"`,
			errors: []core.Error{
				{Span: core.Span{Start: 2, End: 4}, Code: core.ErrUnclosedInterpolation},
			},
		},
		{
			dialect: &plain,
			source:  `@a "b#{", (c, "d#{e}") "f#{g}";`,
			want: `at-keyword | whitespace | string"\"b#{\"" | comma | whitespace | ( | ident"c" | ` +
				`comma | whitespace | string"\"d#{e}\"" | ) | whitespace | string"\"f#{g}\"" | semicolon`,
		},
	}

	for _, test := range tests {
		t.Run(test.source, func(t *testing.T) {
			t.Parallel()

			tokens, errs := core.Tokenize(test.source,
				core.Span{Start: 0, End: len(test.source)}, test.dialect)
			if got := describe(test.source, tokens); got != test.want {
				t.Errorf("Tokenize(%q)\n got %s\nwant %s", test.source, got, test.want)
			}

			if !slices.Equal(errs, test.errors) {
				t.Errorf("Tokenize(%q) errors\n got %v\nwant %v", test.source, errs, test.errors)
			}
		})
	}
}

func describe(source string, tokens []core.Token) string {
	described := make([]string, len(tokens))

	for index, token := range tokens {
		described[index] = token.Kind.String()

		switch token.Kind {
		case core.IdentToken, core.FunctionToken, core.StringToken, core.URLToken,
			core.DelimToken, core.NumberToken, core.LineCommentToken, core.VariableToken:
			described[index] += strconv.Quote(source[token.Start:token.End])
		default:
		}
	}

	return strings.Join(described, " | ")
}

func token(kind core.TokenKind, start, end int) core.Token {
	return core.Token{Span: core.Span{Start: start, End: end}, Kind: kind}
}

func TestUnescape(t *testing.T) {
	t.Parallel()

	tests := []struct {
		text string
		want string
	}{
		{text: "color", want: "color"},
		{text: "\\41 b", want: "Ab"},
		{text: "\\31 23", want: "123"},
		{text: "\\000041x", want: "Ax"},
		{text: "\\41\r\nb", want: "Ab"},
		{text: "a\\.b", want: "a.b"},
		{text: "\\0", want: "\uFFFD"},
		{text: "\\D800", want: "\uFFFD"},
		{text: "\\110000", want: "\uFFFD"},
		{text: "\\10FFFF", want: "\U0010FFFF"},
		{text: "a\\", want: "a\uFFFD"},
		{text: "a\x00b", want: "a\uFFFDb"},
		{text: "a\xffb", want: "a\uFFFDb"},
		{text: "\\\x00", want: "\uFFFD"},
	}

	for _, test := range tests {
		if got := core.Unescape(test.text); got != test.want {
			t.Errorf("Unescape(%q) = %q, want %q", test.text, got, test.want)
		}
	}
}

//nolint:paralleltest // testing.AllocsPerRun panics in a parallel test
func TestUnescapeWithoutEscapesDoesNotAllocate(t *testing.T) {
	allocations := testing.AllocsPerRun(100, func() {
		core.Unescape("main-color")
		core.Unescape("caf\u00e9-\u4e2d")
	})
	if allocations != 0 {
		t.Errorf("Unescape of text without escapes allocates %v times, want 0", allocations)
	}
}

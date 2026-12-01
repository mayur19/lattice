// Package script implements the Lattice load-script language (SPEC §6):
// lexer, parser and the executor that builds a model.
package script

import (
	"fmt"
	"strings"
	"unicode"
)

// Kind is a token kind.
type Kind int

// Token kinds.
const (
	EOF    Kind = iota
	Ident       // bare word: LOAD, Customers, Amount
	Name        // [bracketed name] or "double-quoted name"
	String      // 'single-quoted string'
	Number      // 42, 3.5
	Punct       // ( ) , ; : * = <> < <= > >= + - / &
)

// Token is one lexical token.
type Token struct {
	Kind Kind
	Text string // for Name and String, the unquoted content
	Line int
	Col  int
}

func (t Token) String() string {
	switch t.Kind {
	case EOF:
		return "end of script"
	case String:
		return fmt.Sprintf("'%s'", t.Text)
	case Name:
		return fmt.Sprintf("[%s]", t.Text)
	}
	return t.Text
}

// is reports whether t is the keyword kw (case-insensitive) or punctuation p.
func (t Token) is(s string) bool {
	if t.Kind == Ident {
		return strings.EqualFold(t.Text, s)
	}
	return t.Kind == Punct && t.Text == s
}

// Error is a script error with a position.
type Error struct {
	Line, Col int
	Msg       string
}

func (e *Error) Error() string { return fmt.Sprintf("script %d:%d: %s", e.Line, e.Col, e.Msg) }

type lexer struct {
	src       []rune
	pos       int
	line, col int
}

func newLexer(src string) *lexer { return &lexer{src: []rune(src), line: 1, col: 1} }

func (l *lexer) peekRune(off int) rune {
	if l.pos+off < len(l.src) {
		return l.src[l.pos+off]
	}
	return 0
}

func (l *lexer) advance() rune {
	r := l.src[l.pos]
	l.pos++
	if r == '\n' {
		l.line++
		l.col = 1
	} else {
		l.col++
	}
	return r
}

func (l *lexer) errf(line, col int, f string, a ...any) error {
	return &Error{Line: line, Col: col, Msg: fmt.Sprintf(f, a...)}
}

// skip skips white space and comments. REM comments are statements and are
// handled by the parser.
func (l *lexer) skip() error {
	for l.pos < len(l.src) {
		r := l.peekRune(0)
		switch {
		case unicode.IsSpace(r):
			l.advance()
		case r == '/' && l.peekRune(1) == '/':
			for l.pos < len(l.src) && l.peekRune(0) != '\n' {
				l.advance()
			}
		case r == '/' && l.peekRune(1) == '*':
			line, col := l.line, l.col
			l.advance()
			l.advance()
			for {
				if l.pos >= len(l.src) {
					return l.errf(line, col, "unterminated comment")
				}
				if l.peekRune(0) == '*' && l.peekRune(1) == '/' {
					l.advance()
					l.advance()
					break
				}
				l.advance()
			}
		default:
			return nil
		}
	}
	return nil
}

// next returns the next token.
func (l *lexer) next() (Token, error) {
	if err := l.skip(); err != nil {
		return Token{}, err
	}
	line, col := l.line, l.col
	if l.pos >= len(l.src) {
		return Token{Kind: EOF, Line: line, Col: col}, nil
	}
	r := l.peekRune(0)
	switch {
	case unicode.IsLetter(r) || r == '_' || r == '$' || r == '@':
		var b strings.Builder
		for l.pos < len(l.src) {
			c := l.peekRune(0)
			if !(unicode.IsLetter(c) || unicode.IsDigit(c) || c == '_' || c == '.' || c == '$' || c == '@' || c == '#') {
				break
			}
			b.WriteRune(l.advance())
		}
		return Token{Kind: Ident, Text: b.String(), Line: line, Col: col}, nil
	case unicode.IsDigit(r) || (r == '.' && unicode.IsDigit(l.peekRune(1))):
		var b strings.Builder
		for l.pos < len(l.src) && (unicode.IsDigit(l.peekRune(0)) || l.peekRune(0) == '.') {
			b.WriteRune(l.advance())
		}
		if c := l.peekRune(0); c == 'e' || c == 'E' {
			b.WriteRune(l.advance())
			if c := l.peekRune(0); c == '+' || c == '-' {
				b.WriteRune(l.advance())
			}
			for l.pos < len(l.src) && unicode.IsDigit(l.peekRune(0)) {
				b.WriteRune(l.advance())
			}
		}
		return Token{Kind: Number, Text: b.String(), Line: line, Col: col}, nil
	case r == '\'':
		s, err := l.quoted('\'', line, col)
		return Token{Kind: String, Text: s, Line: line, Col: col}, err
	case r == '"':
		s, err := l.quoted('"', line, col)
		return Token{Kind: Name, Text: s, Line: line, Col: col}, err
	case r == '[':
		l.advance()
		var b strings.Builder
		for {
			if l.pos >= len(l.src) {
				return Token{}, l.errf(line, col, "unterminated [name]")
			}
			c := l.advance()
			if c == ']' {
				break
			}
			b.WriteRune(c)
		}
		return Token{Kind: Name, Text: b.String(), Line: line, Col: col}, nil
	}
	l.advance()
	two := string(r) + string(l.peekRune(0))
	if two == "<>" || two == "<=" || two == ">=" {
		l.advance()
		return Token{Kind: Punct, Text: two, Line: line, Col: col}, nil
	}
	if strings.ContainsRune("(),;:*=<>+-/&", r) {
		return Token{Kind: Punct, Text: string(r), Line: line, Col: col}, nil
	}
	return Token{}, l.errf(line, col, "unexpected character %q", r)
}

// quoted reads a quoted string; a doubled quote stands for one quote.
func (l *lexer) quoted(q rune, line, col int) (string, error) {
	l.advance()
	var b strings.Builder
	for {
		if l.pos >= len(l.src) {
			return "", l.errf(line, col, "unterminated string")
		}
		c := l.advance()
		if c == q {
			if l.peekRune(0) == q {
				b.WriteRune(l.advance())
				continue
			}
			return b.String(), nil
		}
		b.WriteRune(c)
	}
}

// rawBlock reads the body of an INLINE [ ... ] block verbatim. The opening
// bracket must be the next non-space character; the block ends at the first
// ']' (SPEC §6.4.3).
func (l *lexer) rawBlock() (string, error) {
	if err := l.skip(); err != nil {
		return "", err
	}
	line, col := l.line, l.col
	if l.peekRune(0) != '[' {
		return "", l.errf(line, col, "expected [ after INLINE")
	}
	l.advance()
	var b strings.Builder
	for {
		if l.pos >= len(l.src) {
			return "", l.errf(line, col, "unterminated INLINE block")
		}
		c := l.advance()
		if c == ']' {
			return b.String(), nil
		}
		b.WriteRune(c)
	}
}

// skipStatement skips to just past the next ';' (used for REM).
func (l *lexer) skipStatement() {
	for l.pos < len(l.src) {
		if l.advance() == ';' {
			return
		}
	}
}

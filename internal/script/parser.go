package script

import (
	"strings"

	"lattice/internal/notimpl"
)

// Script is a parsed load script.
type Script struct {
	Loads []*Load
}

// Load is one LOAD statement (SPEC §6.4).
type Load struct {
	Label  string      // table name from "Label:"; empty if none
	Star   bool        // LOAD *
	Fields []FieldItem // when not Star
	File   string      // FROM source; empty for INLINE
	Format Format
	Inline string // INLINE body
	Where  Expr   // nil if none
	Line   int
}

// FieldItem is one item of a field list.
type FieldItem struct {
	Source string // source field name
	As     string // output name; equals Source when no AS
}

// Format holds file format options (SPEC §6.4.2).
type Format struct {
	Header    bool
	Delimiter rune
}

// Expr is a WHERE expression node.
type Expr interface{ expr() }

// FieldRef refers to a source field.
type FieldRef struct{ Name string }

// Literal is a number or string literal.
type Literal struct {
	Text  string
	IsNum bool
}

// Binary is a comparison or logical operation.
type Binary struct {
	Op   string // = <> < <= > >= AND OR
	L, R Expr
}

// Not negates its operand.
type Not struct{ X Expr }

func (FieldRef) expr() {}
func (Literal) expr()  {}
func (Binary) expr()   {}
func (Not) expr()      {}

// statement keywords that are specified but not implemented, with tasks.
var pending = map[string][2]string{
	"LET":           {"LT-221", "LET variables"},
	"SET":           {"LT-221", "SET variables"},
	"IF":            {"LT-224", "IF control statements"},
	"FOR":           {"LT-225", "FOR loops"},
	"DO":            {"LT-225", "DO loops"},
	"SUB":           {"LT-226", "SUB definitions"},
	"CALL":          {"LT-226", "CALL statements"},
	"STORE":         {"LT-241", "STORE into snapshot files"},
	"DROP":          {"LT-216", "DROP TABLE / DROP FIELD"},
	"RENAME":        {"LT-217", "RENAME TABLE / RENAME FIELD"},
	"QUALIFY":       {"LT-218", "QUALIFY"},
	"UNQUALIFY":     {"LT-218", "UNQUALIFY"},
	"MAPPING":       {"LT-212", "MAPPING loads"},
	"JOIN":          {"LT-210", "JOIN loads"},
	"LEFT":          {"LT-210", "LEFT JOIN loads"},
	"RIGHT":         {"LT-210", "RIGHT JOIN loads"},
	"INNER":         {"LT-210", "INNER JOIN loads"},
	"OUTER":         {"LT-210", "OUTER JOIN loads"},
	"KEEP":          {"LT-210", "KEEP loads"},
	"CONCATENATE":   {"LT-211", "CONCATENATE loads"},
	"NOCONCATENATE": {"LT-214", "NOCONCATENATE loads"},
	"SQL":           {"LT-247", "database sources"},
	"EXIT":          {"LT-224", "EXIT SCRIPT"},
	"TRACE":         {"LT-227", "TRACE"},
}

type parser struct {
	lx  *lexer
	tok Token
}

// Parse parses a script.
func Parse(src string) (*Script, error) {
	p := &parser{lx: newLexer(src)}
	if err := p.advance(); err != nil {
		return nil, err
	}
	s := &Script{}
	for p.tok.Kind != EOF {
		if p.tok.is(";") {
			if err := p.advance(); err != nil {
				return nil, err
			}
			continue
		}
		if p.tok.is("REM") {
			p.lx.skipStatement()
			if err := p.advance(); err != nil {
				return nil, err
			}
			continue
		}
		ld, err := p.statement()
		if err != nil {
			return nil, err
		}
		s.Loads = append(s.Loads, ld)
	}
	return s, nil
}

func (p *parser) advance() error {
	t, err := p.lx.next()
	if err != nil {
		return err
	}
	p.tok = t
	return nil
}

func (p *parser) errf(f string, a ...any) error {
	return p.lx.errf(p.tok.Line, p.tok.Col, f, a...)
}

func (p *parser) expect(s string) error {
	if !p.tok.is(s) {
		return p.errf("expected %s, found %s", s, p.tok)
	}
	return p.advance()
}

// statement parses [Label:] LOAD ... ;
func (p *parser) statement() (*Load, error) {
	ld := &Load{Line: p.tok.Line, Format: Format{Header: true, Delimiter: ','}}
	if p.tok.Kind == Ident || p.tok.Kind == Name {
		// A label is a name followed by ':'. Peek by saving lexer state.
		save, saveTok := *p.lx, p.tok
		if err := p.advance(); err != nil {
			return nil, err
		}
		if p.tok.is(":") {
			ld.Label = saveTok.Text
			if err := p.advance(); err != nil {
				return nil, err
			}
		} else {
			*p.lx, p.tok = save, saveTok
		}
	}
	if p.tok.Kind == Ident {
		if t, ok := pending[strings.ToUpper(p.tok.Text)]; ok {
			return nil, notimpl.New(t[0], t[1])
		}
	}
	if !p.tok.is("LOAD") {
		return nil, p.errf("expected LOAD, found %s", p.tok)
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.tok.is("DISTINCT") {
		return nil, notimpl.New("LT-206", "LOAD DISTINCT")
	}
	if err := p.fieldList(ld); err != nil {
		return nil, err
	}
	switch {
	case p.tok.is("FROM"):
		if err := p.advance(); err != nil {
			return nil, err
		}
		if p.tok.Kind != String && p.tok.Kind != Name {
			return nil, p.errf("expected file name after FROM, found %s", p.tok)
		}
		ld.File = p.tok.Text
		if err := p.advance(); err != nil {
			return nil, err
		}
		if p.tok.is("(") {
			if err := p.format(ld); err != nil {
				return nil, err
			}
		}
	case p.tok.is("INLINE"):
		body, err := p.lx.rawBlock()
		if err != nil {
			return nil, err
		}
		ld.Inline = body
		if err := p.advance(); err != nil {
			return nil, err
		}
		if p.tok.is("(") {
			if err := p.format(ld); err != nil {
				return nil, err
			}
		}
	case p.tok.is("RESIDENT"):
		return nil, notimpl.New("LT-209", "RESIDENT loads")
	case p.tok.is("AUTOGENERATE"):
		return nil, notimpl.New("LT-215", "AUTOGENERATE loads")
	default:
		return nil, p.errf("expected FROM, INLINE or RESIDENT, found %s", p.tok)
	}
	if p.tok.is("WHERE") {
		if err := p.advance(); err != nil {
			return nil, err
		}
		e, err := p.orExpr()
		if err != nil {
			return nil, err
		}
		ld.Where = e
	}
	if p.tok.is("GROUP") {
		return nil, notimpl.New("LT-207", "GROUP BY in LOAD")
	}
	if p.tok.is("ORDER") {
		return nil, notimpl.New("LT-208", "ORDER BY in LOAD")
	}
	if p.tok.Kind != EOF {
		if err := p.expect(";"); err != nil {
			return nil, err
		}
	}
	return ld, nil
}

func (p *parser) fieldList(ld *Load) error {
	if p.tok.is("*") {
		ld.Star = true
		return p.advance()
	}
	for {
		if p.tok.Kind != Ident && p.tok.Kind != Name {
			return notimpl.New("LT-205", "expressions in field lists (found "+p.tok.String()+")")
		}
		item := FieldItem{Source: p.tok.Text, As: p.tok.Text}
		if err := p.advance(); err != nil {
			return err
		}
		if p.tok.is("(") || (p.tok.Kind == Punct && strings.Contains("+-*/&", p.tok.Text)) {
			return notimpl.New("LT-205", "expressions in field lists")
		}
		if p.tok.is("AS") {
			if err := p.advance(); err != nil {
				return err
			}
			if p.tok.Kind != Ident && p.tok.Kind != Name {
				return p.errf("expected name after AS, found %s", p.tok)
			}
			item.As = p.tok.Text
			if err := p.advance(); err != nil {
				return err
			}
		}
		ld.Fields = append(ld.Fields, item)
		if !p.tok.is(",") {
			return nil
		}
		if err := p.advance(); err != nil {
			return err
		}
	}
}

// format parses ( option, ... ). Supported: csv, txt, header, noheader,
// delimiter is 'x'.
func (p *parser) format(ld *Load) error {
	if err := p.advance(); err != nil {
		return err
	}
	for !p.tok.is(")") {
		switch {
		case p.tok.is("csv"), p.tok.is("txt"):
		case p.tok.is("header"):
			ld.Format.Header = true
		case p.tok.is("noheader"):
			ld.Format.Header = false
		case p.tok.is("delimiter"):
			if err := p.advance(); err != nil {
				return err
			}
			if err := p.expect("is"); err != nil {
				return err
			}
			if p.tok.Kind != String || len([]rune(p.tok.Text)) != 1 {
				return p.errf("delimiter must be a one-character string")
			}
			ld.Format.Delimiter = []rune(p.tok.Text)[0]
		case p.tok.is("snapshot"):
			return notimpl.New("LT-242", "loading snapshot files")
		default:
			return p.errf("unknown format option %s", p.tok)
		}
		if err := p.advance(); err != nil {
			return err
		}
		if p.tok.is(",") {
			if err := p.advance(); err != nil {
				return err
			}
		} else if !p.tok.is(")") {
			return p.errf("expected , or ) in format, found %s", p.tok)
		}
	}
	return p.advance()
}

func (p *parser) orExpr() (Expr, error) {
	l, err := p.andExpr()
	if err != nil {
		return nil, err
	}
	for p.tok.is("OR") {
		if err := p.advance(); err != nil {
			return nil, err
		}
		r, err := p.andExpr()
		if err != nil {
			return nil, err
		}
		l = Binary{Op: "OR", L: l, R: r}
	}
	return l, nil
}

func (p *parser) andExpr() (Expr, error) {
	l, err := p.notExpr()
	if err != nil {
		return nil, err
	}
	for p.tok.is("AND") {
		if err := p.advance(); err != nil {
			return nil, err
		}
		r, err := p.notExpr()
		if err != nil {
			return nil, err
		}
		l = Binary{Op: "AND", L: l, R: r}
	}
	return l, nil
}

func (p *parser) notExpr() (Expr, error) {
	if p.tok.is("NOT") {
		if err := p.advance(); err != nil {
			return nil, err
		}
		x, err := p.notExpr()
		if err != nil {
			return nil, err
		}
		return Not{X: x}, nil
	}
	return p.comparison()
}

func (p *parser) comparison() (Expr, error) {
	l, err := p.operand()
	if err != nil {
		return nil, err
	}
	switch l.(type) {
	case Binary, Not:
		return l, nil // a parenthesised condition
	}
	for _, op := range []string{"=", "<>", "<=", ">=", "<", ">"} {
		if p.tok.is(op) {
			if err := p.advance(); err != nil {
				return nil, err
			}
			r, err := p.operand()
			if err != nil {
				return nil, err
			}
			return Binary{Op: op, L: l, R: r}, nil
		}
	}
	return nil, p.errf("expected comparison operator, found %s", p.tok)
}

func (p *parser) operand() (Expr, error) {
	t := p.tok
	switch {
	case t.is("("):
		if err := p.advance(); err != nil {
			return nil, err
		}
		e, err := p.orExpr()
		if err != nil {
			return nil, err
		}
		return e, p.expect(")")
	case t.is("-"):
		if err := p.advance(); err != nil {
			return nil, err
		}
		if p.tok.Kind != Number {
			return nil, notimpl.New("LT-205", "arithmetic in expressions")
		}
		lit := Literal{Text: "-" + p.tok.Text, IsNum: true}
		return lit, p.advance()
	case t.Kind == Number:
		return Literal{Text: t.Text, IsNum: true}, p.advance()
	case t.Kind == String:
		return Literal{Text: t.Text}, p.advance()
	case t.Kind == Ident || t.Kind == Name:
		if err := p.advance(); err != nil {
			return nil, err
		}
		if p.tok.is("(") {
			return nil, notimpl.New("LT-205", "function calls in expressions")
		}
		return FieldRef{Name: t.Text}, nil
	}
	return nil, p.errf("expected a field, number or string, found %s", t)
}

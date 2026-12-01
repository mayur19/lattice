package script

import (
	"encoding/csv"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	"lattice/internal/model"
	"lattice/internal/value"
)

// Run parses and executes src, reading FROM files from fsys. The result is
// a model that has passed Model.Check (SPEC §6.6).
func Run(src string, fsys fs.FS) (*model.Model, error) {
	s, err := Parse(src)
	if err != nil {
		return nil, err
	}
	return Exec(s, fsys)
}

// Exec executes a parsed script.
func Exec(s *Script, fsys fs.FS) (*model.Model, error) {
	m := model.New()
	for i, ld := range s.Loads {
		if err := execLoad(m, ld, fsys, i+1); err != nil {
			return nil, err
		}
	}
	if err := m.Check(); err != nil {
		return nil, err
	}
	return m, nil
}

// source is a table read from a file or INLINE block.
type source struct {
	header []string
	rows   [][]string
}

func execLoad(m *model.Model, ld *Load, fsys fs.FS, n int) error {
	src, err := readSource(ld, fsys)
	if err != nil {
		return fmt.Errorf("line %d: %w", ld.Line, err)
	}
	col := map[string]int{}
	for i, h := range src.header {
		if _, dup := col[h]; dup {
			return fmt.Errorf("line %d: source has two columns named %q", ld.Line, h)
		}
		col[h] = i
	}

	items := ld.Fields
	if ld.Star {
		items = nil
		for _, h := range src.header {
			items = append(items, FieldItem{Source: h, As: h})
		}
	}
	idx := make([]int, len(items))
	names := make([]string, len(items))
	for i, it := range items {
		c, ok := col[it.Source]
		if !ok {
			return fmt.Errorf("line %d: field %q not found in source", ld.Line, it.Source)
		}
		idx[i], names[i] = c, it.As
	}

	name := ld.Label
	if name == "" {
		name = defaultName(ld, n)
	}
	b, err := m.NewTable(name, names)
	if err != nil {
		return err
	}
	row := make([]value.Value, len(items))
	for ri, rec := range src.rows {
		if ld.Where != nil {
			keep, err := cond(ld.Where, rec, col)
			if err != nil {
				return fmt.Errorf("line %d, row %d: %w", ld.Line, ri+1, err)
			}
			if !keep {
				continue
			}
		}
		for i, c := range idx {
			row[i] = value.Parse(rec[c])
		}
		if err := b.Add(row); err != nil {
			return err
		}
	}
	b.Finish()
	return nil
}

func defaultName(ld *Load, n int) string {
	if ld.File != "" {
		base := path.Base(ld.File)
		return strings.TrimSuffix(base, path.Ext(base))
	}
	return fmt.Sprintf("Table%d", n)
}

func readSource(ld *Load, fsys fs.FS) (*source, error) {
	var r io.Reader
	if ld.File != "" {
		if fsys == nil {
			return nil, fmt.Errorf("no file system to read %s", ld.File)
		}
		f, err := fsys.Open(ld.File)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		r = f
	} else {
		r = strings.NewReader(strings.TrimSpace(ld.Inline))
	}
	cr := csv.NewReader(r)
	cr.Comma = ld.Format.Delimiter
	cr.TrimLeadingSpace = true
	recs, err := cr.ReadAll()
	if err != nil {
		return nil, err
	}
	src := &source{}
	if len(recs) == 0 {
		return nil, fmt.Errorf("source is empty")
	}
	for i := range recs {
		for j := range recs[i] {
			recs[i][j] = strings.TrimSpace(recs[i][j])
		}
	}
	if ld.Format.Header {
		src.header, src.rows = recs[0], recs[1:]
	} else {
		for i := range recs[0] {
			src.header = append(src.header, fmt.Sprintf("@%d", i+1))
		}
		src.rows = recs
	}
	return src, nil
}

// cond evaluates a WHERE expression against one source record.
func cond(e Expr, rec []string, col map[string]int) (bool, error) {
	switch x := e.(type) {
	case Binary:
		switch x.Op {
		case "AND", "OR":
			l, err := cond(x.L, rec, col)
			if err != nil {
				return false, err
			}
			if x.Op == "AND" && !l || x.Op == "OR" && l {
				return l, nil
			}
			return cond(x.R, rec, col)
		}
		l, err := operand(x.L, rec, col)
		if err != nil {
			return false, err
		}
		r, err := operand(x.R, rec, col)
		if err != nil {
			return false, err
		}
		c := value.Compare(l, r)
		switch x.Op {
		case "=":
			return c == 0, nil
		case "<>":
			return c != 0, nil
		case "<":
			return c < 0, nil
		case "<=":
			return c <= 0, nil
		case ">":
			return c > 0, nil
		case ">=":
			return c >= 0, nil
		}
	case Not:
		v, err := cond(x.X, rec, col)
		return !v, err
	}
	return false, fmt.Errorf("expression is not a condition")
}

func operand(e Expr, rec []string, col map[string]int) (value.Value, error) {
	switch x := e.(type) {
	case FieldRef:
		c, ok := col[x.Name]
		if !ok {
			return value.Value{}, fmt.Errorf("unknown field %q in WHERE", x.Name)
		}
		return value.Parse(rec[c]), nil
	case Literal:
		if x.IsNum {
			return value.Parse(x.Text), nil
		}
		return value.Text(x.Text), nil
	}
	return value.Value{}, fmt.Errorf("conditions cannot be compared")
}

// Package value defines the dual text/number values stored in symbol tables
// (SPEC §3.2).
package value

import (
	"math"
	"strconv"
	"strings"
)

// Value is one distinct field value. Every value has a text form; values
// that parse as numbers also carry a number. Two values are the same symbol
// when their keys are equal (see Key).
type Value struct {
	Text  string
	Num   float64
	IsNum bool
}

// Text returns a text-only value.
func Text(s string) Value { return Value{Text: s} }

// Number returns a numeric value whose text is the shortest decimal form.
func Number(f float64) Value {
	return Value{Text: strconv.FormatFloat(f, 'f', -1, 64), Num: f, IsNum: true}
}

// Parse interprets raw input text. Text that is a finite decimal number
// (optionally signed, with an optional fraction and exponent) becomes a
// numeric value that keeps the original text; anything else is text.
// Leading and trailing spaces are not trimmed here; loaders decide that.
func Parse(s string) Value {
	if s == "" {
		return Value{}
	}
	if !looksNumeric(s) {
		return Value{Text: s}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
		return Value{Text: s}
	}
	return Value{Text: s, Num: f, IsNum: true}
}

func looksNumeric(s string) bool {
	// Reject forms strconv accepts but data files should not: hex, "inf",
	// "nan", underscores, leading '+'.
	if strings.ContainsAny(s, "_xXiInN") || s[0] == '+' {
		return false
	}
	c := s[0]
	return c == '-' || c == '.' || (c >= '0' && c <= '9')
}

// Key returns the identity of the value in a symbol table. Numbers are
// identified by their numeric value, so "1", "1.0" and "01" are one symbol
// whose text is the first form loaded (SPEC §3.2.3).
func (v Value) Key() string {
	if v.IsNum {
		return "n" + strconv.FormatFloat(v.Num, 'g', -1, 64)
	}
	return "s" + v.Text
}

// Less orders values for display: numbers ascending first, then text in
// byte order (SPEC §3.2.4).
func Less(a, b Value) bool {
	switch {
	case a.IsNum && b.IsNum:
		if a.Num != b.Num {
			return a.Num < b.Num
		}
		return a.Text < b.Text
	case a.IsNum:
		return true
	case b.IsNum:
		return false
	default:
		return a.Text < b.Text
	}
}

// Compare returns -1, 0 or +1 comparing a and b for WHERE clauses: numeric
// comparison when both are numbers, otherwise text comparison.
func Compare(a, b Value) int {
	if a.IsNum && b.IsNum {
		switch {
		case a.Num < b.Num:
			return -1
		case a.Num > b.Num:
			return 1
		}
		return 0
	}
	return strings.Compare(a.Text, b.Text)
}

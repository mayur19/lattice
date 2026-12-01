package value

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		in    string
		isNum bool
		num   float64
	}{
		{"42", true, 42}, {"-3.5", true, -3.5}, {"03", true, 3}, {"1e3", true, 1000}, {".5", true, 0.5},
		{"abc", false, 0}, {"", false, 0}, {"+1", false, 0}, {"0x1F", false, 0}, {"inf", false, 0},
		{"NaN", false, 0}, {"1_000", false, 0}, {"-", false, 0}, {"12abc", false, 0},
	}
	for _, c := range cases {
		v := Parse(c.in)
		if v.IsNum != c.isNum || (c.isNum && v.Num != c.num) || v.Text != c.in {
			t.Errorf("Parse(%q) = %+v", c.in, v)
		}
	}
}

func TestKeyIdentity(t *testing.T) {
	if Parse("1").Key() != Parse("1.0").Key() || Parse("03").Key() != Parse("3").Key() {
		t.Error("numerically equal values must share a key")
	}
	if Parse("1").Key() == Text("1").Key() {
		t.Error("text '1' and number 1 must differ")
	}
}

func TestLessAndCompare(t *testing.T) {
	if !Less(Number(2), Number(10)) || !Less(Number(99), Text("a")) || Less(Text("b"), Text("a")) {
		t.Error("ordering wrong")
	}
	if Compare(Number(2), Number(10)) != -1 || Compare(Text("2"), Text("10")) != 1 || Compare(Text("x"), Text("x")) != 0 {
		t.Error("compare wrong")
	}
}

package revision

import (
	"math"
	"strings"
	"testing"
)

// RFC 8785 §3.2.2 example.
func TestCanonicalizeRFCExample(t *testing.T) {
	in := `{"numbers":[333333333.33333329,1E30,4.50,2e-3,0.000000000000000000000000001],` +
		`"string":"\u20ac$\u000F\u000aA'\u0042\u0022\u005c\\\"\/","literals":[null,true,false]}`
	want := `{"literals":[null,true,false],"numbers":[333333333.3333333,1e+30,4.5,0.002,1e-27],` +
		`"string":"€$\u000f\nA'B\"\\\\\"/"}`
	v, err := ParseJSON([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Canonicalize(v)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

// RFC 8785 Appendix B number samples.
func TestCanonicalNumbers(t *testing.T) {
	cases := []struct {
		bits uint64
		want string
	}{
		{0x0000000000000000, "0"},
		{0x8000000000000000, "0"},
		{0x0000000000000001, "5e-324"},
		{0x8000000000000001, "-5e-324"},
		{0x7fefffffffffffff, "1.7976931348623157e+308"},
		{0xffefffffffffffff, "-1.7976931348623157e+308"},
		{0x4340000000000000, "9007199254740992"},
		{0xc340000000000000, "-9007199254740992"},
		{0x4430000000000000, "295147905179352830000"},
		{0x44b52d02c7e14af5, "9.999999999999997e+22"},
		{0x44b52d02c7e14af6, "1e+23"},
		{0x44b52d02c7e14af7, "1.0000000000000001e+23"},
		{0x444b1ae4d6e2ef4e, "999999999999999700000"},
		{0x444b1ae4d6e2ef4f, "999999999999999900000"},
		{0x444b1ae4d6e2ef50, "1e+21"},
		{0x3eb0c6f7a0b5ed8c, "9.999999999999997e-7"},
		{0x3eb0c6f7a0b5ed8d, "0.000001"},
		{0x41b3de4355555553, "333333333.3333332"},
		{0x41b3de4355555554, "333333333.33333325"},
		{0x41b3de4355555555, "333333333.3333333"},
		{0x41b3de4355555556, "333333333.3333334"},
		{0x41b3de4355555557, "333333333.33333343"},
		{0xbecbf647612f3696, "-0.0000033333333333333333"},
		{0x43143ff3c1cb0959, "1424953923781206.2"},
	}
	for _, c := range cases {
		got, err := Canonicalize(math.Float64frombits(c.bits))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != c.want {
			t.Errorf("%016x: got %s want %s", c.bits, got, c.want)
		}
	}
}

// RFC 8785 §3.2.3: keys sort by UTF-16 code units, so U+1F600 (a surrogate
// pair starting 0xD83D) sorts before U+FB33.
func TestCanonicalKeyOrder(t *testing.T) {
	in := `{"€":"Euro Sign","\r":"Carriage Return","דּ":"Hebrew Letter Dalet With Dagesh",` +
		`"1":"One","😀":"Emoji: Grinning Face","\u0080":"Control","ö":"Latin Small Letter O With Diaeresis"}`
	v, err := ParseJSON([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Canonicalize(v)
	if err != nil {
		t.Fatal(err)
	}
	order := []string{"Carriage Return", "One", "Control", "Latin Small", "Euro Sign", "Emoji", "Hebrew"}
	pos := -1
	for _, o := range order {
		i := strings.Index(string(got), o)
		if i < pos {
			t.Fatalf("%q out of order in %s", o, got)
		}
		pos = i
	}
}

func TestParseJSONRejects(t *testing.T) {
	cases := map[string]string{
		"duplicate key":        `{"a":1,"a":2}`,
		"nested duplicate key": `{"a":{"b":1,"b":1}}`,
		"trailing data":        `{"a":1} {}`,
		"number too large":     `{"a":1e400}`,
		"invalid utf-8":        "{\"a\":\"\xff\"}",
	}
	for name, in := range cases {
		if _, err := ParseJSON([]byte(in)); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestCanonicalizeRejectsStructs(t *testing.T) {
	if _, err := Canonicalize(struct{ A int }{1}); err == nil {
		t.Fatal("want error for struct")
	}
	v, err := ToValue(struct {
		B string `json:"b"`
		A int    `json:"a"`
	}{"x", 1})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := Canonicalize(v)
	if string(got) != `{"a":1,"b":"x"}` {
		t.Fatalf("got %s", got)
	}
}

func TestCanonicalNoHTMLEscaping(t *testing.T) {
	got, err := Canonicalize(map[string]any{"s": "<a href=\"x\">& "})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "{\"s\":\"<a href=\\\"x\\\">& \"}" {
		t.Fatalf("got %s", got)
	}
}

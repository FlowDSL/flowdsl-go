package semver

import "testing"

func TestParse(t *testing.T) {
	good := []string{"0.0.0", "1.2.3", "10.20.30", "1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-0.3.7", "1.0.0-x.7.z.92", "1.0.0+20130313144700", "1.0.0-beta+exp.sha.5114f85"}
	for _, s := range good {
		v, err := Parse(s)
		if err != nil {
			t.Errorf("%s: %v", s, err)
			continue
		}
		if v.String() != s {
			t.Errorf("round trip %s -> %s", s, v)
		}
	}
	bad := []string{"", "1", "1.2", "v1.2.3", "01.2.3", "1.02.3", "1.2.3-", "1.2.3-01", "1.2.3+", "1.2.3.4", "1.2.-3", "1.2.3-a..b"}
	for _, s := range bad {
		if _, err := Parse(s); err == nil {
			t.Errorf("%s: want error", s)
		}
	}
}

func TestComparePrecedence(t *testing.T) {
	// semver.org §11 example, in increasing order.
	order := []string{"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta", "1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0", "1.0.1", "1.1.0", "2.0.0"}
	for i := 1; i < len(order); i++ {
		a, b := MustParse(order[i-1]), MustParse(order[i])
		if Compare(a, b) != -1 || Compare(b, a) != 1 {
			t.Errorf("%s < %s failed", a, b)
		}
	}
	if Compare(MustParse("1.0.0+a"), MustParse("1.0.0+b")) != 0 {
		t.Error("build metadata must not affect precedence")
	}
}

func TestDiff(t *testing.T) {
	cases := []struct {
		a, b string
		want Level
	}{
		{"1.2.3", "1.2.3", LevelNone},
		{"1.2.3", "1.2.4", LevelPatch},
		{"1.2.3", "1.3.0", LevelMinor},
		{"1.2.3", "2.0.0", LevelMajor},
		{"0.1.0", "0.1.1", LevelMinor},
		{"0.1.0", "0.2.0", LevelMajor},
		{"0.0.1", "0.0.2", LevelMajor},
		{"1.2.3", "1.2.3-beta.1", LevelNone},
	}
	for _, c := range cases {
		if got := Diff(MustParse(c.a), MustParse(c.b)); got != c.want {
			t.Errorf("%s -> %s: got %s want %s", c.a, c.b, got, c.want)
		}
	}
}

func TestRange(t *testing.T) {
	cases := []struct {
		r   string
		in  []string
		out []string
	}{
		{"^1.2.3", []string{"1.2.3", "1.9.0"}, []string{"1.2.2", "2.0.0", "2.0.0-beta.1"}},
		{"^0.1.0", []string{"0.1.0", "0.1.9"}, []string{"0.2.0", "0.0.9"}},
		{"^0.0.3", []string{"0.0.3"}, []string{"0.0.4"}},
		{"~1.2.3", []string{"1.2.3", "1.2.9"}, []string{"1.3.0"}},
		{">=0.2.0", []string{"0.2.0", "5.0.0"}, []string{"0.1.9", "0.3.0-rc.1"}},
		{">=0.2.0 <1.0.0", []string{"0.9.9"}, []string{"1.0.0"}},
		{"1.x || 3.x", []string{"1.0.0", "3.4.5"}, []string{"2.0.0"}},
		{"1.2.x", []string{"1.2.0", "1.2.7"}, []string{"1.3.0"}},
		{"*", []string{"0.0.0", "9.9.9"}, []string{"1.0.0-rc.1"}},
		{"1.2.3", []string{"1.2.3"}, []string{"1.2.4"}},
		{">=2.0.0-beta.1", []string{"2.0.0-beta.2", "2.0.0", "2.1.0"}, []string{"2.1.0-beta.1"}},
	}
	for _, c := range cases {
		r, err := ParseRange(c.r)
		if err != nil {
			t.Fatalf("%s: %v", c.r, err)
		}
		for _, s := range c.in {
			if !r.Contains(MustParse(s)) {
				t.Errorf("%s should contain %s", c.r, s)
			}
		}
		for _, s := range c.out {
			if r.Contains(MustParse(s)) {
				t.Errorf("%s should not contain %s", c.r, s)
			}
		}
	}
	for _, bad := range []string{"", "^1.2", ">=", "1.2.3 ||", "~x"} {
		if _, err := ParseRange(bad); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
}

func TestRangeMax(t *testing.T) {
	vs := []Version{MustParse("0.1.0"), MustParse("0.1.3"), MustParse("0.2.0"), MustParse("0.1.4-rc.1")}
	got, ok := MustParseRange("^0.1.0").Max(vs)
	if !ok || got.String() != "0.1.3" {
		t.Fatalf("got %s %v", got, ok)
	}
	if _, ok := MustParseRange("^1.0.0").Max(vs); ok {
		t.Fatal("want none")
	}
}

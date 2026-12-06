package semver

import (
	"fmt"
	"strings"
)

// Range is a parsed version range: comparator sets joined by "||", each set
// a space-separated list of comparators that must all hold.
type Range struct {
	raw  string
	sets [][]comparator
}

type comparator struct {
	op string // "", "=", ">", ">=", "<", "<="
	v  Version
}

// ParseRange parses a range. Supported forms: "1.2.3", "=1.2.3",
// ">1.2.3", ">=1.2.3", "<1.2.3", "<=1.2.3", "^1.2.3", "~1.2.3", "1.x",
// "1.2.x", "*", combinations separated by spaces (AND) and "||" (OR).
func ParseRange(s string) (Range, error) {
	r := Range{raw: s}
	for _, part := range strings.Split(s, "||") {
		fields := strings.Fields(part)
		if len(fields) == 0 {
			return Range{}, fmt.Errorf("semver: range %q: empty comparator set", s)
		}
		var set []comparator
		for _, f := range fields {
			cs, err := parseComparator(f)
			if err != nil {
				return Range{}, fmt.Errorf("semver: range %q: %v", s, err)
			}
			set = append(set, cs...)
		}
		r.sets = append(r.sets, set)
	}
	return r, nil
}

// MustParseRange is ParseRange that panics.
func MustParseRange(s string) Range {
	r, err := ParseRange(s)
	if err != nil {
		panic(err)
	}
	return r
}

func (r Range) String() string { return r.raw }

func parseComparator(f string) ([]comparator, error) {
	if f == "*" || f == "x" || f == "X" {
		return []comparator{{op: ">=", v: Version{}}}, nil
	}
	for _, op := range []string{">=", "<=", ">", "<", "="} {
		if strings.HasPrefix(f, op) {
			v, err := Parse(f[len(op):])
			if err != nil {
				return nil, err
			}
			return []comparator{{op: op, v: v}}, nil
		}
	}
	switch f[0] {
	case '^':
		v, err := Parse(f[1:])
		if err != nil {
			return nil, err
		}
		var upper Version
		switch {
		case v.Major > 0:
			upper = Version{Major: v.Major + 1}
		case v.Minor > 0:
			upper = Version{Minor: v.Minor + 1}
		default:
			upper = Version{Patch: v.Patch + 1}
		}
		return []comparator{{op: ">=", v: v}, {op: "<", v: upper}}, nil
	case '~':
		v, err := Parse(f[1:])
		if err != nil {
			return nil, err
		}
		return []comparator{{op: ">=", v: v}, {op: "<", v: Version{Major: v.Major, Minor: v.Minor + 1}}}, nil
	}
	// X-ranges: "1.x", "1.2.x", "1.*".
	parts := strings.Split(f, ".")
	if len(parts) >= 2 && len(parts) <= 3 && isX(parts[len(parts)-1]) {
		maj, err := parseNum(parts[0])
		if err != nil {
			return nil, err
		}
		if len(parts) == 2 {
			return []comparator{{op: ">=", v: Version{Major: maj}}, {op: "<", v: Version{Major: maj + 1}}}, nil
		}
		if isX(parts[1]) {
			return []comparator{{op: ">=", v: Version{Major: maj}}, {op: "<", v: Version{Major: maj + 1}}}, nil
		}
		mnr, err := parseNum(parts[1])
		if err != nil {
			return nil, err
		}
		return []comparator{{op: ">=", v: Version{Major: maj, Minor: mnr}}, {op: "<", v: Version{Major: maj, Minor: mnr + 1}}}, nil
	}
	v, err := Parse(f)
	if err != nil {
		return nil, err
	}
	return []comparator{{op: "=", v: v}}, nil
}

func isX(s string) bool { return s == "x" || s == "X" || s == "*" }

// Contains reports whether v satisfies the range.
func (r Range) Contains(v Version) bool {
	for _, set := range r.sets {
		if setContains(set, v) {
			return true
		}
	}
	return false
}

func setContains(set []comparator, v Version) bool {
	for _, c := range set {
		if !c.holds(v) {
			return false
		}
	}
	if !v.IsPrerelease() {
		return true
	}
	for _, c := range set {
		if c.v.IsPrerelease() && c.v.Major == v.Major && c.v.Minor == v.Minor && c.v.Patch == v.Patch {
			return true
		}
	}
	return false
}

func (c comparator) holds(v Version) bool {
	cmp := Compare(v, c.v)
	switch c.op {
	case "", "=":
		return cmp == 0
	case ">":
		return cmp > 0
	case ">=":
		return cmp >= 0
	case "<":
		return cmp < 0
	case "<=":
		return cmp <= 0
	}
	return false
}

// Max returns the highest version in vs that satisfies r.
func (r Range) Max(vs []Version) (Version, bool) {
	var best Version
	found := false
	for _, v := range vs {
		if r.Contains(v) && (!found || Compare(v, best) > 0) {
			best, found = v, true
		}
	}
	return best, found
}

// Package semver parses and compares Semantic Versioning 2.0.0 versions and
// evaluates the version ranges FlowDSL documents use to declare node and
// runtime requirements ("^0.1.0", "~1.2.3", ">=0.2.0 <1.0.0", "1.x || 2.x").
//
// Ranges follow the npm/Cargo caret rule: in 0.y.z the y is the breaking
// position, so ^0.2.3 means >=0.2.3 <0.3.0. A pre-release version satisfies
// a range only when a comparator in the same set names a pre-release of the
// same major.minor.patch.
package semver

import (
	"fmt"
	"strconv"
	"strings"
)

// Version is a parsed semantic version.
type Version struct {
	Major, Minor, Patch uint64
	Pre                 []string // dot-separated pre-release identifiers
	Build               string   // build metadata, ignored for precedence
}

// Parse parses a strict semantic version ("1.2.3", "2.0.0-beta.1+sha.5").
// A leading "v" is rejected: FlowDSL fields hold bare versions.
func Parse(s string) (Version, error) {
	var v Version
	rest := s
	if i := strings.IndexByte(rest, '+'); i >= 0 {
		v.Build = rest[i+1:]
		rest = rest[:i]
		if v.Build == "" || !validIdents(v.Build, false) {
			return Version{}, fmt.Errorf("semver: %q: bad build metadata", s)
		}
	}
	if i := strings.IndexByte(rest, '-'); i >= 0 {
		pre := rest[i+1:]
		rest = rest[:i]
		if pre == "" || !validIdents(pre, true) {
			return Version{}, fmt.Errorf("semver: %q: bad pre-release", s)
		}
		v.Pre = strings.Split(pre, ".")
	}
	parts := strings.Split(rest, ".")
	if len(parts) != 3 {
		return Version{}, fmt.Errorf("semver: %q: want MAJOR.MINOR.PATCH", s)
	}
	nums := make([]uint64, 3)
	for i, p := range parts {
		n, err := parseNum(p)
		if err != nil {
			return Version{}, fmt.Errorf("semver: %q: %v", s, err)
		}
		nums[i] = n
	}
	v.Major, v.Minor, v.Patch = nums[0], nums[1], nums[2]
	return v, nil
}

// MustParse is Parse that panics; for constants and tests.
func MustParse(s string) Version {
	v, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return v
}

// Valid reports whether s is a strict semantic version.
func Valid(s string) bool { _, err := Parse(s); return err == nil }

func parseNum(p string) (uint64, error) {
	if p == "" {
		return 0, fmt.Errorf("empty number")
	}
	if len(p) > 1 && p[0] == '0' {
		return 0, fmt.Errorf("leading zero in %q", p)
	}
	for i := 0; i < len(p); i++ {
		if p[i] < '0' || p[i] > '9' {
			return 0, fmt.Errorf("%q is not a number", p)
		}
	}
	return strconv.ParseUint(p, 10, 64)
}

func validIdents(s string, pre bool) bool {
	for _, id := range strings.Split(s, ".") {
		if id == "" {
			return false
		}
		numeric := true
		for i := 0; i < len(id); i++ {
			c := id[i]
			switch {
			case c >= '0' && c <= '9':
			case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '-':
				numeric = false
			default:
				return false
			}
		}
		if pre && numeric && len(id) > 1 && id[0] == '0' {
			return false
		}
	}
	return true
}

func (v Version) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if len(v.Pre) > 0 {
		s += "-" + strings.Join(v.Pre, ".")
	}
	if v.Build != "" {
		s += "+" + v.Build
	}
	return s
}

// IsPrerelease reports whether v has pre-release identifiers.
func (v Version) IsPrerelease() bool { return len(v.Pre) > 0 }

// Compare returns -1, 0 or +1 by semver precedence (build metadata ignored).
func Compare(a, b Version) int {
	for _, d := range [][2]uint64{{a.Major, b.Major}, {a.Minor, b.Minor}, {a.Patch, b.Patch}} {
		if d[0] != d[1] {
			if d[0] < d[1] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(a.Pre) == 0 && len(b.Pre) == 0:
		return 0
	case len(a.Pre) == 0:
		return 1
	case len(b.Pre) == 0:
		return -1
	}
	for i := 0; i < len(a.Pre) && i < len(b.Pre); i++ {
		if c := compareIdent(a.Pre[i], b.Pre[i]); c != 0 {
			return c
		}
	}
	switch {
	case len(a.Pre) < len(b.Pre):
		return -1
	case len(a.Pre) > len(b.Pre):
		return 1
	}
	return 0
}

func compareIdent(a, b string) int {
	an, aerr := strconv.ParseUint(a, 10, 64)
	bn, berr := strconv.ParseUint(b, 10, 64)
	switch {
	case aerr == nil && berr == nil:
		if an < bn {
			return -1
		} else if an > bn {
			return 1
		}
		return 0
	case aerr == nil:
		return -1 // numeric identifiers sort before alphanumeric
	case berr == nil:
		return 1
	}
	return strings.Compare(a, b)
}

// Level is the position a version change moves.
type Level int

const (
	LevelNone  Level = iota // same version (pre-release and build ignored)
	LevelPatch              // only the compatible-fix position moved
	LevelMinor              // the compatible-feature position moved
	LevelMajor              // the breaking position moved
)

func (l Level) String() string {
	return [...]string{"none", "patch", "minor", "major"}[l]
}

// Diff returns the level of the change from a to b, by the caret rule: for
// 1.y.z and above the breaking position is MAJOR; for 0.y.z it is MINOR,
// and for 0.0.z every change is breaking. Diff looks only at which
// position differs, not at the direction; use Compare for ordering.
func Diff(a, b Version) Level {
	switch {
	case a.Major != b.Major:
		return LevelMajor
	case a.Major == 0 && a.Minor != b.Minor:
		return LevelMajor
	case a.Major == 0 && a.Minor == 0 && a.Patch != b.Patch:
		return LevelMajor
	case a.Minor != b.Minor:
		return LevelMinor
	case a.Major == 0 && a.Patch != b.Patch:
		// 0.y.z: z carries both features and fixes.
		return LevelMinor
	case a.Patch != b.Patch:
		return LevelPatch
	}
	return LevelNone
}

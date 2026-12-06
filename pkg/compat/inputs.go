package compat

import (
	"fmt"
	"reflect"

	"github.com/flowdsl/flowdsl-go/pkg/semver"
)

// InputOptions tunes CompareInputs.
type InputOptions struct {
	// Migrated names inputs whose old answers a declared migration turns
	// into valid new answers, so a type or enum change needs no new answer.
	Migrated map[string]bool
}

// CompareInputs compares two input schemas: JSON Schema objects whose
// properties are values a person supplies (a node manifest's
// settingsSchema, or a profile's setup questions converted to a schema).
// Unlike a packet, an input is answered once and kept, so:
//   - a new required input without a default needs a new answer (breaking);
//   - a removed default needs a new answer (breaking);
//   - a type change or a removed enum value may invalidate the kept answer
//     (breaking) unless a migration covers it;
//   - a new optional input, or one with a default, is minor.
//
// The person-facing question is the property's title, else its
// description, else its name.
func CompareInputs(r *Report, path string, old, new map[string]any, opts InputOptions) {
	oprops, _ := old["properties"].(map[string]any)
	nprops, _ := new["properties"].(map[string]any)
	oreq := stringSet(old["required"])
	nreq := stringSet(new["required"])

	for _, id := range unionKeys(oprops, nprops) {
		p := path + "/properties/" + escape(id)
		ov, oHas := oprops[id].(map[string]any)
		nv, nHas := nprops[id].(map[string]any)
		_, nDefault := nv["default"]
		_, oDefault := ov["default"]
		switch {
		case oHas && !nHas:
			r.Add(Change{Kind: KindInputRemoved, Class: Minor, Path: p, Detail: "input " + id + " removed; its answer is dropped"})
			continue
		case !oHas && nHas:
			if nreq[id] && !nDefault {
				r.Add(Change{Kind: KindInputAdded, Class: Breaking, Path: p, Detail: "new required input " + id + " with no default"})
				r.AddInput(InputConsent{ID: id, Ask: ask(id, nv)})
			} else {
				r.Add(Change{Kind: KindInputAdded, Class: Minor, Path: p, Detail: "new input " + id + " with a default or optional"})
			}
			continue
		}
		if oDefault && !nDefault && nreq[id] {
			r.Add(Change{Kind: KindInputDefault, Class: Breaking, Path: p + "/default", Detail: "default of " + id + " removed"})
			r.AddInput(InputConsent{ID: id, Ask: ask(id, nv)})
		} else if oDefault && !nDefault {
			r.Add(Change{Kind: KindInputDefault, Class: Minor, Path: p + "/default", Detail: "default of optional input " + id + " removed"})
		} else if oDefault && nDefault && !reflect.DeepEqual(ov["default"], nv["default"]) {
			r.Add(Change{Kind: KindInputChanged, Class: Minor, Path: p + "/default", Detail: "default of " + id + " changed; kept answers stay"})
		}
		if !oreq[id] && nreq[id] && !nDefault && !(oDefault && !nDefault) {
			r.Add(Change{Kind: KindInputChanged, Class: Breaking, Path: path + "/required", Detail: "input " + id + " is now required"})
			r.AddInput(InputConsent{ID: id, Ask: ask(id, nv)})
		}
		var ds []delta
		diffSchema(&ds, p, stripDefault(ov), stripDefault(nv))
		for _, x := range ds {
			switch {
			case x.annotation:
				r.Add(Change{Kind: KindCopy, Class: Patch, Path: x.path, Detail: x.detail})
			case x.narrowed && !opts.Migrated[id]:
				r.Add(Change{Kind: KindInputChanged, Class: Breaking, Path: x.path, Detail: x.detail + "; a kept answer may no longer be valid"})
				r.AddInput(InputConsent{ID: id, Ask: ask(id, nv)})
			default:
				r.Add(Change{Kind: KindInputChanged, Class: Minor, Path: x.path, Detail: x.detail})
			}
		}
	}
}

func stripDefault(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		if k != "default" {
			out[k] = v
		}
	}
	return out
}

func ask(id string, prop map[string]any) string {
	if s, ok := prop["title"].(string); ok && s != "" {
		return s
	}
	if s, ok := prop["description"].(string); ok && s != "" {
		return s
	}
	return id
}

// RequiredLevel is the smallest version bump a change of class c needs.
func RequiredLevel(c Class) semver.Level {
	switch c {
	case Breaking:
		return semver.LevelMajor
	case Minor:
		return semver.LevelMinor
	case Patch:
		return semver.LevelPatch
	}
	return semver.LevelNone
}

// CheckBump checks a declared version against the computed class: to must
// be higher than from, and the bump must be at least what the class needs
// (by the caret rule, so in 0.y.z a breaking change needs a new y). A
// larger bump than needed is allowed.
func CheckBump(from, to string, c Class) error {
	fv, err := semver.Parse(from)
	if err != nil {
		return fmt.Errorf("compat: from version: %w", err)
	}
	tv, err := semver.Parse(to)
	if err != nil {
		return fmt.Errorf("compat: to version: %w", err)
	}
	if semver.Compare(tv, fv) <= 0 {
		return fmt.Errorf("compat: version %s must be higher than %s", to, from)
	}
	got := semver.Diff(fv, tv)
	if got == semver.LevelNone && tv.IsPrerelease() != fv.IsPrerelease() {
		// 1.2.0-rc.1 -> 1.2.0: the release of a pre-release; judged
		// against the previous release by the caller.
		got = semver.LevelPatch
	}
	if need := RequiredLevel(c); got < need {
		return fmt.Errorf("compat: %s -> %s is a %s bump, but the change is %s and needs a %s bump", from, to, got, c, need)
	}
	return nil
}

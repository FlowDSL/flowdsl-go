package compat

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// Direction says who depends on a schema, which decides whether getting
// stricter or looser breaks them. Directions combine as a bit set.
type Direction uint8

const (
	// Internal: used only between nodes of the same revision. Runs in
	// flight finish on the revision they started on, so no caller depends
	// on it across revisions; a change is minor.
	Internal Direction = 1 << iota
	// Accepted: something outside sends it to the flow. Narrowing breaks.
	Accepted
	// Produced: something outside reads it from the flow. Widening breaks.
	Produced
)

func (d Direction) String() string {
	if d == 0 {
		return "unused"
	}
	var parts []string
	if d&Accepted != 0 {
		parts = append(parts, "accepted")
	}
	if d&Produced != 0 {
		parts = append(parts, "produced")
	}
	if d&Internal != 0 {
		parts = append(parts, "internal")
	}
	return strings.Join(parts, "+")
}

// delta is one difference between two schemas.
type delta struct {
	path       string
	detail     string
	narrowed   bool // the new schema rejects something the old one allowed
	widened    bool // the new schema allows something the old one rejected
	annotation bool // no effect on validation
	addedOpt   bool // an optional property was added (minor in every direction)
}

// classify turns a delta into a class for a schema used in direction d.
func (x delta) classify(d Direction) Class {
	switch {
	case x.annotation:
		return Patch
	case d == 0:
		return Patch // nobody uses the schema
	case x.addedOpt:
		return Minor
	case d&Accepted != 0 && x.narrowed:
		return Breaking
	case d&Produced != 0 && x.widened:
		return Breaking
	}
	return Minor
}

// CompareSchema compares two JSON Schemas (Draft-07 subset) used in
// direction d and adds one change per difference to r. Local $ref values
// are compared as strings: expand them first (revision.Resolver.Expand)
// when the targets are not compared separately.
func CompareSchema(r *Report, kind, path string, old, new any, d Direction) {
	var ds []delta
	diffSchema(&ds, path, old, new)
	for _, x := range ds {
		r.Add(Change{Kind: kind, Class: x.classify(d), Path: x.path, Detail: x.detail + dirNote(d)})
	}
}

func dirNote(d Direction) string {
	return " (" + d.String() + ")"
}

var annotationKeywords = map[string]bool{
	"title": true, "description": true, "examples": true, "$comment": true, "default": true,
	"readOnly": true, "writeOnly": true, "deprecated": true, "$id": true, "$schema": true,
}

var lowerBounds = map[string]bool{"minLength": true, "minimum": true, "exclusiveMinimum": true, "minItems": true, "minProperties": true}
var upperBounds = map[string]bool{"maxLength": true, "maximum": true, "exclusiveMaximum": true, "maxItems": true, "maxProperties": true}
var constraintStrings = map[string]bool{"pattern": true, "format": true, "multipleOf": true, "contentEncoding": true, "contentMediaType": true}

// handled by diffObjectSchema's property logic
var objectKeywords = map[string]bool{"properties": true, "required": true, "additionalProperties": true}

func diffSchema(out *[]delta, path string, old, new any) {
	if reflect.DeepEqual(old, new) {
		return
	}
	// Boolean schemas: true is {}, false rejects everything.
	if ob, ok := old.(bool); ok {
		if nb, ok := new.(bool); ok {
			*out = append(*out, delta{path: path, detail: fmt.Sprintf("schema %v -> %v", ob, nb), narrowed: ob && !nb, widened: !ob && nb})
			return
		}
		if ob {
			old = map[string]any{}
		}
	}
	if nb, ok := new.(bool); ok && nb {
		new = map[string]any{}
	}
	om, ok1 := old.(map[string]any)
	nm, ok2 := new.(map[string]any)
	if !ok1 || !ok2 {
		*out = append(*out, delta{path: path, detail: "schema replaced", narrowed: true, widened: true})
		return
	}
	if reflect.DeepEqual(om, nm) {
		return
	}

	keys := unionKeys(om, nm)
	diffObjectSchema(out, path, om, nm)
	for _, k := range keys {
		if objectKeywords[k] {
			continue
		}
		ov, oHas := om[k]
		nv, nHas := nm[k]
		if oHas && nHas && reflect.DeepEqual(ov, nv) {
			continue
		}
		p := path + "/" + escape(k)
		switch {
		case annotationKeywords[k] || strings.HasPrefix(k, "x-"):
			*out = append(*out, delta{path: p, detail: k + " changed", annotation: true})
		case k == "type":
			ot, nt := typeSet(ov, oHas), typeSet(nv, nHas)
			n, w := typeNarrowWiden(ot, nt)
			*out = append(*out, delta{path: p, detail: fmt.Sprintf("type %s -> %s", fmtTypes(ov, oHas), fmtTypes(nv, nHas)), narrowed: n, widened: w})
		case k == "enum":
			oe, oOK := ov.([]any)
			ne, nOK := nv.([]any)
			switch {
			case !oHas: // enum added
				*out = append(*out, delta{path: p, detail: "enum added", narrowed: true})
			case !nHas:
				*out = append(*out, delta{path: p, detail: "enum removed", widened: true})
			case oOK && nOK:
				removed, added := setDiff(oe, ne)
				if len(removed) > 0 {
					*out = append(*out, delta{path: p, detail: "enum values removed: " + fmtVals(removed), narrowed: true})
				}
				if len(added) > 0 {
					*out = append(*out, delta{path: p, detail: "enum values added: " + fmtVals(added), widened: true})
				}
			default:
				*out = append(*out, delta{path: p, detail: "enum changed", narrowed: true, widened: true})
			}
		case lowerBounds[k] || upperBounds[k]:
			of, oNum := toFloat(ov)
			nf, nNum := toFloat(nv)
			var n, w bool
			switch {
			case !oHas:
				n = true
			case !nHas:
				w = true
			case oNum && nNum:
				tighter := nf > of
				if upperBounds[k] {
					tighter = nf < of
				}
				n, w = tighter, !tighter
			default:
				n, w = true, true
			}
			*out = append(*out, delta{path: p, detail: fmt.Sprintf("%s %v -> %v", k, valOrNone(ov, oHas), valOrNone(nv, nHas)), narrowed: n, widened: w})
		case constraintStrings[k]:
			*out = append(*out, delta{path: p, detail: fmt.Sprintf("%s %v -> %v", k, valOrNone(ov, oHas), valOrNone(nv, nHas)), narrowed: !oHas || (oHas && nHas), widened: !nHas || (oHas && nHas)})
		case k == "uniqueItems":
			ob, _ := ov.(bool)
			nb, _ := nv.(bool)
			*out = append(*out, delta{path: p, detail: fmt.Sprintf("uniqueItems %v -> %v", ob, nb), narrowed: !ob && nb, widened: ob && !nb})
		case k == "items":
			if oHas && nHas {
				_, oArr := ov.([]any)
				_, nArr := nv.([]any)
				if !oArr && !nArr {
					diffSchema(out, p, ov, nv)
					continue
				}
			}
			if !oHas {
				diffSchema(out, p, true, nv)
			} else if !nHas {
				diffSchema(out, p, ov, true)
			} else {
				*out = append(*out, delta{path: p, detail: "items changed", narrowed: true, widened: true})
			}
		default:
			// $ref, const, oneOf, anyOf, allOf, not, if/then/else,
			// patternProperties, dependencies, contains…: no direction-aware
			// rule, so any change counts both ways.
			*out = append(*out, delta{path: p, detail: k + " changed", narrowed: true, widened: true})
		}
	}
}

func diffObjectSchema(out *[]delta, path string, om, nm map[string]any) {
	oprops, _ := om["properties"].(map[string]any)
	nprops, _ := nm["properties"].(map[string]any)
	oreq := stringSet(om["required"])
	nreq := stringSet(nm["required"])
	oAP, oAPHas := om["additionalProperties"]
	nAP, nAPHas := nm["additionalProperties"]

	for _, k := range unionKeys(oprops, nprops) {
		p := path + "/properties/" + escape(k)
		ov, oHas := oprops[k]
		nv, nHas := nprops[k]
		switch {
		case oHas && !nHas:
			*out = append(*out, delta{path: p, detail: "property " + k + " removed", narrowed: true, widened: true})
		case !oHas && nHas:
			if nreq[k] {
				*out = append(*out, delta{path: p, detail: "required property " + k + " added", narrowed: true})
			} else {
				*out = append(*out, delta{path: p, detail: "optional property " + k + " added", addedOpt: true})
			}
		default:
			diffSchema(out, p, ov, nv)
		}
	}
	for k := range nreq {
		if !oreq[k] {
			if _, existed := oprops[k]; existed || (oprops == nil && nprops == nil) {
				*out = append(*out, delta{path: path + "/required", detail: "property " + k + " is now required", narrowed: true})
			}
		}
	}
	for k := range oreq {
		if !nreq[k] {
			if _, stillThere := nprops[k]; stillThere || (oprops == nil && nprops == nil) {
				*out = append(*out, delta{path: path + "/required", detail: "property " + k + " is no longer required", widened: true})
			}
		}
	}
	if !(oAPHas == nAPHas && reflect.DeepEqual(oAP, nAP)) {
		p := path + "/additionalProperties"
		oOpen := !oAPHas || oAP == true
		nOpen := !nAPHas || nAP == true
		_, oSchema := oAP.(map[string]any)
		_, nSchema := nAP.(map[string]any)
		switch {
		case oOpen && nAP == false:
			*out = append(*out, delta{path: p, detail: "additionalProperties closed", narrowed: true})
		case oAP == false && nOpen:
			*out = append(*out, delta{path: p, detail: "additionalProperties opened", widened: true})
		case oSchema && nSchema:
			diffSchema(out, p, oAP, nAP)
		case oOpen && nOpen:
			// true vs absent: same meaning
		default:
			*out = append(*out, delta{path: p, detail: "additionalProperties changed", narrowed: true, widened: true})
		}
	}
}

func typeSet(v any, has bool) map[string]bool {
	if !has {
		return nil // any type
	}
	s := map[string]bool{}
	switch t := v.(type) {
	case string:
		s[t] = true
	case []any:
		for _, e := range t {
			if str, ok := e.(string); ok {
				s[str] = true
			}
		}
	}
	return s
}

// typeNarrowWiden compares two type sets; nil means any type. integer is a
// subset of number.
func typeNarrowWiden(o, n map[string]bool) (narrowed, widened bool) {
	covers := func(set map[string]bool, t string) bool {
		if set == nil || set[t] {
			return true
		}
		return t == "integer" && set["number"]
	}
	if o == nil && n == nil {
		return false, false
	}
	if o == nil {
		return true, false
	}
	if n == nil {
		return false, true
	}
	for t := range o {
		if !covers(n, t) {
			narrowed = true
		}
	}
	for t := range n {
		if !covers(o, t) {
			widened = true
		}
	}
	if o["number"] && n["integer"] && !n["number"] {
		narrowed = true
	}
	return
}

func fmtTypes(v any, has bool) string {
	if !has {
		return "any"
	}
	return fmt.Sprint(v)
}

func valOrNone(v any, has bool) any {
	if !has {
		return "none"
	}
	return v
}

func toFloat(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	}
	return 0, false
}

func stringSet(v any) map[string]bool {
	s := map[string]bool{}
	if arr, ok := v.([]any); ok {
		for _, e := range arr {
			if str, ok := e.(string); ok {
				s[str] = true
			}
		}
	}
	if arr, ok := v.([]string); ok {
		for _, str := range arr {
			s[str] = true
		}
	}
	return s
}

func setDiff(old, new []any) (removed, added []any) {
	for _, o := range old {
		if !containsVal(new, o) {
			removed = append(removed, o)
		}
	}
	for _, n := range new {
		if !containsVal(old, n) {
			added = append(added, n)
		}
	}
	return
}

func containsVal(list []any, v any) bool {
	for _, e := range list {
		if reflect.DeepEqual(e, v) {
			return true
		}
	}
	return false
}

func fmtVals(vs []any) string {
	parts := make([]string, len(vs))
	for i, v := range vs {
		parts[i] = fmt.Sprint(v)
	}
	return strings.Join(parts, ", ")
}

func unionKeys(a, b map[string]any) []string {
	seen := map[string]bool{}
	var out []string
	for k := range a {
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	for k := range b {
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func escape(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1")
}

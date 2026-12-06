package revision

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"testing"
)

// The shared vectors are also published in the spec repo
// (vectors/revisions.json). Run `go test ./pkg/revision -run TestVectors
// -update` to fill in computed hashes after adding a case, then copy the
// file to the spec repo.
var update = flag.Bool("update", false, "fill computed values into testdata/vectors.json")

const vectorsPath = "testdata/vectors.json"

var vectorSections = []string{"description", "recipe", "canonical", "invalidJSON", "revisions", "invalidLocks",
	"interfaces", "invalidInterfaces", "compat", "manifests", "bumps", "ranges"}

func loadVectors(t *testing.T) map[string]any {
	t.Helper()
	b, err := os.ReadFile(vectorsPath)
	if err != nil {
		t.Fatal(err)
	}
	v, err := ParseJSON(b)
	if err != nil {
		t.Fatal(err)
	}
	return v.(map[string]any)
}

func cases(v map[string]any, section string) []map[string]any {
	list, _ := v[section].([]any)
	out := make([]map[string]any, len(list))
	for i, c := range list {
		out[i] = c.(map[string]any)
	}
	return out
}

func lockFrom(t *testing.T, v any) Lock {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var l Lock
	if err := json.Unmarshal(b, &l); err != nil {
		t.Fatal(err)
	}
	return l
}

func TestVectors(t *testing.T) {
	v := loadVectors(t)
	changed := false
	check := func(c map[string]any, field string, got string) {
		t.Helper()
		want, has := c[field].(string)
		switch {
		case *update && want != got:
			c[field] = got
			changed = true
		case !has:
			t.Errorf("%v: no expected %s (run with -update)", c["name"], field)
		case want != got:
			t.Errorf("%v: %s = %s, want %s", c["name"], field, got, want)
		}
	}

	for _, c := range cases(v, "canonical") {
		doc, err := ParseJSON([]byte(c["input"].(string)))
		if err != nil {
			t.Errorf("%v: %v", c["name"], err)
			continue
		}
		b, err := Canonicalize(doc)
		if err != nil {
			t.Errorf("%v: %v", c["name"], err)
			continue
		}
		if string(b) != c["canonical"].(string) {
			t.Errorf("%v: canonical\n got  %s\n want %s", c["name"], b, c["canonical"])
		}
		check(c, "digest", string(Sum(b)))
	}
	for _, c := range cases(v, "invalidJSON") {
		if _, err := ParseJSON([]byte(c["input"].(string))); err == nil {
			t.Errorf("%v: want a parse error", c["name"])
		}
	}

	byName := map[string]map[string]any{}
	for _, c := range cases(v, "revisions") {
		byName[c["name"].(string)] = c
		lock := lockFrom(t, c["lock"])
		h, err := Compute(c["document"], lock)
		if err != nil {
			t.Errorf("%v: %v", c["name"], err)
			continue
		}
		cl, _ := lock.Canonical()
		clb, _ := Canonicalize(cl)
		check(c, "canonicalLock", string(clb))
		check(c, "documentHash", string(h.Document))
		check(c, "revisionHash", string(h.Revision))
	}
	for _, c := range cases(v, "revisions") {
		if same, ok := c["sameAs"].(string); ok && c["revisionHash"] != byName[same]["revisionHash"] {
			t.Errorf("%v: revisionHash must equal %s's", c["name"], same)
		}
	}
	for _, c := range cases(v, "invalidLocks") {
		if _, err := lockFrom(t, c["lock"]).Canonical(); err == nil {
			t.Errorf("%v: want a lock error", c["name"])
		}
	}

	for _, c := range cases(v, "interfaces") {
		snaps, _ := c["snapshots"].(map[string]any)
		ext := func(ref string) (any, error) { return snapshotRef(snaps, ref) }
		iface, err := FlowInterface(c["document"].(map[string]any), c["flow"].(string), ext)
		if err != nil {
			t.Errorf("%v: %v", c["name"], err)
			continue
		}
		d, _ := iface.Digest()
		check(c, "interface", string(d))
	}
	for _, c := range cases(v, "invalidInterfaces") {
		if _, err := FlowInterface(c["document"].(map[string]any), c["flow"].(string), nil); err == nil {
			t.Errorf("%v: want an interface error", c["name"])
		}
	}

	if *update && changed {
		if err := writeVectors(v); err != nil {
			t.Fatal(err)
		}
		t.Log("updated", vectorsPath)
	}
}

// snapshotRef resolves "name#/pointer" inside snaps[name].
func snapshotRef(snaps map[string]any, ref string) (any, error) {
	name, ptr := ref, "#"
	if i := bytes.IndexByte([]byte(ref), '#'); i >= 0 {
		name, ptr = ref[:i], ref[i:]
	}
	doc, ok := snaps[name].(map[string]any)
	if !ok {
		return nil, ErrExternalRef
	}
	r := Resolver{Doc: doc}
	target, err := r.Pointer(ptr)
	if err != nil {
		return nil, err
	}
	return r.Expand(target)
}

// writeVectors writes one case per line, keys sorted, so diffs stay small.
func writeVectors(v map[string]any) error {
	var buf bytes.Buffer
	buf.WriteString("{\n")
	for i, k := range vectorSections {
		val, ok := v[k]
		if !ok {
			continue
		}
		kb, _ := Canonicalize(k)
		buf.Write(kb)
		buf.WriteString(": ")
		if list, ok := val.([]any); ok {
			buf.WriteString("[\n")
			for j, e := range list {
				eb, err := Canonicalize(e)
				if err != nil {
					return err
				}
				buf.WriteString("  ")
				buf.Write(eb)
				if j < len(list)-1 {
					buf.WriteByte(',')
				}
				buf.WriteByte('\n')
			}
			buf.WriteString("]")
		} else {
			eb, err := Canonicalize(val)
			if err != nil {
				return err
			}
			buf.Write(eb)
		}
		if i < len(vectorSections)-1 {
			buf.WriteByte(',')
		}
		buf.WriteByte('\n')
	}
	buf.WriteString("}\n")
	return os.WriteFile(vectorsPath, buf.Bytes(), 0o644)
}

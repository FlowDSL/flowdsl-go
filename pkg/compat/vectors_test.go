package compat

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/flowdsl/flowdsl-go/pkg/revision"
	"github.com/flowdsl/flowdsl-go/pkg/semver"
)

// Shared vectors: compat, manifests, bumps and ranges sections of
// pkg/revision/testdata/vectors.json (published as spec vectors/revisions.json).
func TestVectors(t *testing.T) {
	b, err := os.ReadFile("../revision/testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Compat []struct {
			Name    string                            `json:"name"`
			OldLock *revision.Lock                    `json:"oldLock"`
			NewLock *revision.Lock                    `json:"newLock"`
			Options struct{ OutputsAreContract bool } `json:"options"`
			Class   string                            `json:"class"`
			Consent *Consent                          `json:"consent"`
		} `json:"compat"`
		Manifests []struct {
			Name    string         `json:"name"`
			Old     map[string]any `json:"old"`
			New     map[string]any `json:"new"`
			Class   string         `json:"class"`
			Consent *Consent       `json:"consent"`
		} `json:"manifests"`
		Bumps []struct {
			From, To, Class string
			OK              bool
		} `json:"bumps"`
		Ranges []struct {
			Range, Version string
			Contains       bool
		} `json:"ranges"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	// The documents are read as plain maps.
	var raw struct {
		Compat []map[string]any `json:"compat"`
	}
	json.Unmarshal(b, &raw)

	for i, c := range v.Compat {
		old, _ := raw.Compat[i]["old"].(map[string]any)
		new, _ := raw.Compat[i]["new"].(map[string]any)
		r, err := Compare(Revision{Document: old, Lock: c.OldLock}, Revision{Document: new, Lock: c.NewLock},
			Options{OutputsAreContract: c.Options.OutputsAreContract})
		if err != nil {
			t.Errorf("%s: %v", c.Name, err)
			continue
		}
		if r.Class.String() != c.Class {
			t.Errorf("%s: class %s, want %s (%+v)", c.Name, r.Class, c.Class, r.Changes)
		}
		if c.Consent != nil && !reflect.DeepEqual(*c.Consent, r.Consent) {
			t.Errorf("%s: consent %+v, want %+v", c.Name, r.Consent, *c.Consent)
		}
		if c.Consent == nil && !r.Consent.Empty() {
			t.Errorf("%s: unexpected consent %+v", c.Name, r.Consent)
		}
	}
	for _, c := range v.Manifests {
		r, err := CompareManifests(c.Old, c.New)
		if err != nil {
			t.Errorf("%s: %v", c.Name, err)
			continue
		}
		if r.Class.String() != c.Class {
			t.Errorf("manifest %s: class %s, want %s (%+v)", c.Name, r.Class, c.Class, r.Changes)
		}
		if c.Consent != nil && !reflect.DeepEqual(*c.Consent, r.Consent) {
			t.Errorf("manifest %s: consent %+v, want %+v", c.Name, r.Consent, *c.Consent)
		}
	}
	for _, c := range v.Bumps {
		cls, err := ParseClass(c.Class)
		if err != nil {
			t.Fatal(err)
		}
		if got := CheckBump(c.From, c.To, cls) == nil; got != c.OK {
			t.Errorf("bump %s -> %s (%s): ok=%v, want %v", c.From, c.To, c.Class, got, c.OK)
		}
	}
	for _, c := range v.Ranges {
		if got := semver.MustParseRange(c.Range).Contains(semver.MustParse(c.Version)); got != c.Contains {
			t.Errorf("range %s contains %s = %v, want %v", c.Range, c.Version, got, c.Contains)
		}
	}
	if len(v.Compat) == 0 || len(v.Manifests) == 0 || len(v.Bumps) == 0 || len(v.Ranges) == 0 {
		t.Fatal("vector sections missing")
	}
}

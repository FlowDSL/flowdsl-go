// Package revision implements the FlowDSL revision recipe: the canonical
// document hash, the lock, the revision hash and the flow interface digest
// (spec docs/reference/revisions.md).
//
// A revision is a FlowDSL document plus the exact dependencies it was tested
// with. Two revisions with the same document but different node versions
// behave differently, so the lock is part of the revision hash.
//
//	documentHash  = sha256(JCS(document))
//	revisionHash  = sha256(JCS({"flowdslRevision": 1, "document": documentHash, "lock": canonical lock}))
//	interface     = sha256(JCS({"flowdslInterface": 1, "entrypoints": [...], "outputs": {...}}))
//
// JCS is the JSON Canonicalization Scheme, RFC 8785. Digests are written
// "sha256:<64 lowercase hex>". The 12-character short form is for display
// only and never resolves.
//
// The package has no dependencies outside the standard library. It reads
// JSON only: callers that accept YAML convert it to JSON first and must
// reject what JSON cannot hold (duplicate keys, merge keys, dates, binary).
package revision

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// RecipeVersion is the value of "flowdslRevision" in the revision envelope.
// It changes only if the recipe itself changes.
const RecipeVersion = 1

// InterfaceRecipeVersion is the value of "flowdslInterface" in the interface
// envelope.
const InterfaceRecipeVersion = 1

// Digest is "sha256:" followed by 64 lowercase hex characters.
type Digest string

// ShortLen is the number of hex characters in a display form.
const ShortLen = 12

// ParseDigest checks that s is a well-formed digest.
func ParseDigest(s string) (Digest, error) {
	hexPart, ok := strings.CutPrefix(s, "sha256:")
	if !ok {
		return "", fmt.Errorf("revision: digest %q: want prefix sha256:", s)
	}
	if len(hexPart) != 64 {
		return "", fmt.Errorf("revision: digest %q: want 64 hex characters, got %d", s, len(hexPart))
	}
	for i := 0; i < len(hexPart); i++ {
		c := hexPart[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return "", fmt.Errorf("revision: digest %q: not lowercase hex", s)
		}
	}
	return Digest(s), nil
}

// Short returns the 12-character display form. It is never a valid input
// to anything that resolves a revision.
func (d Digest) Short() string {
	h := strings.TrimPrefix(string(d), "sha256:")
	if len(h) < ShortLen {
		return h
	}
	return h[:ShortLen]
}

func (d Digest) String() string { return string(d) }

// Sum returns the digest of b.
func Sum(b []byte) Digest {
	s := sha256.Sum256(b)
	return Digest("sha256:" + hex.EncodeToString(s[:]))
}

// SumValue returns sha256(JCS(v)).
func SumValue(v any) (Digest, error) {
	b, err := Canonicalize(v)
	if err != nil {
		return "", err
	}
	return Sum(b), nil
}

// DocumentHash returns sha256(JCS(doc)) for a document already decoded to
// plain values (see ParseJSON).
func DocumentHash(doc any) (Digest, error) {
	if _, ok := doc.(map[string]any); !ok {
		return "", errors.New("revision: a FlowDSL document must be a JSON object")
	}
	return SumValue(doc)
}

// DocumentHashJSON parses data with ParseJSON and returns its document hash.
func DocumentHashJSON(data []byte) (Digest, error) {
	doc, err := ParseJSON(data)
	if err != nil {
		return "", err
	}
	return DocumentHash(doc)
}

// Hashes holds both hashes of a revision.
type Hashes struct {
	Document Digest `json:"documentHash"`
	Revision Digest `json:"revisionHash"`
}

// Compute returns the document hash and the revision hash of doc pinned to
// lock. The lock is validated and canonicalized first.
func Compute(doc any, lock Lock) (Hashes, error) {
	dh, err := DocumentHash(doc)
	if err != nil {
		return Hashes{}, err
	}
	rh, err := RevisionHash(dh, lock)
	if err != nil {
		return Hashes{}, err
	}
	return Hashes{Document: dh, Revision: rh}, nil
}

// RevisionHash returns
// sha256(JCS({"flowdslRevision": 1, "document": documentHash, "lock": lock.Canonical()})).
func RevisionHash(documentHash Digest, lock Lock) (Digest, error) {
	if _, err := ParseDigest(string(documentHash)); err != nil {
		return "", err
	}
	cl, err := lock.Canonical()
	if err != nil {
		return "", err
	}
	return SumValue(map[string]any{
		"flowdslRevision": float64(RecipeVersion),
		"document":        string(documentHash),
		"lock":            cl,
	})
}

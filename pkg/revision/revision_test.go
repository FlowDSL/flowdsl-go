package revision

import (
	"errors"
	"strings"
	"testing"
)

const sampleDoc = `{
  "flowdsl": "1.0.0",
  "info": {"title": "Sort my email", "version": "1.0.0"},
  "flows": {
    "sorter": {
      "entrypoints": [{"message": {"$ref": "#/components/packets/Email"}}],
      "nodes": {
        "read": {"$ref": "#/components/nodes/read"},
        "label": {"$ref": "#/components/nodes/label"},
        "skip": {"operationId": "skip", "runtime": {"language": "go", "handler": "x.skip"},
                 "inputs": [{"message": {"$ref": "#/components/packets/Email"}}]}
      },
      "edges": [
        {"from": "read", "to": "label", "delivery": {"mode": "direct"}},
        {"from": "read", "to": "skip", "delivery": {"mode": "direct"}}
      ]
    }
  },
  "components": {
    "nodes": {
      "read": {"operationId": "read", "runtime": {"language": "go", "handler": "x.read"},
               "inputs": [{"message": {"$ref": "#/components/packets/Email"}}],
               "outputs": [{"message": {"$ref": "#/components/packets/Email"}}]},
      "label": {"operationId": "label", "runtime": {"language": "go", "handler": "x.label"},
                "inputs": [{"message": {"$ref": "#/components/packets/Email"}}],
                "outputs": [{"message": {"$ref": "#/components/events/Labelled"}}]}
    },
    "packets": {
      "Email": {"type": "object", "required": ["id"], "properties": {"id": {"type": "string"}, "from": {"$ref": "#/components/packets/Address"}}},
      "Address": {"type": "string"}
    },
    "events": {
      "Labelled": {"name": "Labelled", "payload": {"schema": {"type": "object", "properties": {"label": {"type": "string"}}}}}
    }
  }
}`

func mustDoc(t *testing.T, s string) map[string]any {
	t.Helper()
	v, err := ParseJSON([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return v.(map[string]any)
}

func digestOf(c byte) Digest { return Digest("sha256:" + strings.Repeat(string(c), 64)) }

func sampleLock() Lock {
	return Lock{
		Runtime: &RuntimeRequirement{Range: ">=0.2.0"},
		Nodes: []LockedNode{
			{ID: "flowdsl/mail-label", Range: "^0.1.0", Version: "0.1.3", ManifestDigest: digestOf('b'),
				Source: "github.com/flowdsl/integrations@v0.1.3",
				Scopes: map[string][]string{"microsoft-365": {"Mail.ReadWrite"}, "google": {"https://www.googleapis.com/auth/gmail.modify"}}},
			{ID: "flowdsl/mail-new", Range: "^0.1.0", Version: "0.1.3", ManifestDigest: digestOf('a'),
				Source: "github.com/flowdsl/integrations@v0.1.3", MinRuntimeVersion: "0.2.0"},
		},
		Subflows: []LockedSubflow{},
		Schemas:  []SchemaSnapshot{},
	}
}

func TestDocumentHashIgnoresFormatting(t *testing.T) {
	a, err := DocumentHashJSON([]byte(`{"b":[1,2],"a":{"y":true,"x":null}}`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := DocumentHashJSON([]byte("{\n  \"a\": {\"x\": null, \"y\": true},\n  \"b\": [1.0, 2e0]\n}"))
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("%s != %s", a, b)
	}
	c, _ := DocumentHashJSON([]byte(`{"b":[2,1],"a":{"y":true,"x":null}}`))
	if a == c {
		t.Fatal("array order must change the hash")
	}
}

func TestDocumentHashMustBeObject(t *testing.T) {
	if _, err := DocumentHashJSON([]byte(`[1]`)); err == nil {
		t.Fatal("want error")
	}
}

func TestRevisionHashIncludesLock(t *testing.T) {
	doc := mustDoc(t, sampleDoc)
	h1, err := Compute(doc, sampleLock())
	if err != nil {
		t.Fatal(err)
	}
	lock := sampleLock()
	lock.Nodes[0].Version = "0.1.4"
	h2, err := Compute(doc, lock)
	if err != nil {
		t.Fatal(err)
	}
	if h1.Document != h2.Document {
		t.Fatal("document hash must not depend on the lock")
	}
	if h1.Revision == h2.Revision {
		t.Fatal("revision hash must change with the lock")
	}
}

func TestLockCanonicalOrderIndependent(t *testing.T) {
	doc := mustDoc(t, sampleDoc)
	a := sampleLock()
	b := sampleLock()
	b.Nodes[0], b.Nodes[1] = b.Nodes[1], b.Nodes[0]
	b.Nodes[1].Scopes = map[string][]string{
		"google":        {"https://www.googleapis.com/auth/gmail.modify", "https://www.googleapis.com/auth/gmail.modify"},
		"microsoft-365": {"Mail.ReadWrite"},
	}
	ha, _ := Compute(doc, a)
	hb, err := Compute(doc, b)
	if err != nil {
		t.Fatal(err)
	}
	if ha != hb {
		t.Fatalf("lock order changed the hash: %s vs %s", ha.Revision, hb.Revision)
	}
	// nil and empty lists hash the same.
	c := sampleLock()
	c.Subflows, c.Schemas = nil, nil
	hc, _ := Compute(doc, c)
	if hc != ha {
		t.Fatal("nil and empty lists must hash the same")
	}
}

func TestLockValidation(t *testing.T) {
	bad := []func(*Lock){
		func(l *Lock) { l.Nodes[0].ManifestDigest = "sha256:abc" },
		func(l *Lock) { l.Nodes[1].ID = l.Nodes[0].ID },
		func(l *Lock) { l.Nodes[0].Source = "" },
		func(l *Lock) {
			l.Subflows = []LockedSubflow{{Name: "x", Package: "p", Revision: digestOf('c'), Interface: "nope"}}
		},
		func(l *Lock) { l.Schemas = []SchemaSnapshot{{Name: "openapi", Type: "graphql", Digest: digestOf('d')}} },
		func(l *Lock) { l.Runtime = &RuntimeRequirement{} },
	}
	for i, f := range bad {
		l := sampleLock()
		f(&l)
		if _, err := l.Canonical(); err == nil {
			t.Errorf("case %d: want error", i)
		}
	}
}

func TestParseDigest(t *testing.T) {
	if _, err := ParseDigest(string(digestOf('0'))); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"", "sha256:", "sha1:" + strings.Repeat("a", 64), "sha256:" + strings.Repeat("A", 64), "sha256:" + strings.Repeat("a", 63)} {
		if _, err := ParseDigest(s); err == nil {
			t.Errorf("%q: want error", s)
		}
	}
	if digestOf('f').Short() != "ffffffffffff" {
		t.Fatal("short form")
	}
}

func TestFlowInterface(t *testing.T) {
	doc := mustDoc(t, sampleDoc)
	iface, err := FlowInterface(doc, "sorter", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(iface.Entrypoints) != 1 {
		t.Fatalf("entrypoints: %v", iface.Entrypoints)
	}
	email := iface.Entrypoints[0].(map[string]any)
	from := email["properties"].(map[string]any)["from"].(map[string]any)
	if from["type"] != "string" {
		t.Fatalf("nested $ref not expanded: %v", from)
	}
	if got := SinkNodes(doc["flows"].(map[string]any)["sorter"].(map[string]any)); strings.Join(got, ",") != "label,skip" {
		t.Fatalf("sinks: %v", got)
	}
	label := iface.Outputs["label"][0].(map[string]any)
	if label["properties"].(map[string]any)["label"] == nil {
		t.Fatalf("event payload not resolved: %v", label)
	}
	if _, ok := iface.Outputs["skip"]; !ok || len(iface.Outputs["skip"]) != 1 {
		t.Fatalf("a sink with no outputs uses its inputs: %v", iface.Outputs["skip"])
	}

	d1, err := iface.Digest()
	if err != nil {
		t.Fatal(err)
	}
	// An internal change (a description on a node) keeps the interface.
	doc2 := mustDoc(t, strings.Replace(sampleDoc, `"operationId": "read",`, `"operationId": "read", "description": "reads",`, 1))
	i2, _ := FlowInterface(doc2, "sorter", nil)
	d2, _ := i2.Digest()
	if d1 != d2 {
		t.Fatal("internal change must keep the interface digest")
	}
	// A packet change changes it.
	doc3 := mustDoc(t, strings.Replace(sampleDoc, `"required": ["id"]`, `"required": ["id", "from"]`, 1))
	i3, _ := FlowInterface(doc3, "sorter", nil)
	d3, _ := i3.Digest()
	if d1 == d3 {
		t.Fatal("packet change must change the interface digest")
	}
}

func TestFlowInterfaceExternalRefs(t *testing.T) {
	doc := mustDoc(t, strings.Replace(sampleDoc, `{"$ref": "#/components/packets/Email"}}],
      "nodes"`, `{"$ref": "openapi:crm#/components/schemas/Lead"}}],
      "nodes"`, 1))
	if _, err := FlowInterface(doc, "sorter", nil); !errors.Is(err, ErrExternalRef) {
		t.Fatalf("want ErrExternalRef, got %v", err)
	}
	iface, err := FlowInterface(doc, "sorter", func(ref string) (any, error) {
		if ref != "openapi:crm#/components/schemas/Lead" {
			t.Fatalf("ref %q", ref)
		}
		return map[string]any{"type": "object"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if iface.Entrypoints[0].(map[string]any)["type"] != "object" {
		t.Fatal("external ref not used")
	}
}

func TestRefCycle(t *testing.T) {
	doc := mustDoc(t, `{"flows":{"f":{"entrypoints":[{"message":{"$ref":"#/components/packets/A"}}],"nodes":{},"edges":[]}},
	  "components":{"packets":{"A":{"type":"object","properties":{"b":{"$ref":"#/components/packets/B"}}},"B":{"$ref":"#/components/packets/A"}}}}`)
	if _, err := FlowInterface(doc, "f", nil); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("want cycle error, got %v", err)
	}
}

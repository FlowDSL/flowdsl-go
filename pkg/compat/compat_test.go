package compat

import (
	"strings"
	"testing"

	"github.com/flowdsl/flowdsl-go/pkg/revision"
)

const baseDoc = `{
  "flowdsl": "1.0.0",
  "info": {"title": "Sort my email", "version": "1.0.0"},
  "x-marketplace": {"run": {"unit": "one email checked"}},
  "flows": {
    "sorter": {
      "summary": "Label new mail.",
      "entrypoints": [{"message": {"$ref": "#/components/packets/Email"}}],
      "nodes": {
        "sort": {"$ref": "#/components/nodes/sort"},
        "label": {"$ref": "#/components/nodes/label"}
      },
      "edges": [
        {"from": "sort", "to": "label", "when": "output.confidence == 'high'",
         "delivery": {"mode": "durable", "retryPolicy": {"maxAttempts": 3}}}
      ]
    }
  },
  "components": {
    "nodes": {
      "sort": {"operationId": "sort", "kind": "llm", "x-action-ref": "redelay/llm-chat",
               "runtime": {"language": "go", "handler": "x.sort"},
               "inputs": [{"message": {"$ref": "#/components/packets/Email"}}],
               "outputs": [{"message": {"$ref": "#/components/packets/Sorted"}}],
               "x-marketplace": {"scope": {"questions": [{"id": "labels", "ask": "Which labels?", "default": ["FYI"]}]}}},
      "label": {"operationId": "label", "kind": "terminal", "summary": "Adds the label.",
                "runtime": {"language": "go", "handler": "x.label"},
                "inputs": [{"message": {"$ref": "#/components/packets/Sorted"}}],
                "outputs": [{"message": {"$ref": "#/components/packets/Labelled"}}]}
    },
    "packets": {
      "Email": {"type": "object", "required": ["id", "from"], "additionalProperties": false,
                "properties": {"id": {"type": "string"}, "from": {"type": "string"},
                               "priority": {"enum": ["low", "high"]}}},
      "Sorted": {"type": "object", "required": ["id", "label"],
                 "properties": {"id": {"type": "string"}, "label": {"type": "string"}}},
      "Labelled": {"type": "object", "required": ["id"],
                   "properties": {"id": {"type": "string"}, "status": {"enum": ["done", "skipped"]}}}
    }
  }
}`

func doc(t *testing.T) map[string]any {
	t.Helper()
	v, err := revision.ParseJSON([]byte(baseDoc))
	if err != nil {
		t.Fatal(err)
	}
	return v.(map[string]any)
}

// at walks a slash path of map keys / indexes.
func at(t *testing.T, v any, path string) map[string]any {
	t.Helper()
	cur := v
	for _, seg := range strings.Split(strings.Trim(path, "/"), "/") {
		if seg == "" {
			continue
		}
		switch c := cur.(type) {
		case map[string]any:
			cur = c[seg]
		case []any:
			i := int(seg[0] - '0')
			cur = c[i]
		}
	}
	m, ok := cur.(map[string]any)
	if !ok {
		t.Fatalf("%s is %T", path, cur)
	}
	return m
}

func compare(t *testing.T, mutate func(d map[string]any), opts Options) *Report {
	t.Helper()
	o, n := doc(t), doc(t)
	mutate(n)
	r, err := Compare(Revision{Document: o}, Revision{Document: n}, opts)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func expect(t *testing.T, r *Report, want Class) {
	t.Helper()
	if r.Class != want {
		var b strings.Builder
		for _, c := range r.Changes {
			b.WriteString("\n  " + c.Class.String() + " " + c.Kind + " " + c.Path + " " + c.Detail)
		}
		t.Fatalf("class %s, want %s%s", r.Class, want, b.String())
	}
}

func TestIdentical(t *testing.T) {
	r := compare(t, func(map[string]any) {}, Options{})
	expect(t, r, None)
	if len(r.Changes) != 0 || !r.Consent.Empty() {
		t.Fatalf("%+v", r)
	}
}

func TestPatchChanges(t *testing.T) {
	cases := map[string]func(d map[string]any){
		"flow summary":  func(d map[string]any) { at(t, d, "flows/sorter")["summary"] = "Label new mail fast." },
		"node summary":  func(d map[string]any) { at(t, d, "components/nodes/label")["summary"] = "Adds one label." },
		"info title":    func(d map[string]any) { at(t, d, "info")["title"] = "Sort email" },
		"info version":  func(d map[string]any) { at(t, d, "info")["version"] = "1.0.1" },
		"retry policy":  func(d map[string]any) { at(t, d, "flows/sorter/edges/0/delivery/retryPolicy")["maxAttempts"] = 5.0 },
		"x-ui position": func(d map[string]any) { at(t, d, "components/nodes/sort")["x-ui"] = map[string]any{"x": 1.0} },
		"packet description": func(d map[string]any) {
			at(t, d, "components/packets/Email/properties/id")["description"] = "Message id"
		},
	}
	for name, m := range cases {
		t.Run(name, func(t *testing.T) {
			r := compare(t, m, Options{})
			if r.Class > Patch {
				expect(t, r, Patch)
			}
		})
	}
}

func TestAcceptedPacket(t *testing.T) {
	cases := []struct {
		name string
		m    func(d map[string]any)
		want Class
	}{
		{"optional field added", func(d map[string]any) {
			at(t, d, "components/packets/Email/properties")["subject"] = map[string]any{"type": "string"}
		}, Minor},
		{"required field added", func(d map[string]any) {
			e := at(t, d, "components/packets/Email")
			at(t, d, "components/packets/Email/properties")["subject"] = map[string]any{"type": "string"}
			e["required"] = []any{"id", "from", "subject"}
		}, Breaking},
		{"field removed", func(d map[string]any) {
			delete(at(t, d, "components/packets/Email/properties"), "priority")
		}, Breaking},
		{"enum value added", func(d map[string]any) {
			at(t, d, "components/packets/Email/properties/priority")["enum"] = []any{"low", "high", "urgent"}
		}, Minor},
		{"enum value removed", func(d map[string]any) {
			at(t, d, "components/packets/Email/properties/priority")["enum"] = []any{"high"}
		}, Breaking},
		{"type narrowed", func(d map[string]any) {
			at(t, d, "components/packets/Email/properties/id")["type"] = "integer"
		}, Breaking},
		{"required relaxed", func(d map[string]any) {
			at(t, d, "components/packets/Email")["required"] = []any{"id"}
		}, Minor},
		{"additionalProperties opened", func(d map[string]any) {
			delete(at(t, d, "components/packets/Email"), "additionalProperties")
		}, Minor},
		{"maxLength added", func(d map[string]any) {
			at(t, d, "components/packets/Email/properties/from")["maxLength"] = 200.0
		}, Breaking},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { expect(t, compare(t, c.m, Options{}), c.want) })
	}
}

func TestInternalPacketIsMinor(t *testing.T) {
	r := compare(t, func(d map[string]any) {
		at(t, d, "components/packets/Sorted")["required"] = []any{"id", "label", "confidence"}
		at(t, d, "components/packets/Sorted/properties")["confidence"] = map[string]any{"enum": []any{"high", "low"}}
	}, Options{})
	expect(t, r, Minor)
}

func TestProducedPacket(t *testing.T) {
	widen := func(d map[string]any) {
		at(t, d, "components/packets/Labelled/properties/status")["enum"] = []any{"done", "skipped", "failed"}
	}
	narrow := func(d map[string]any) {
		at(t, d, "components/packets/Labelled/properties/status")["enum"] = []any{"done"}
	}
	// As a top-level automation, outputs are internal.
	expect(t, compare(t, widen, Options{}), Minor)
	// Called as a sub-flow, outputs are a contract.
	expect(t, compare(t, widen, Options{OutputsAreContract: true}), Breaking)
	expect(t, compare(t, narrow, Options{OutputsAreContract: true}), Minor)
}

func TestNodes(t *testing.T) {
	cases := []struct {
		name string
		m    func(d map[string]any)
		want Class
		kind string
	}{
		{"node removed", func(d map[string]any) {
			delete(at(t, d, "flows/sorter/nodes"), "label")
			at(t, d, "flows/sorter")["edges"] = []any{}
		}, Breaking, KindNodeRemoved},
		{"node added", func(d map[string]any) {
			at(t, d, "flows/sorter/nodes")["log"] = map[string]any{"operationId": "log", "runtime": map[string]any{"language": "go", "handler": "x.log"}}
		}, Minor, KindNodeAdded},
		{"operationId changed", func(d map[string]any) {
			at(t, d, "components/nodes/sort")["operationId"] = "classify"
		}, Breaking, KindNodeRenamed},
		{"action ref changed (no rule)", func(d map[string]any) {
			at(t, d, "components/nodes/sort")["x-action-ref"] = "redelay/llm-chat-v2"
		}, Minor, KindOther},
		{"edge condition", func(d map[string]any) {
			at(t, d, "flows/sorter/edges/0")["when"] = "true"
		}, Minor, KindEdge},
		{"entrypoint added", func(d map[string]any) {
			f := at(t, d, "flows/sorter")
			f["entrypoints"] = append(f["entrypoints"].([]any), map[string]any{"message": map[string]any{"$ref": "#/components/packets/Sorted"}})
		}, Breaking, KindEntrypoint},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := compare(t, c.m, Options{})
			expect(t, r, c.want)
			found := false
			for _, ch := range r.Changes {
				if ch.Kind == c.kind {
					found = true
				}
			}
			if !found {
				t.Fatalf("no %s change in %+v", c.kind, r.Changes)
			}
		})
	}
}

func TestUnknownTopLevelIsMinor(t *testing.T) {
	r := compare(t, func(d map[string]any) {
		at(t, d, "x-marketplace/run")["unit"] = "one thread checked"
	}, Options{})
	expect(t, r, Minor)
}

func lockWith(nodes ...revision.LockedNode) *revision.Lock {
	return &revision.Lock{Nodes: nodes}
}

func dg(c byte) revision.Digest { return revision.Digest("sha256:" + strings.Repeat(string(c), 64)) }

func llmNode(version string, d byte, scopes map[string][]string) revision.LockedNode {
	return revision.LockedNode{ID: "redelay/llm-chat", Range: "^1.0.0", Version: version, ManifestDigest: dg(d), Source: "x", Scopes: scopes}
}

func TestLockNodes(t *testing.T) {
	d := doc(t)
	run := func(o, n *revision.Lock) *Report {
		r, err := Compare(Revision{Document: d, Lock: o}, Revision{Document: d, Lock: n}, Options{})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	expect(t, run(lockWith(llmNode("1.2.0", 'a', nil)), lockWith(llmNode("1.2.1", 'b', nil))), Patch)
	expect(t, run(lockWith(llmNode("1.2.0", 'a', nil)), lockWith(llmNode("1.3.0", 'b', nil))), Minor)
	expect(t, run(lockWith(llmNode("1.2.0", 'a', nil)), lockWith(llmNode("2.0.0", 'b', nil))), Breaking)
	expect(t, run(lockWith(llmNode("1.2.0", 'a', nil)), lockWith(llmNode("1.2.0", 'b', nil))), Breaking)
	expect(t, run(lockWith(llmNode("1.2.1", 'a', nil)), lockWith(llmNode("1.2.0", 'b', nil))), Minor)

	// A new scope needs consent.
	r := run(lockWith(llmNode("1.2.0", 'a', map[string][]string{"microsoft-365": {"Mail.Read"}})),
		lockWith(llmNode("1.3.0", 'b', map[string][]string{"microsoft-365": {"Mail.Read", "Mail.Send"}})))
	expect(t, r, Breaking)
	if len(r.Consent.NewScopes) != 1 || r.Consent.NewScopes[0].Scope != "Mail.Send" || r.Consent.NewScopes[0].Node != "redelay/llm-chat" {
		t.Fatalf("consent %+v", r.Consent)
	}
	if r.AutoApplicable(Minor) {
		t.Fatal("a change with consent is never automatic")
	}

	// A scope another node already had is not new.
	mail := revision.LockedNode{ID: "flowdsl/mail-label", Range: "^0.1.0", Version: "0.1.0", ManifestDigest: dg('c'), Source: "x",
		Scopes: map[string][]string{"microsoft-365": {"Mail.Send"}}}
	r = run(lockWith(llmNode("1.2.0", 'a', nil), mail),
		lockWith(llmNode("1.2.1", 'b', map[string][]string{"microsoft-365": {"Mail.Send"}}), mail))
	if !r.Consent.Empty() {
		t.Fatalf("consent %+v", r.Consent)
	}
	expect(t, r, Patch)
	if !r.AutoApplicable(Patch) {
		t.Fatal("want auto-applicable")
	}
}

func TestLockSubflows(t *testing.T) {
	d := doc(t)
	sub := func(rev, iface byte) *revision.Lock {
		return &revision.Lock{Subflows: []revision.LockedSubflow{{Name: "draft_reply", Package: "my-reply-drafts", Revision: dg(rev), Interface: dg(iface)}}}
	}
	run := func(o, n Revision) *Report {
		o.Document, n.Document = d, d
		r, err := Compare(o, n, Options{})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	expect(t, run(Revision{Lock: sub('a', 'i')}, Revision{Lock: sub('b', 'i')}), Minor)
	expect(t, run(Revision{Lock: sub('a', 'i')}, Revision{Lock: sub('b', 'j')}), Breaking)

	email := func(required ...any) *revision.Interface {
		return &revision.Interface{
			Entrypoints: []any{map[string]any{"type": "object", "required": required, "properties": map[string]any{"id": map[string]any{"type": "string"}, "to": map[string]any{"type": "string"}}}},
			Outputs:     map[string][]any{"save": {map[string]any{"type": "object"}}},
		}
	}
	// The child now accepts more: compatible.
	expect(t, run(
		Revision{Lock: sub('a', 'i'), Interfaces: map[string]*revision.Interface{"draft_reply": email("id", "to")}},
		Revision{Lock: sub('b', 'j'), Interfaces: map[string]*revision.Interface{"draft_reply": email("id")}}), Minor)
	// The child now requires more: breaking.
	expect(t, run(
		Revision{Lock: sub('a', 'i'), Interfaces: map[string]*revision.Interface{"draft_reply": email("id")}},
		Revision{Lock: sub('b', 'j'), Interfaces: map[string]*revision.Interface{"draft_reply": email("id", "to")}}), Breaking)
}

func TestConsumedSnapshots(t *testing.T) {
	withCRM := func() map[string]any {
		d := doc(t)
		at(t, d, "flows/sorter/entrypoints/0")["message"] = map[string]any{"$ref": "openapi:crm#/components/schemas/Lead"}
		return d
	}
	snap := func(required ...any) map[string]any {
		return map[string]any{"openapi": "3.1.0", "components": map[string]any{"schemas": map[string]any{
			"Lead":  map[string]any{"type": "object", "required": required, "properties": map[string]any{"id": map[string]any{"type": "string"}, "email": map[string]any{"$ref": "#/components/schemas/Email"}}},
			"Email": map[string]any{"type": "string"},
		}}}
	}
	lock := func(c byte) *revision.Lock {
		return &revision.Lock{Schemas: []revision.SchemaSnapshot{{Name: "openapi:crm", Type: "openapi", Digest: dg(c)}}}
	}
	run := func(o, n Revision) *Report {
		r, err := Compare(o, n, Options{})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	// Same snapshot, no snapshots supplied: nothing to report.
	expect(t, run(Revision{Document: withCRM(), Lock: lock('a')}, Revision{Document: withCRM(), Lock: lock('a')}), None)
	// Snapshot changed, contents not supplied: breaking, to be safe.
	expect(t, run(Revision{Document: withCRM(), Lock: lock('a')}, Revision{Document: withCRM(), Lock: lock('b')}), Breaking)
	// Contents supplied: the accepted message got looser.
	expect(t, run(
		Revision{Document: withCRM(), Lock: lock('a'), Snapshots: map[string]any{"openapi:crm": snap("id", "email")}},
		Revision{Document: withCRM(), Lock: lock('b'), Snapshots: map[string]any{"openapi:crm": snap("id")}}), Minor)
	// …or stricter.
	expect(t, run(
		Revision{Document: withCRM(), Lock: lock('a'), Snapshots: map[string]any{"openapi:crm": snap("id")}},
		Revision{Document: withCRM(), Lock: lock('b'), Snapshots: map[string]any{"openapi:crm": snap("id", "email")}}), Breaking)
	// A snapshot change nobody references is a patch.
	expect(t, run(Revision{Document: doc(t), Lock: lock('a')}, Revision{Document: doc(t), Lock: lock('b')}), Patch)
}

// questionsExt is a sample profile extension: it turns the setup questions
// of each node into an input schema and compares them with CompareInputs.
type questionsExt struct{}

func (questionsExt) Claims() []string {
	return []string{"/flows/*/nodes/*/x-marketplace", "/x-marketplace"}
}

func (questionsExt) Compare(old, new *Revision, r *Report) error {
	toSchema := func(d map[string]any) map[string]any {
		props := map[string]any{}
		var req []any
		comps, _ := d["components"].(map[string]any)
		nodes, _ := comps["nodes"].(map[string]any)
		for _, n := range nodes {
			nm, _ := n.(map[string]any)
			mk, _ := nm["x-marketplace"].(map[string]any)
			scope, _ := mk["scope"].(map[string]any)
			qs, _ := scope["questions"].([]any)
			for _, q := range qs {
				qm := q.(map[string]any)
				id := qm["id"].(string)
				p := map[string]any{"title": qm["ask"]}
				if def, ok := qm["default"]; ok {
					p["default"] = def
				}
				props[id] = p
				req = append(req, id)
			}
		}
		return map[string]any{"properties": props, "required": req}
	}
	CompareInputs(r, "/x-marketplace/inputs", toSchema(old.Document), toSchema(new.Document), InputOptions{})
	unit := func(d map[string]any) any {
		mk, _ := d["x-marketplace"].(map[string]any)
		run, _ := mk["run"].(map[string]any)
		return run["unit"]
	}
	ou, nu := unit(old.Document), unit(new.Document)
	if ou != nu {
		r.Add(Change{Kind: "run_unit", Class: Breaking, Path: "/x-marketplace/run/unit"})
		r.AddItem(ConsentItem{Kind: "run_unit", Detail: "one run is now " + nu.(string)})
	}
	return nil
}

func TestExtension(t *testing.T) {
	r := compare(t, func(d map[string]any) {
		mk := at(t, d, "components/nodes/sort/x-marketplace/scope")
		mk["questions"] = append(mk["questions"].([]any), map[string]any{"id": "quiet_hours", "ask": "When should it stay quiet?"})
	}, Options{Extensions: []Extension{questionsExt{}}})
	expect(t, r, Breaking)
	if len(r.Consent.NewRequiredInputs) != 1 || r.Consent.NewRequiredInputs[0].Ask != "When should it stay quiet?" {
		t.Fatalf("consent %+v", r.Consent)
	}
	for _, c := range r.Changes {
		if c.Kind == KindOther {
			t.Fatalf("claimed path reported by the generic pass: %+v", c)
		}
	}

	r = compare(t, func(d map[string]any) {
		at(t, d, "x-marketplace/run")["unit"] = "one thread checked"
	}, Options{Extensions: []Extension{questionsExt{}}})
	expect(t, r, Breaking)
	if len(r.Consent.Items) != 1 || r.Consent.Items[0].Kind != "run_unit" {
		t.Fatalf("consent %+v", r.Consent)
	}

	// A question gaining a default is minor and needs nobody.
	r = compare(t, func(d map[string]any) {
		at(t, d, "components/nodes/sort/x-marketplace/scope/questions/0")["default"] = []any{"FYI", "Receipts"}
	}, Options{Extensions: []Extension{questionsExt{}}})
	expect(t, r, Minor)
	if !r.Consent.Empty() {
		t.Fatalf("consent %+v", r.Consent)
	}
}

func TestCompareRequiresDocuments(t *testing.T) {
	if _, err := Compare(Revision{}, Revision{Document: doc(t)}, Options{}); err == nil {
		t.Fatal("want error")
	}
}

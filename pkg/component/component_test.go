package component

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/flowdsl/flowdsl-go/pkg/node"
)

type greeter interface{ Greet() string }

type hello struct{}

func (hello) Greet() string { return "hello" }

func echo(op string) func(*Host) (node.NodeHandler, error) {
	return func(h *Host) (node.NodeHandler, error) {
		g, err := Need[greeter](h)
		if err != nil {
			return nil, err
		}
		return &Func{Op: op, F: func(_ context.Context, _ node.Settings, in node.NodeInput) (node.NodeOutput, error) {
			p, _ := in.Packet("in")
			return node.NodeOutput{}.SendMap("out", map[string]any{"said": g.Greet(), "to": p.Data()["to"]}), nil
		}}, nil
	}
}

func TestIndexAndHost(t *testing.T) {
	a := Set{Source: "example.com/a", Nodes: []Node{{ID: "a/one", New: echo("one")}, {ID: "a/two", New: echo("two")}}}
	b := Set{Source: "example.com/b", Nodes: []Node{{ID: "b/one", New: echo("one"), Effect: EffectWrite, DryRunVerb: "say"}}}
	idx, err := NewIndex(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if got := idx.IDs(); !reflect.DeepEqual(got, []string{"a/one", "a/two", "b/one"}) {
		t.Fatalf("ids: %v", got)
	}
	if idx.Source("b/one") != "example.com/b" || len(idx.Sets()) != 2 {
		t.Fatal("source")
	}
	n, ok := idx.Node("b/one")
	if !ok || n.Effect != EffectWrite || n.DryRunVerb != "say" {
		t.Fatalf("node: %+v", n)
	}

	// Without what it needs, New says what is missing.
	if _, err := n.New(NewHost()); err == nil || !strings.Contains(err.Error(), "greeter") {
		t.Fatalf("missing service: %v", err)
	}
	h := NewHost()
	Provide[greeter](h, hello{})
	hd, err := n.New(h)
	if err != nil {
		t.Fatal(err)
	}
	if err := hd.Init(node.Settings{}); err != nil {
		t.Fatal(err)
	}
	out, err := hd.Handle(context.Background(), testInput{node.NewPacket(map[string]any{"to": "you"})})
	if err != nil || out.Packet("out").Data()["said"] != "hello" || out.Packet("out").Data()["to"] != "you" {
		t.Fatalf("handle: %v %v", out, err)
	}
	if _, ok := Lookup[greeter]((*Host)(nil)); ok {
		t.Fatal("a nil host provides nothing")
	}
}

func TestIndexRefuses(t *testing.T) {
	ok := func(*Host) (node.NodeHandler, error) { return nil, nil }
	for name, sets := range map[string][]Set{
		"duplicate across sets": {{Source: "x", Nodes: []Node{{ID: "n", New: ok}}}, {Source: "y", Nodes: []Node{{ID: "n", New: ok}}}},
		"duplicate in a set":    {{Source: "x", Nodes: []Node{{ID: "n", New: ok}, {ID: "n", New: ok}}}},
		"no id":                 {{Source: "x", Nodes: []Node{{New: ok}}}},
		"no New":                {{Source: "x", Nodes: []Node{{ID: "n"}}}},
		"no source":             {{Nodes: []Node{{ID: "n", New: ok}}}},
	} {
		if _, err := NewIndex(sets...); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestFieldsOfAndRequire(t *testing.T) {
	type pkt struct {
		A       string `json:"a"`
		B       int    `json:"b,omitempty"`
		Skip    string `json:"-"`
		Plain   bool
		private string
	}
	if got := FieldsOf(&pkt{}); !reflect.DeepEqual(got, []string{"a", "b", "Plain"}) {
		t.Fatalf("fields: %v", got)
	}
	if FieldsOf(3) != nil {
		t.Fatal("not a struct")
	}
	check := RequireFields("x/label", "label")
	if err := check(nil, node.NewPacket(map[string]any{"label": " "})); err == nil {
		t.Fatal("blank label accepted")
	}
	if err := check(nil, node.NewPacket(map[string]any{"label": "Clients"})); err != nil {
		t.Fatal(err)
	}
}

func TestVersion(t *testing.T) {
	// Tests run as the main module, whose version is "(devel)" or "".
	if v := Version("github.com/flowdsl/flowdsl-go"); v != "(devel)" && v != "" {
		t.Fatalf("main module: %q", v)
	}
	if Version("example.com/not-linked") != "" {
		t.Fatal("unknown module")
	}
}

type testInput struct{ p node.Packet }

func (i testInput) Packet(string) (node.Packet, error) { return i.p, nil }
func (i testInput) Context() node.ExecutionContext     { return node.ExecutionContext{} }

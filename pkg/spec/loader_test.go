package spec

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sampleDocJSON() string {
	return `{
		"flowdsl": "1.0.0",
		"info": {"title": "Sample", "version": "0.1.0"},
		"flows": {
			"main_flow": {
				"entrypoints": [{"message": {"name": "start"}}],
				"nodes": {
					"a": {"operationId": "do_a", "runtime": {"handler": "pkg.A", "language": "go"}}
				},
				"edges": []
			}
		}
	}`
}

func TestParseJSON(t *testing.T) {
	doc, err := ParseJSON(strings.NewReader(sampleDocJSON()))
	if err != nil {
		t.Fatalf("ParseJSON: %v", err)
	}
	if doc.FlowDSL != "1.0.0" {
		t.Errorf("FlowDSL = %q", doc.FlowDSL)
	}
	if doc.Info.Title != "Sample" {
		t.Errorf("Title = %q", doc.Info.Title)
	}
	if len(doc.Flows) != 1 {
		t.Errorf("Flows len = %d", len(doc.Flows))
	}
	f := doc.Flows["main_flow"]
	if len(f.Nodes) != 1 {
		t.Errorf("Nodes len = %d", len(f.Nodes))
	}
	if f.Nodes["a"].OperationID != "do_a" {
		t.Errorf("node a operationId = %q", f.Nodes["a"].OperationID)
	}
}

func TestParseJSONInvalid(t *testing.T) {
	_, err := ParseJSON(strings.NewReader(`{invalid`))
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestParseJSONWithUnknownFields(t *testing.T) {
	// JSON with extra x-ui extensions should succeed via lenient fallback
	// when reader is seekable (i.e. from a file).
	dir := t.TempDir()
	path := filepath.Join(dir, "test.flowdsl.json")

	raw := `{
		"flowdsl": "1.0.0",
		"info": {"title": "Extended", "version": "1.0.0"},
		"x-ui": {"theme": "dark"},
		"flows": {
			"f": {
				"entrypoints": [{"message": {"name": "e"}}],
				"nodes": {"n": {"operationId": "do_n", "runtime": {"handler": "h"}}},
				"edges": []
			}
		}
	}`
	os.WriteFile(path, []byte(raw), 0o644)

	doc, err := Load(path)
	if err != nil {
		t.Fatalf("Load with unknown fields: %v", err)
	}
	if doc.Info.Title != "Extended" {
		t.Errorf("Title = %q", doc.Info.Title)
	}
}

func TestParseYAMLFallbackJSON(t *testing.T) {
	// If content looks like JSON, ParseYAML should handle it.
	doc, err := ParseYAML(strings.NewReader(sampleDocJSON()))
	if err != nil {
		t.Fatalf("ParseYAML (JSON fallback): %v", err)
	}
	if doc.FlowDSL != "1.0.0" {
		t.Errorf("FlowDSL = %q", doc.FlowDSL)
	}
}

func TestParseYAMLActualYAML(t *testing.T) {
	// Actual YAML should return a clear error about needing the adapter.
	_, err := ParseYAML(strings.NewReader("flowdsl: '1.0.0'\ninfo:\n  title: Test\n"))
	if err == nil {
		t.Fatal("expected error for actual YAML")
	}
	if !strings.Contains(err.Error(), "yamlloader") {
		t.Errorf("error should mention yamlloader: %v", err)
	}
}

func TestLoadJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.flowdsl.json")
	os.WriteFile(path, []byte(sampleDocJSON()), 0o644)

	doc, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if doc.Info.Title != "Sample" {
		t.Errorf("Title = %q", doc.Info.Title)
	}
}

func TestLoadYAMLExtension(t *testing.T) {
	dir := t.TempDir()
	// Write JSON content with .yaml extension — should still try ParseYAML
	// which falls back to JSON if content starts with '{'.
	path := filepath.Join(dir, "test.flowdsl.yaml")
	os.WriteFile(path, []byte(sampleDocJSON()), 0o644)

	doc, err := Load(path)
	if err != nil {
		t.Fatalf("Load .yaml: %v", err)
	}
	if doc.Info.Title != "Sample" {
		t.Errorf("Title = %q", doc.Info.Title)
	}
}

func TestLoadNonExistent(t *testing.T) {
	_, err := Load("/nonexistent/path.flowdsl.json")
	if err == nil {
		t.Fatal("expected error for non-existent file")
	}
}

func TestMarshalJSON(t *testing.T) {
	doc := &Document{
		FlowDSL: "1.0.0",
		Info:    Info{Title: "Marshal Test", Version: "1.0.0"},
		Flows: map[string]Flow{
			"f": {
				Entrypoints: []Entrypoint{{Message: MessageRef{Name: "e"}}},
				Nodes:       map[string]Node{"n": {OperationID: "op_n"}},
				Edges:       []Edge{},
			},
		},
	}

	data, err := MarshalJSON(doc)
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}

	// Should be valid JSON.
	var check map[string]any
	if err := json.Unmarshal(data, &check); err != nil {
		t.Errorf("output is not valid JSON: %v", err)
	}

	// Roundtrip.
	doc2, err := ParseJSON(strings.NewReader(string(data)))
	if err != nil {
		t.Fatalf("roundtrip parse: %v", err)
	}
	if doc2.Info.Title != "Marshal Test" {
		t.Errorf("roundtrip Title = %q", doc2.Info.Title)
	}
}

func TestWriteJSON(t *testing.T) {
	doc := &Document{
		FlowDSL: "1.0.0",
		Info:    Info{Title: "Write Test", Version: "1.0.0"},
		Flows: map[string]Flow{
			"f": {
				Entrypoints: []Entrypoint{{Message: MessageRef{Name: "e"}}},
				Nodes:       map[string]Node{"n": {OperationID: "op_n"}},
				Edges:       []Edge{},
			},
		},
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "out.flowdsl.json")

	if err := WriteJSON(doc, path); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}

	// File should exist and be loadable.
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load after WriteJSON: %v", err)
	}
	if loaded.Info.Title != "Write Test" {
		t.Errorf("loaded Title = %q", loaded.Info.Title)
	}
}

func TestLoadUnknownExtension(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.txt")
	os.WriteFile(path, []byte(sampleDocJSON()), 0o644)

	// Unknown extension falls back to ParseJSON.
	doc, err := Load(path)
	if err != nil {
		t.Fatalf("Load unknown ext: %v", err)
	}
	if doc.FlowDSL != "1.0.0" {
		t.Errorf("FlowDSL = %q", doc.FlowDSL)
	}
}

func TestDocumentWithComponents(t *testing.T) {
	raw := `{
		"flowdsl": "1.0.0",
		"info": {"title": "Components", "version": "1.0.0"},
		"flows": {
			"f": {
				"entrypoints": [{"message": {"name": "e"}}],
				"nodes": {"n": {"$ref": "#/components/nodes/Shared"}},
				"edges": []
			}
		},
		"components": {
			"events": {"UserCreated": {"name": "user.created", "summary": "User was created"}},
			"packets": {"UserPacket": {"name": "user_data", "summary": "User data packet"}},
			"nodes": {"Shared": {"operationId": "shared_op", "runtime": {"handler": "pkg.Shared"}}},
			"policies": {"FastDirect": {"mode": "direct"}}
		}
	}`

	doc, err := ParseJSON(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseJSON with components: %v", err)
	}

	if doc.Components == nil {
		t.Fatal("Components should not be nil")
	}
	if len(doc.Components.Events) != 1 {
		t.Errorf("Events len = %d", len(doc.Components.Events))
	}
	if len(doc.Components.Packets) != 1 {
		t.Errorf("Packets len = %d", len(doc.Components.Packets))
	}
	if len(doc.Components.Nodes) != 1 {
		t.Errorf("Nodes len = %d", len(doc.Components.Nodes))
	}
	if len(doc.Components.Policies) != 1 {
		t.Errorf("Policies len = %d", len(doc.Components.Policies))
	}
}

func TestDocumentWithServers(t *testing.T) {
	raw := `{
		"flowdsl": "1.0.0",
		"info": {"title": "Servers", "version": "1.0.0"},
		"servers": {
			"prod": {"url": "kafka://broker:9092", "protocol": "kafka"},
			"dev": {"url": "redis://localhost:6379", "protocol": "redis"}
		},
		"flows": {
			"f": {
				"entrypoints": [{"message": {"name": "e"}}],
				"nodes": {"n": {"operationId": "op", "runtime": {"handler": "h"}}},
				"edges": []
			}
		}
	}`

	doc, err := ParseJSON(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseJSON with servers: %v", err)
	}
	if len(doc.Servers) != 2 {
		t.Errorf("Servers len = %d", len(doc.Servers))
	}
	if doc.Servers["prod"].Protocol != "kafka" {
		t.Errorf("prod protocol = %q", doc.Servers["prod"].Protocol)
	}
}

package node

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestParseManifest(t *testing.T) {
	raw := `{
		"id": "test/my-node",
		"name": "My Node",
		"version": "1.0.0",
		"summary": "A test node",
		"kind": "action",
		"language": "go",
		"author": {"name": "Test"},
		"license": "MIT",
		"published": true,
		"runtime": {
			"handler": "pkg.MyNode",
			"supports": ["proc", "grpc"]
		},
		"inputs": [{"name": "In", "description": "input port"}],
		"outputs": [{"name": "Out"}],
		"tags": ["test"]
	}`

	m, err := ParseManifest([]byte(raw))
	if err != nil {
		t.Fatalf("ParseManifest: %v", err)
	}
	if m.ID != "test/my-node" {
		t.Errorf("ID = %q; want test/my-node", m.ID)
	}
	if m.Name != "My Node" {
		t.Errorf("Name = %q; want My Node", m.Name)
	}
	if m.Kind != KindAction {
		t.Errorf("Kind = %q; want action", m.Kind)
	}
	if len(m.Inputs) != 1 || m.Inputs[0].Name != "In" {
		t.Errorf("Inputs = %v", m.Inputs)
	}
	if len(m.Outputs) != 1 {
		t.Errorf("Outputs = %v", m.Outputs)
	}
	if len(m.Runtime.Supports) != 2 {
		t.Errorf("Supports = %v", m.Runtime.Supports)
	}
}

func TestParseManifestMissingID(t *testing.T) {
	raw := `{"name": "X", "version": "1.0.0"}`
	_, err := ParseManifest([]byte(raw))
	if err == nil {
		t.Fatal("expected error for missing id")
	}
}

func TestParseManifestMissingName(t *testing.T) {
	raw := `{"id": "test/x", "version": "1.0.0"}`
	_, err := ParseManifest([]byte(raw))
	if err == nil {
		t.Fatal("expected error for missing name")
	}
}

func TestParseManifestInvalidJSON(t *testing.T) {
	_, err := ParseManifest([]byte(`{invalid`))
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestWriteAndLoadManifest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.flowdsl-node.json")

	m := &Manifest{
		ID:       "test/roundtrip",
		Name:     "Roundtrip",
		Version:  "0.1.0",
		Summary:  "test roundtrip",
		Kind:     KindTransform,
		Language: LangGo,
		Author:   Author{Name: "Test"},
		License:  "MIT",
		Runtime: Runtime{
			Handler:  "pkg.RoundtripNode",
			Supports: []Protocol{ProtoProc},
		},
		Inputs:  []Port{{Name: "In"}},
		Outputs: []Port{{Name: "Out"}},
	}

	if err := WriteManifest(m, path); err != nil {
		t.Fatalf("WriteManifest: %v", err)
	}

	loaded, err := LoadManifest(path)
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}

	if loaded.ID != m.ID {
		t.Errorf("loaded ID = %q; want %q", loaded.ID, m.ID)
	}
	if loaded.Kind != m.Kind {
		t.Errorf("loaded Kind = %q; want %q", loaded.Kind, m.Kind)
	}
}

func TestLoadManifestsFromDir(t *testing.T) {
	dir := t.TempDir()

	// Write two manifests and one non-manifest file.
	for _, name := range []string{"a.flowdsl-node.json", "b.flowdsl-node.json", "readme.txt"} {
		path := filepath.Join(dir, name)
		if name == "readme.txt" {
			os.WriteFile(path, []byte("not a manifest"), 0o644)
			continue
		}
		data, _ := json.Marshal(&Manifest{
			ID:   "test/" + name[:1],
			Name: "Node " + name[:1],
		})
		os.WriteFile(path, data, 0o644)
	}

	manifests, err := LoadManifestsFromDir(dir)
	if err != nil {
		t.Fatalf("LoadManifestsFromDir: %v", err)
	}
	if len(manifests) != 2 {
		t.Errorf("got %d manifests; want 2", len(manifests))
	}
}

func TestMarshalManifest(t *testing.T) {
	m := &Manifest{ID: "test/marshal", Name: "Marshal Test"}
	data, err := MarshalManifest(m)
	if err != nil {
		t.Fatalf("MarshalManifest: %v", err)
	}
	if len(data) == 0 {
		t.Error("marshaled data should not be empty")
	}
	// Should be valid JSON
	var check map[string]any
	if err := json.Unmarshal(data, &check); err != nil {
		t.Errorf("marshaled data is not valid JSON: %v", err)
	}
}

func TestBuiltinManifests(t *testing.T) {
	manifests, err := BuiltinManifests()
	if err != nil {
		t.Fatalf("BuiltinManifests: %v", err)
	}
	if len(manifests) < 2 {
		t.Fatalf("expected at least 2 builtin manifests, got %d", len(manifests))
	}

	ids := make(map[string]bool)
	for _, m := range manifests {
		ids[m.ID] = true
		if m.Kind != KindSource {
			t.Errorf("builtin %s: expected kind source, got %s", m.ID, m.Kind)
		}
		if len(m.Outputs) == 0 {
			t.Errorf("builtin %s: expected at least one output port", m.ID)
		}
	}

	if !ids["flowdsl/http-source"] {
		t.Error("missing builtin flowdsl/http-source")
	}
	if !ids["flowdsl/grpc-source"] {
		t.Error("missing builtin flowdsl/grpc-source")
	}
}

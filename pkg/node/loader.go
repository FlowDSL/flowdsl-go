package node

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// LoadManifest reads a .flowdsl-node.json file and returns a Manifest.
func LoadManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("node: read manifest %s: %w", path, err)
	}
	return ParseManifest(data)
}

// ParseManifest decodes JSON bytes into a Manifest.
func ParseManifest(data []byte) (*Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("node: parse manifest: %w", err)
	}
	if m.ID == "" {
		return nil, fmt.Errorf("node: manifest missing required field 'id'")
	}
	if m.Name == "" {
		return nil, fmt.Errorf("node: manifest missing required field 'name'")
	}
	return &m, nil
}

// LoadManifestsFromDir loads all .flowdsl-node.json files from a directory.
func LoadManifestsFromDir(dir string) ([]*Manifest, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("node: read dir %s: %w", dir, err)
	}

	var manifests []*Manifest
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if !strings.HasSuffix(entry.Name(), ".flowdsl-node.json") {
			continue
		}
		m, err := LoadManifest(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		manifests = append(manifests, m)
	}
	return manifests, nil
}

// MarshalManifest encodes a Manifest to indented JSON.
func MarshalManifest(m *Manifest) ([]byte, error) {
	return json.MarshalIndent(m, "", "  ")
}

// WriteManifest writes a Manifest as a .flowdsl-node.json file.
func WriteManifest(m *Manifest, path string) error {
	data, err := MarshalManifest(m)
	if err != nil {
		return fmt.Errorf("node: marshal manifest: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("node: mkdir for manifest: %w", err)
	}
	return os.WriteFile(path, data, 0o644)
}

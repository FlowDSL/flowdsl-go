package spec

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Load reads a FlowDSL document from the given path.
// Supports .flowdsl.json and .flowdsl.yaml extensions.
func Load(path string) (*Document, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("spec: open %s: %w", path, err)
	}
	defer f.Close()

	ext := strings.ToLower(filepath.Ext(path))
	// Handle double extensions like .flowdsl.json
	base := strings.TrimSuffix(path, ext)
	if strings.HasSuffix(base, ".flowdsl") {
		ext = ".flowdsl" + ext
	}

	switch ext {
	case ".flowdsl.json", ".json":
		return ParseJSON(f)
	case ".flowdsl.yaml", ".flowdsl.yml", ".yaml", ".yml":
		return ParseYAML(f)
	default:
		// Try JSON first, fall back to YAML.
		return ParseJSON(f)
	}
}

// ParseJSON reads a FlowDSL document from a JSON reader.
func ParseJSON(r io.Reader) (*Document, error) {
	var doc Document
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		// Retry without strict mode for documents with extensions.
		return parseJSONLenient(r, err)
	}
	return &doc, nil
}

func parseJSONLenient(r io.Reader, originalErr error) (*Document, error) {
	// If the reader is seekable, try again without DisallowUnknownFields.
	if seeker, ok := r.(io.Seeker); ok {
		if _, err := seeker.Seek(0, io.SeekStart); err == nil {
			var doc Document
			if err := json.NewDecoder(r).Decode(&doc); err != nil {
				return nil, fmt.Errorf("spec: parse JSON: %w", err)
			}
			return &doc, nil
		}
	}
	return nil, fmt.Errorf("spec: parse JSON: %w", originalErr)
}

// ParseYAML reads a FlowDSL document from a YAML reader.
// Note: YAML parsing requires an external dependency. This implementation
// parses via JSON by first reading the full body. For production use,
// import a YAML library and decode directly.
func ParseYAML(r io.Reader) (*Document, error) {
	// Read all bytes.
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("spec: read YAML: %w", err)
	}

	// Simple YAML-as-JSON fallback: if it looks like JSON, parse as JSON.
	trimmed := strings.TrimSpace(string(data))
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var doc Document
		if err := json.Unmarshal(data, &doc); err != nil {
			return nil, fmt.Errorf("spec: parse YAML (as JSON): %w", err)
		}
		return &doc, nil
	}

	// For actual YAML, we need a yaml decoder. Since this SDK has zero
	// external deps, we return a clear error directing users to use JSON
	// or import a YAML adapter.
	return nil, fmt.Errorf("spec: YAML parsing requires the yamlloader adapter — use JSON format or import github.com/flowdsl/flowdsl-go/pkg/spec/yamlloader")
}

// MarshalJSON encodes a Document to indented JSON.
func MarshalJSON(doc *Document) ([]byte, error) {
	return json.MarshalIndent(doc, "", "  ")
}

// WriteJSON writes a Document to a file as JSON.
func WriteJSON(doc *Document, path string) error {
	data, err := MarshalJSON(doc)
	if err != nil {
		return fmt.Errorf("spec: marshal: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("spec: mkdir: %w", err)
	}
	return os.WriteFile(path, data, 0o644)
}

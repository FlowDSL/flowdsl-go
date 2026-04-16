package node

import (
	"embed"
	"fmt"
	"strings"
)

//go:embed manifests/*.flowdsl-node.json
var builtinFS embed.FS

// BuiltinManifests returns the node manifests bundled with the FlowDSL SDK.
// These are generic source nodes (http-source, grpc-source) that any
// runtime can implement.
func BuiltinManifests() ([]*Manifest, error) {
	entries, err := builtinFS.ReadDir("manifests")
	if err != nil {
		return nil, fmt.Errorf("node: read builtin manifests: %w", err)
	}

	var manifests []*Manifest
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".flowdsl-node.json") {
			continue
		}
		data, err := builtinFS.ReadFile("manifests/" + entry.Name())
		if err != nil {
			return nil, fmt.Errorf("node: read builtin %s: %w", entry.Name(), err)
		}
		m, err := ParseManifest(data)
		if err != nil {
			return nil, fmt.Errorf("node: parse builtin %s: %w", entry.Name(), err)
		}
		manifests = append(manifests, m)
	}
	return manifests, nil
}

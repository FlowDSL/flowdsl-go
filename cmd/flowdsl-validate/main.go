// Command flowdsl-validate validates FlowDSL documents (.flowdsl.json).
//
// Usage:
//
//	flowdsl-validate path/to/flow.flowdsl.json [...]
//
// Exit codes:
//
//	0 — all documents valid
//	1 — one or more documents have errors
//	2 — usage error (no files specified)
package main

import (
	"fmt"
	"os"

	"github.com/flowdsl/flowdsl-go/pkg/spec"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "usage: flowdsl-validate <file.flowdsl.json> [...]\n")
		os.Exit(2)
	}

	hasErrors := false

	for _, path := range os.Args[1:] {
		doc, err := spec.Load(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ERROR %s: %v\n", path, err)
			hasErrors = true
			continue
		}

		result := spec.Validate(doc)

		if len(result.Diagnostics) == 0 {
			fmt.Printf("OK    %s\n", path)
			continue
		}

		for _, d := range result.Diagnostics {
			prefix := "WARN "
			if d.Severity == spec.SeverityError {
				prefix = "ERROR"
				hasErrors = true
			}
			fmt.Printf("%s %s: [%s] %s — %s\n", prefix, path, d.Code, d.Path, d.Message)
		}
	}

	if hasErrors {
		os.Exit(1)
	}
}

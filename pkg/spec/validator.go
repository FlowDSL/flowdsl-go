package spec

import (
	"fmt"
	"regexp"
	"strings"
)

// Severity classifies a diagnostic message.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Diagnostic is a single validation message.
type Diagnostic struct {
	Severity Severity `json:"severity"`
	Code     string   `json:"code"`
	Path     string   `json:"path"`
	Message  string   `json:"message"`
}

func (d Diagnostic) String() string {
	return fmt.Sprintf("[%s] %s: %s (%s)", d.Severity, d.Path, d.Message, d.Code)
}

// ValidationResult holds the outcome of a Validate call.
type ValidationResult struct {
	Diagnostics []Diagnostic
}

// HasErrors returns true if any diagnostic is an error.
func (r *ValidationResult) HasErrors() bool {
	for _, d := range r.Diagnostics {
		if d.Severity == SeverityError {
			return true
		}
	}
	return false
}

// Errors returns only error-severity diagnostics.
func (r *ValidationResult) Errors() []Diagnostic {
	var out []Diagnostic
	for _, d := range r.Diagnostics {
		if d.Severity == SeverityError {
			out = append(out, d)
		}
	}
	return out
}

// Warnings returns only warning-severity diagnostics.
func (r *ValidationResult) Warnings() []Diagnostic {
	var out []Diagnostic
	for _, d := range r.Diagnostics {
		if d.Severity == SeverityWarning {
			out = append(out, d)
		}
	}
	return out
}

func (r *ValidationResult) addError(code, path, msg string) {
	r.Diagnostics = append(r.Diagnostics, Diagnostic{
		Severity: SeverityError, Code: code, Path: path, Message: msg,
	})
}

func (r *ValidationResult) addWarning(code, path, msg string) {
	r.Diagnostics = append(r.Diagnostics, Diagnostic{
		Severity: SeverityWarning, Code: code, Path: path, Message: msg,
	})
}

// Validate checks a FlowDSL document for structural correctness and
// reference integrity.
//
// Error codes:
//
//	FDL001 — document is nil
//	FDL002 — flowdsl version is empty or unsupported
//	FDL003 — info.title is empty
//	FDL004 — info.version is empty
//	FDL005 — no flows defined
//	FDL010 — flow has no entrypoints
//	FDL011 — flow has no nodes
//	FDL012 — flow has no edges
//	FDL020 — node missing operationId
//	FDL021 — node operationId has invalid format
//	FDL022 — node missing runtime
//	FDL023 — node kind is not recognised
//	FDL030 — edge references unknown source node
//	FDL031 — edge references unknown target node
//	FDL032 — edge delivery mode is not recognised
//	FDL040 — server protocol is not recognised
//	FDL050 — component node has same issues as inline nodes
func Validate(doc *Document) *ValidationResult {
	r := &ValidationResult{}

	if doc == nil {
		r.addError("FDL001", "", "document is nil")
		return r
	}

	// Version
	if doc.FlowDSL == "" {
		r.addError("FDL002", "flowdsl", "flowdsl version is empty")
	} else if doc.FlowDSL != "1.0.0" {
		r.addWarning("FDL002", "flowdsl", fmt.Sprintf("unsupported flowdsl version %q (expected 1.0.0)", doc.FlowDSL))
	}

	// Info
	if doc.Info.Title == "" {
		r.addError("FDL003", "info.title", "title is required")
	}
	if doc.Info.Version == "" {
		r.addWarning("FDL004", "info.version", "version is recommended")
	}

	// Flows
	if len(doc.Flows) == 0 {
		r.addError("FDL005", "flows", "at least one flow is required")
	}

	// Servers
	for name, srv := range doc.Servers {
		if !validServerProtocols[srv.Protocol] {
			r.addWarning("FDL040", fmt.Sprintf("servers.%s.protocol", name),
				fmt.Sprintf("unrecognised protocol %q", srv.Protocol))
		}
	}

	// Build component node lookup for $ref resolution.
	componentNodes := make(map[string]bool)
	if doc.Components != nil {
		for name := range doc.Components.Nodes {
			componentNodes["#/components/nodes/"+name] = true
		}
		// Validate component nodes.
		for name, n := range doc.Components.Nodes {
			validateNode(r, fmt.Sprintf("components.nodes.%s", name), n)
		}
	}

	// Validate each flow.
	for flowID, flow := range doc.Flows {
		prefix := fmt.Sprintf("flows.%s", flowID)

		if len(flow.Entrypoints) == 0 {
			r.addError("FDL010", prefix+".entrypoints", "flow has no entrypoints")
		}
		if len(flow.Nodes) == 0 {
			r.addError("FDL011", prefix+".nodes", "flow has no nodes")
		}
		if len(flow.Edges) == 0 {
			r.addWarning("FDL012", prefix+".edges", "flow has no edges")
		}

		// Validate nodes.
		nodeIDs := make(map[string]bool, len(flow.Nodes))
		for nodeID, node := range flow.Nodes {
			nodeIDs[nodeID] = true

			// If it's a $ref, check component exists.
			if node.Ref != "" {
				if !componentNodes[node.Ref] {
					r.addWarning("FDL050", fmt.Sprintf("%s.nodes.%s.$ref", prefix, nodeID),
						fmt.Sprintf("$ref %q does not match a component node", node.Ref))
				}
				continue
			}

			validateNode(r, fmt.Sprintf("%s.nodes.%s", prefix, nodeID), node)
		}

		// Validate edges.
		for i, edge := range flow.Edges {
			ePath := fmt.Sprintf("%s.edges[%d]", prefix, i)

			if edge.From != "" && !nodeIDs[edge.From] {
				r.addError("FDL030", ePath+".from",
					fmt.Sprintf("edge references unknown source node %q", edge.From))
			}
			if edge.To != "" && !nodeIDs[edge.To] {
				r.addError("FDL031", ePath+".to",
					fmt.Sprintf("edge references unknown target node %q", edge.To))
			}
			if edge.Delivery != nil && edge.Delivery.Mode != "" {
				if !validDeliveryModes[edge.Delivery.Mode] {
					r.addWarning("FDL032", ePath+".delivery.mode",
						fmt.Sprintf("unrecognised delivery mode %q", edge.Delivery.Mode))
				}
			}
		}
	}

	return r
}

var operationIDPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func validateNode(r *ValidationResult, path string, n Node) {
	if n.OperationID == "" {
		r.addError("FDL020", path+".operationId", "operationId is required")
	} else if !operationIDPattern.MatchString(n.OperationID) {
		r.addWarning("FDL021", path+".operationId",
			fmt.Sprintf("operationId %q should match ^[a-z][a-z0-9_]*$", n.OperationID))
	}

	if n.Runtime.Handler == "" && n.Runtime.Language == "" {
		r.addWarning("FDL022", path+".runtime", "runtime is empty")
	}

	if n.Kind != "" && !validNodeKinds[strings.ToLower(n.Kind)] {
		r.addWarning("FDL023", path+".kind",
			fmt.Sprintf("unrecognised node kind %q", n.Kind))
	}
}

var validNodeKinds = map[string]bool{
	"source": true, "transform": true, "router": true, "llm": true,
	"action": true, "checkpoint": true, "publish": true, "terminal": true,
	"integration": true, "subworkflow": true,
}

var validDeliveryModes = map[string]bool{
	"direct": true, "ephemeral": true, "checkpoint": true,
	"durable": true, "stream": true,
}

var validServerProtocols = map[string]bool{
	"hybrid": true, "kafka": true, "redis": true, "mongo": true,
	"http": true, "grpc": true,
}

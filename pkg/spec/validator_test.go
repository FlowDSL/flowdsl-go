package spec

import "testing"

func validDoc() *Document {
	return &Document{
		FlowDSL: "1.0.0",
		Info:    Info{Title: "Test Flow", Version: "1.0.0"},
		Flows: map[string]Flow{
			"my_flow": {
				Entrypoints: []Entrypoint{{Message: MessageRef{Name: "start"}}},
				Nodes: map[string]Node{
					"a": {OperationID: "do_a", Runtime: NodeRuntime{Handler: "pkg.A", Language: "go"}},
					"b": {OperationID: "do_b", Runtime: NodeRuntime{Handler: "pkg.B", Language: "go"}},
				},
				Edges: []Edge{{From: "a", To: "b"}},
			},
		},
	}
}

func TestValidateValidDocument(t *testing.T) {
	r := Validate(validDoc())
	if r.HasErrors() {
		t.Errorf("expected no errors; got %v", r.Errors())
	}
	if len(r.Warnings()) != 0 {
		t.Errorf("expected no warnings; got %v", r.Warnings())
	}
}

func TestValidateNilDocument(t *testing.T) {
	r := Validate(nil)
	if !r.HasErrors() {
		t.Fatal("expected error for nil document")
	}
	if r.Errors()[0].Code != "FDL001" {
		t.Errorf("code = %q; want FDL001", r.Errors()[0].Code)
	}
}

func TestValidateMissingVersion(t *testing.T) {
	doc := validDoc()
	doc.FlowDSL = ""
	r := Validate(doc)
	if !hasCode(r, "FDL002") {
		t.Error("expected FDL002 for missing version")
	}
}

func TestValidateUnsupportedVersion(t *testing.T) {
	doc := validDoc()
	doc.FlowDSL = "2.0.0"
	r := Validate(doc)
	if !hasWarningCode(r, "FDL002") {
		t.Error("expected FDL002 warning for unsupported version")
	}
}

func TestValidateMissingTitle(t *testing.T) {
	doc := validDoc()
	doc.Info.Title = ""
	r := Validate(doc)
	if !hasCode(r, "FDL003") {
		t.Error("expected FDL003")
	}
}

func TestValidateMissingInfoVersion(t *testing.T) {
	doc := validDoc()
	doc.Info.Version = ""
	r := Validate(doc)
	if !hasWarningCode(r, "FDL004") {
		t.Error("expected FDL004 warning")
	}
}

func TestValidateNoFlows(t *testing.T) {
	doc := validDoc()
	doc.Flows = nil
	r := Validate(doc)
	if !hasCode(r, "FDL005") {
		t.Error("expected FDL005")
	}
}

func TestValidateFlowNoEntrypoints(t *testing.T) {
	doc := validDoc()
	doc.Flows["my_flow"] = Flow{
		Nodes: map[string]Node{"a": {OperationID: "do_a", Runtime: NodeRuntime{Handler: "h"}}},
		Edges: []Edge{},
	}
	r := Validate(doc)
	if !hasCode(r, "FDL010") {
		t.Error("expected FDL010")
	}
}

func TestValidateFlowNoNodes(t *testing.T) {
	doc := validDoc()
	doc.Flows["my_flow"] = Flow{
		Entrypoints: []Entrypoint{{Message: MessageRef{Name: "start"}}},
		Edges:       []Edge{},
	}
	r := Validate(doc)
	if !hasCode(r, "FDL011") {
		t.Error("expected FDL011")
	}
}

func TestValidateFlowNoEdges(t *testing.T) {
	doc := validDoc()
	f := doc.Flows["my_flow"]
	f.Edges = nil
	doc.Flows["my_flow"] = f
	r := Validate(doc)
	if !hasWarningCode(r, "FDL012") {
		t.Error("expected FDL012 warning")
	}
}

func TestValidateNodeMissingOperationID(t *testing.T) {
	doc := validDoc()
	f := doc.Flows["my_flow"]
	f.Nodes["bad"] = Node{Runtime: NodeRuntime{Handler: "h"}}
	doc.Flows["my_flow"] = f
	r := Validate(doc)
	if !hasCode(r, "FDL020") {
		t.Error("expected FDL020")
	}
}

func TestValidateNodeInvalidOperationID(t *testing.T) {
	doc := validDoc()
	f := doc.Flows["my_flow"]
	f.Nodes["bad"] = Node{OperationID: "Bad-Name!", Runtime: NodeRuntime{Handler: "h"}}
	doc.Flows["my_flow"] = f
	r := Validate(doc)
	if !hasWarningCode(r, "FDL021") {
		t.Error("expected FDL021 warning")
	}
}

func TestValidateNodeEmptyRuntime(t *testing.T) {
	doc := validDoc()
	f := doc.Flows["my_flow"]
	f.Nodes["bad"] = Node{OperationID: "empty_rt"}
	doc.Flows["my_flow"] = f
	r := Validate(doc)
	if !hasWarningCode(r, "FDL022") {
		t.Error("expected FDL022 warning")
	}
}

func TestValidateNodeUnknownKind(t *testing.T) {
	doc := validDoc()
	f := doc.Flows["my_flow"]
	f.Nodes["bad"] = Node{OperationID: "unkn", Kind: "wacky", Runtime: NodeRuntime{Handler: "h"}}
	doc.Flows["my_flow"] = f
	r := Validate(doc)
	if !hasWarningCode(r, "FDL023") {
		t.Error("expected FDL023 warning")
	}
}

func TestValidateEdgeUnknownSource(t *testing.T) {
	doc := validDoc()
	f := doc.Flows["my_flow"]
	f.Edges = append(f.Edges, Edge{From: "nonexistent", To: "a"})
	doc.Flows["my_flow"] = f
	r := Validate(doc)
	if !hasCode(r, "FDL030") {
		t.Error("expected FDL030")
	}
}

func TestValidateEdgeUnknownTarget(t *testing.T) {
	doc := validDoc()
	f := doc.Flows["my_flow"]
	f.Edges = append(f.Edges, Edge{From: "a", To: "nonexistent"})
	doc.Flows["my_flow"] = f
	r := Validate(doc)
	if !hasCode(r, "FDL031") {
		t.Error("expected FDL031")
	}
}

func TestValidateEdgeInvalidDeliveryMode(t *testing.T) {
	doc := validDoc()
	f := doc.Flows["my_flow"]
	f.Edges = []Edge{{From: "a", To: "b", Delivery: &DeliveryPolicy{Mode: "magic"}}}
	doc.Flows["my_flow"] = f
	r := Validate(doc)
	if !hasWarningCode(r, "FDL032") {
		t.Error("expected FDL032 warning")
	}
}

func TestValidateValidDeliveryModes(t *testing.T) {
	for _, mode := range []string{"direct", "ephemeral", "checkpoint", "durable", "stream"} {
		doc := validDoc()
		f := doc.Flows["my_flow"]
		f.Edges = []Edge{{From: "a", To: "b", Delivery: &DeliveryPolicy{Mode: mode}}}
		doc.Flows["my_flow"] = f
		r := Validate(doc)
		if hasWarningCode(r, "FDL032") {
			t.Errorf("delivery mode %q should be valid", mode)
		}
	}
}

func TestValidateServerUnknownProtocol(t *testing.T) {
	doc := validDoc()
	doc.Servers = map[string]Server{"prod": {URL: "x", Protocol: "ftp"}}
	r := Validate(doc)
	if !hasWarningCode(r, "FDL040") {
		t.Error("expected FDL040 warning")
	}
}

func TestValidateComponentRefValid(t *testing.T) {
	doc := validDoc()
	doc.Components = &Components{
		Nodes: map[string]Node{
			"Shared": {OperationID: "shared_node", Runtime: NodeRuntime{Handler: "pkg.Shared"}},
		},
	}
	f := doc.Flows["my_flow"]
	f.Nodes["ref_node"] = Node{Ref: "#/components/nodes/Shared"}
	doc.Flows["my_flow"] = f

	r := Validate(doc)
	if hasWarningCode(r, "FDL050") {
		t.Error("valid $ref should not trigger FDL050")
	}
}

func TestValidateComponentRefInvalid(t *testing.T) {
	doc := validDoc()
	f := doc.Flows["my_flow"]
	f.Nodes["ref_node"] = Node{Ref: "#/components/nodes/Missing"}
	doc.Flows["my_flow"] = f

	r := Validate(doc)
	if !hasWarningCode(r, "FDL050") {
		t.Error("expected FDL050 for missing $ref")
	}
}

func TestValidateAllNodeKinds(t *testing.T) {
	kinds := []string{"source", "transform", "router", "llm", "action",
		"checkpoint", "publish", "terminal", "integration", "subworkflow"}
	for _, k := range kinds {
		doc := validDoc()
		f := doc.Flows["my_flow"]
		f.Nodes["x"] = Node{OperationID: "op_x", Kind: k, Runtime: NodeRuntime{Handler: "h"}}
		doc.Flows["my_flow"] = f
		r := Validate(doc)
		if hasWarningCode(r, "FDL023") {
			t.Errorf("kind %q should be valid", k)
		}
	}
}

func TestDiagnosticString(t *testing.T) {
	d := Diagnostic{
		Severity: SeverityError,
		Code:     "FDL001",
		Path:     "root",
		Message:  "test error",
	}
	s := d.String()
	if s != "[error] root: test error (FDL001)" {
		t.Errorf("Diagnostic.String() = %q", s)
	}
}

func TestValidationResultErrorsAndWarnings(t *testing.T) {
	r := &ValidationResult{
		Diagnostics: []Diagnostic{
			{Severity: SeverityError, Code: "E1"},
			{Severity: SeverityWarning, Code: "W1"},
			{Severity: SeverityError, Code: "E2"},
		},
	}
	if !r.HasErrors() {
		t.Error("should have errors")
	}
	if len(r.Errors()) != 2 {
		t.Errorf("Errors() len = %d; want 2", len(r.Errors()))
	}
	if len(r.Warnings()) != 1 {
		t.Errorf("Warnings() len = %d; want 1", len(r.Warnings()))
	}
}

// helpers

func hasCode(r *ValidationResult, code string) bool {
	for _, d := range r.Errors() {
		if d.Code == code {
			return true
		}
	}
	return false
}

func hasWarningCode(r *ValidationResult, code string) bool {
	for _, d := range r.Warnings() {
		if d.Code == code {
			return true
		}
	}
	return false
}

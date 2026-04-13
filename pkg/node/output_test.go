package node

import "testing"

func TestNodeOutputSendChaining(t *testing.T) {
	out := NodeOutput{}.
		SendMap("urgent", map[string]any{"priority": "P0"}).
		SendMap("normal", map[string]any{"priority": "P2"})

	if !out.HasPort("urgent") {
		t.Error("should have urgent port")
	}
	if !out.HasPort("normal") {
		t.Error("should have normal port")
	}
	if out.HasPort("missing") {
		t.Error("should not have missing port")
	}

	p := out.Packet("urgent")
	if p == nil {
		t.Fatal("urgent packet should not be nil")
	}
	if s := p.GetStringOr("priority", ""); s != "P0" {
		t.Errorf("urgent priority = %q; want P0", s)
	}
}

func TestNodeOutputEmpty(t *testing.T) {
	var out NodeOutput
	if !out.IsEmpty() {
		t.Error("zero-value NodeOutput should be empty")
	}
	if out.HasPort("any") {
		t.Error("zero-value should not have any port")
	}
	if len(out.Packets()) != 0 {
		t.Error("zero-value Packets() should return empty map")
	}
}

func TestNodeOutputSendOverwrites(t *testing.T) {
	out := NodeOutput{}.
		SendMap("out", map[string]any{"v": "first"}).
		SendMap("out", map[string]any{"v": "second"})

	p := out.Packet("out")
	if s := p.GetStringOr("v", ""); s != "second" {
		t.Errorf("overwritten port value = %q; want second", s)
	}
}

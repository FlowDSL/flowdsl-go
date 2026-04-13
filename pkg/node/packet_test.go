package node

import "testing"

func TestNewPacket(t *testing.T) {
	p := NewPacket(map[string]any{
		"name":    "test",
		"count":   int64(42),
		"rate":    3.14,
		"active":  true,
		"tags":    []any{"a", "b"},
		"nested":  map[string]any{"key": "value"},
	})

	// GetString
	if s, ok := p.GetString("name"); !ok || s != "test" {
		t.Errorf("GetString(name) = %q, %v; want test, true", s, ok)
	}
	if _, ok := p.GetString("missing"); ok {
		t.Error("GetString(missing) should return false")
	}

	// GetStringOr
	if s := p.GetStringOr("name", "default"); s != "test" {
		t.Errorf("GetStringOr(name) = %q; want test", s)
	}
	if s := p.GetStringOr("missing", "default"); s != "default" {
		t.Errorf("GetStringOr(missing) = %q; want default", s)
	}

	// GetInt
	if n, ok := p.GetInt("count"); !ok || n != 42 {
		t.Errorf("GetInt(count) = %d, %v; want 42, true", n, ok)
	}

	// GetFloat
	if f, ok := p.GetFloat("rate"); !ok || f != 3.14 {
		t.Errorf("GetFloat(rate) = %f, %v; want 3.14, true", f, ok)
	}

	// GetBool
	if b, ok := p.GetBool("active"); !ok || !b {
		t.Errorf("GetBool(active) = %v, %v; want true, true", b, ok)
	}

	// GetSlice
	if sl, ok := p.GetSlice("tags"); !ok || len(sl) != 2 {
		t.Errorf("GetSlice(tags) = %v, %v; want [a b], true", sl, ok)
	}

	// GetMap
	if m, ok := p.GetMap("nested"); !ok || m["key"] != "value" {
		t.Errorf("GetMap(nested) = %v, %v; want {key:value}, true", m, ok)
	}

	// Has
	if !p.Has("name") {
		t.Error("Has(name) should be true")
	}
	if p.Has("missing") {
		t.Error("Has(missing) should be false")
	}

	// Data
	if d := p.Data(); d == nil || d["name"] != "test" {
		t.Errorf("Data() unexpected: %v", d)
	}
}

func TestNewPacketNil(t *testing.T) {
	p := NewPacket(nil)
	if p.Data() == nil {
		t.Error("NewPacket(nil) should create empty map, not nil")
	}
}

func TestGetIntFromFloat(t *testing.T) {
	// JSON numbers decode as float64
	p := NewPacket(map[string]any{"count": float64(42)})
	if n, ok := p.GetInt("count"); !ok || n != 42 {
		t.Errorf("GetInt from float64 = %d, %v; want 42, true", n, ok)
	}
}

func TestGetFloatFromInt(t *testing.T) {
	p := NewPacket(map[string]any{"rate": int(7)})
	if f, ok := p.GetFloat("rate"); !ok || f != 7.0 {
		t.Errorf("GetFloat from int = %f, %v; want 7.0, true", f, ok)
	}
}

func TestGetStringWrongType(t *testing.T) {
	p := NewPacket(map[string]any{"count": 42})
	if _, ok := p.GetString("count"); ok {
		t.Error("GetString on int should return false")
	}
}

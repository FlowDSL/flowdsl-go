package node

import "testing"

func TestSettingsGetString(t *testing.T) {
	s := Settings{"host": "localhost", "port": 8080}

	if v, ok := s.GetString("host"); !ok || v != "localhost" {
		t.Errorf("GetString(host) = %q, %v; want localhost, true", v, ok)
	}
	if _, ok := s.GetString("port"); ok {
		t.Error("GetString on int should return false")
	}
	if _, ok := s.GetString("missing"); ok {
		t.Error("GetString(missing) should return false")
	}
}

func TestSettingsGetStringOr(t *testing.T) {
	s := Settings{"host": "localhost"}
	if v := s.GetStringOr("host", "default"); v != "localhost" {
		t.Errorf("got %q; want localhost", v)
	}
	if v := s.GetStringOr("missing", "default"); v != "default" {
		t.Errorf("got %q; want default", v)
	}
}

func TestSettingsGetInt(t *testing.T) {
	s := Settings{"port": float64(8080), "exact": int64(42)}

	if v, ok := s.GetInt("port"); !ok || v != 8080 {
		t.Errorf("GetInt(port) from float64 = %d, %v", v, ok)
	}
	if v, ok := s.GetInt("exact"); !ok || v != 42 {
		t.Errorf("GetInt(exact) from int64 = %d, %v", v, ok)
	}
}

func TestSettingsGetBool(t *testing.T) {
	s := Settings{"enabled": true}
	if v, ok := s.GetBool("enabled"); !ok || !v {
		t.Errorf("GetBool(enabled) = %v, %v", v, ok)
	}
}

func TestSettingsGetFloat(t *testing.T) {
	s := Settings{"rate": 3.14}
	if v, ok := s.GetFloat("rate"); !ok || v != 3.14 {
		t.Errorf("GetFloat(rate) = %f, %v", v, ok)
	}
}

func TestSettingsGetStringSlice(t *testing.T) {
	// []any is how JSON unmarshal produces arrays
	s := Settings{"tags": []any{"a", "b", "c"}}
	sl, ok := s.GetStringSlice("tags")
	if !ok || len(sl) != 3 || sl[0] != "a" {
		t.Errorf("GetStringSlice(tags) = %v, %v", sl, ok)
	}

	// Native []string
	s2 := Settings{"tags": []string{"x", "y"}}
	sl2, ok := s2.GetStringSlice("tags")
	if !ok || len(sl2) != 2 {
		t.Errorf("GetStringSlice native = %v, %v", sl2, ok)
	}
}

func TestSettingsGetStringSliceMixed(t *testing.T) {
	// Mixed types should fail
	s := Settings{"tags": []any{"a", 42}}
	_, ok := s.GetStringSlice("tags")
	if ok {
		t.Error("GetStringSlice with mixed types should return false")
	}
}

func TestSettingsHas(t *testing.T) {
	s := Settings{"key": "value"}
	if !s.Has("key") {
		t.Error("Has(key) should be true")
	}
	if s.Has("missing") {
		t.Error("Has(missing) should be false")
	}
}

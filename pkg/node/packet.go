package node

import "fmt"

// Packet wraps a key-value data map with typed accessor methods.
// Packets flow between nodes on named ports.
type Packet interface {
	// GetString returns the string value for the key, or ("", false) if missing or wrong type.
	GetString(key string) (string, bool)

	// GetStringOr returns the string value for the key, or defaultVal if missing.
	GetStringOr(key, defaultVal string) string

	// GetInt returns the int64 value for the key.
	GetInt(key string) (int64, bool)

	// GetFloat returns the float64 value for the key.
	GetFloat(key string) (float64, bool)

	// GetBool returns the bool value for the key.
	GetBool(key string) (bool, bool)

	// GetMap returns a nested map for the key.
	GetMap(key string) (map[string]any, bool)

	// GetSlice returns a slice for the key.
	GetSlice(key string) ([]any, bool)

	// Data returns the raw underlying map.
	Data() map[string]any

	// Has returns true if the key exists.
	Has(key string) bool
}

// NewPacket creates a Packet from a map.
func NewPacket(data map[string]any) Packet {
	if data == nil {
		data = make(map[string]any)
	}
	return &mapPacket{data: data}
}

// mapPacket is the default Packet implementation backed by a map.
type mapPacket struct {
	data map[string]any
}

func (p *mapPacket) GetString(key string) (string, bool) {
	v, ok := p.data[key]
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

func (p *mapPacket) GetStringOr(key, defaultVal string) string {
	if s, ok := p.GetString(key); ok {
		return s
	}
	return defaultVal
}

func (p *mapPacket) GetInt(key string) (int64, bool) {
	v, ok := p.data[key]
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case float64:
		return int64(n), true
	case float32:
		return int64(n), true
	default:
		return 0, false
	}
}

func (p *mapPacket) GetFloat(key string) (float64, bool) {
	v, ok := p.data[key]
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int64:
		return float64(n), true
	case int:
		return float64(n), true
	default:
		return 0, false
	}
}

func (p *mapPacket) GetBool(key string) (bool, bool) {
	v, ok := p.data[key]
	if !ok {
		return false, false
	}
	b, ok := v.(bool)
	return b, ok
}

func (p *mapPacket) GetMap(key string) (map[string]any, bool) {
	v, ok := p.data[key]
	if !ok {
		return nil, false
	}
	m, ok := v.(map[string]any)
	return m, ok
}

func (p *mapPacket) GetSlice(key string) ([]any, bool) {
	v, ok := p.data[key]
	if !ok {
		return nil, false
	}
	s, ok := v.([]any)
	return s, ok
}

func (p *mapPacket) Data() map[string]any {
	return p.data
}

func (p *mapPacket) Has(key string) bool {
	_, ok := p.data[key]
	return ok
}

func (p *mapPacket) String() string {
	return fmt.Sprintf("Packet(%v)", p.data)
}

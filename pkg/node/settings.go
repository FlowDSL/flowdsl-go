package node

// Settings is a typed wrapper around a node's static configuration map.
// Settings are defined in the flow document and passed to NodeHandler.Init.
type Settings map[string]any

// GetString returns the string value for the key.
func (s Settings) GetString(key string) (string, bool) {
	v, ok := s[key]
	if !ok {
		return "", false
	}
	str, ok := v.(string)
	return str, ok
}

// GetStringOr returns the string value for the key, or defaultVal if missing.
func (s Settings) GetStringOr(key, defaultVal string) string {
	if str, ok := s.GetString(key); ok {
		return str
	}
	return defaultVal
}

// GetInt returns the int64 value for the key.
func (s Settings) GetInt(key string) (int64, bool) {
	v, ok := s[key]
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
	default:
		return 0, false
	}
}

// GetBool returns the bool value for the key.
func (s Settings) GetBool(key string) (bool, bool) {
	v, ok := s[key]
	if !ok {
		return false, false
	}
	b, ok := v.(bool)
	return b, ok
}

// GetFloat returns the float64 value for the key.
func (s Settings) GetFloat(key string) (float64, bool) {
	v, ok := s[key]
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

// GetStringSlice returns a []string for the key.
// Handles both []string and []any containing strings.
func (s Settings) GetStringSlice(key string) ([]string, bool) {
	v, ok := s[key]
	if !ok {
		return nil, false
	}
	switch sl := v.(type) {
	case []string:
		return sl, true
	case []any:
		result := make([]string, 0, len(sl))
		for _, item := range sl {
			if str, ok := item.(string); ok {
				result = append(result, str)
			} else {
				return nil, false
			}
		}
		return result, true
	default:
		return nil, false
	}
}

// Has returns true if the key exists.
func (s Settings) Has(key string) bool {
	_, ok := s[key]
	return ok
}

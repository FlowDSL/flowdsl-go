package revision

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrExternalRef is returned when a $ref points outside the document (an
// externalDocs import such as "openapi:billing#/components/schemas/Invoice")
// and the Resolver has no External function.
var ErrExternalRef = errors.New("revision: external $ref needs a resolver")

// ExternalResolver returns the schema an external $ref points to, normally
// by reading the revision's schema snapshot (never the live URL).
type ExternalResolver func(ref string) (any, error)

// Resolver follows $ref values inside one FlowDSL document.
type Resolver struct {
	Doc      map[string]any
	External ExternalResolver
}

// IsLocalRef reports whether ref points inside the same document.
func IsLocalRef(ref string) bool { return strings.HasPrefix(ref, "#/") || ref == "#" }

// RefOf returns the $ref string of v, if v is an object with one.
func RefOf(v any) (string, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return "", false
	}
	s, ok := m["$ref"].(string)
	return s, ok
}

// Pointer returns the value a local reference ("#/components/packets/X")
// points to.
func (r Resolver) Pointer(ref string) (any, error) {
	if !IsLocalRef(ref) {
		return nil, fmt.Errorf("revision: %q is not a local reference", ref)
	}
	var cur any = r.Doc
	if ref == "#" {
		return cur, nil
	}
	for _, raw := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
		tok := strings.ReplaceAll(strings.ReplaceAll(raw, "~1", "/"), "~0", "~")
		switch c := cur.(type) {
		case map[string]any:
			v, ok := c[tok]
			if !ok {
				return nil, fmt.Errorf("revision: %s: %q not found", ref, tok)
			}
			cur = v
		case []any:
			i, err := strconv.Atoi(tok)
			if err != nil || i < 0 || i >= len(c) {
				return nil, fmt.Errorf("revision: %s: bad index %q", ref, tok)
			}
			cur = c[i]
		default:
			return nil, fmt.Errorf("revision: %s: cannot descend into %T", ref, cur)
		}
	}
	return cur, nil
}

// Deref follows $ref chains until it reaches a value that is not a
// reference. Local references only; an external reference is returned
// through External.
func (r Resolver) Deref(v any) (any, error) {
	seen := map[string]bool{}
	for {
		ref, ok := RefOf(v)
		if !ok {
			return v, nil
		}
		if seen[ref] {
			return nil, fmt.Errorf("revision: $ref cycle at %s", ref)
		}
		seen[ref] = true
		if !IsLocalRef(ref) {
			return r.external(ref)
		}
		next, err := r.Pointer(ref)
		if err != nil {
			return nil, err
		}
		v = next
	}
}

// Message resolves a FlowDSL MessageRef ({"$ref": …} or {"schema": …}) to
// the JSON Schema of its payload, with every reference inside it expanded.
// A reference to a FlowDSL event resolves to the event's payload.
func (r Resolver) Message(m any) (any, error) {
	return r.message(m, map[string]bool{})
}

func (r Resolver) message(m any, stack map[string]bool) (any, error) {
	obj, ok := m.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("revision: message reference must be an object, got %T", m)
	}
	if ref, ok := obj["$ref"].(string); ok {
		return r.expandRef(ref, stack)
	}
	if s, ok := obj["schema"]; ok {
		return r.expand(s, stack)
	}
	return nil, errors.New("revision: message reference has neither $ref nor schema")
}

// Expand returns a copy of schema with every $ref replaced by its target.
// A reference cycle is an error: an interface must be finite.
func (r Resolver) Expand(schema any) (any, error) {
	return r.expand(schema, map[string]bool{})
}

func (r Resolver) expand(v any, stack map[string]bool) (any, error) {
	switch t := v.(type) {
	case map[string]any:
		if ref, ok := t["$ref"].(string); ok {
			return r.expandRef(ref, stack)
		}
		out := make(map[string]any, len(t))
		for k, child := range t {
			e, err := r.expand(child, stack)
			if err != nil {
				return nil, err
			}
			out[k] = e
		}
		return out, nil
	case []any:
		out := make([]any, len(t))
		for i, child := range t {
			e, err := r.expand(child, stack)
			if err != nil {
				return nil, err
			}
			out[i] = e
		}
		return out, nil
	default:
		return v, nil
	}
}

func (r Resolver) expandRef(ref string, stack map[string]bool) (any, error) {
	if stack[ref] {
		return nil, fmt.Errorf("revision: $ref cycle at %s", ref)
	}
	stack[ref] = true
	defer delete(stack, ref)

	if !IsLocalRef(ref) {
		target, err := r.external(ref)
		if err != nil {
			return nil, err
		}
		return r.expand(target, stack)
	}
	target, err := r.Pointer(ref)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(ref, "#/components/events/") && strings.Count(ref, "/") == 3 {
		ev, ok := target.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("revision: %s is not an event object", ref)
		}
		payload, ok := ev["payload"]
		if !ok {
			return map[string]any{}, nil
		}
		return r.message(payload, stack)
	}
	return r.expand(target, stack)
}

func (r Resolver) external(ref string) (any, error) {
	if r.External == nil {
		return nil, fmt.Errorf("%w: %s", ErrExternalRef, ref)
	}
	return r.External(ref)
}

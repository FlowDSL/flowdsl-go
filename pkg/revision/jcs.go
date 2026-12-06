package revision

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"unicode/utf16"
	"unicode/utf8"
)

// ParseJSON decodes a JSON document into plain Go values (map[string]any,
// []any, string, float64, bool, nil), the input shape Canonicalize expects.
//
// It is stricter than encoding/json: a duplicate key in any object, invalid
// UTF-8, a number that is not a finite IEEE 754 double, and trailing data
// after the document are all errors. The FlowDSL revision recipe requires
// this (spec "Revisions" §1): two parsers must never disagree about which
// value a document holds.
func ParseJSON(data []byte) (any, error) {
	if !utf8.Valid(data) {
		return nil, errors.New("revision: document is not valid UTF-8")
	}
	if err := checkSurrogateEscapes(data); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := parseValue(dec, "")
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("revision: trailing data after the document")
	}
	return v, nil
}

// checkSurrogateEscapes rejects a \u escape that encodes a lone UTF-16
// surrogate. encoding/json would silently turn it into U+FFFD, and other
// parsers keep it as is, so two tools would hash different strings.
func checkSurrogateEscapes(data []byte) error {
	inString := false
	for i := 0; i < len(data); i++ {
		c := data[i]
		if !inString {
			if c == '"' {
				inString = true
			}
			continue
		}
		switch c {
		case '"':
			inString = false
		case '\\':
			if i+1 >= len(data) {
				return nil // the decoder reports the truncation
			}
			if data[i+1] != 'u' {
				i++
				continue
			}
			r, ok := hex4(data, i+2)
			if !ok {
				return nil // the decoder reports the bad escape
			}
			switch {
			case r >= 0xD800 && r <= 0xDBFF:
				if i+11 < len(data) && data[i+6] == '\\' && data[i+7] == 'u' {
					if lo, ok := hex4(data, i+8); ok && lo >= 0xDC00 && lo <= 0xDFFF {
						i += 11
						continue
					}
				}
				return fmt.Errorf("revision: lone surrogate escape \\u%04x at byte %d", r, i)
			case r >= 0xDC00 && r <= 0xDFFF:
				return fmt.Errorf("revision: lone surrogate escape \\u%04x at byte %d", r, i)
			}
			i += 5
		}
	}
	return nil
}

func hex4(data []byte, at int) (rune, bool) {
	if at+4 > len(data) {
		return 0, false
	}
	var r rune
	for _, c := range data[at : at+4] {
		r <<= 4
		switch {
		case c >= '0' && c <= '9':
			r |= rune(c - '0')
		case c >= 'a' && c <= 'f':
			r |= rune(c-'a') + 10
		case c >= 'A' && c <= 'F':
			r |= rune(c-'A') + 10
		default:
			return 0, false
		}
	}
	return r, true
}

func parseValue(dec *json.Decoder, path string) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("revision: parse %s: %w", pathOrRoot(path), err)
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			obj := map[string]any{}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, fmt.Errorf("revision: parse %s: %w", pathOrRoot(path), err)
				}
				key, ok := kt.(string)
				if !ok {
					return nil, fmt.Errorf("revision: parse %s: object key is not a string", pathOrRoot(path))
				}
				if _, dup := obj[key]; dup {
					return nil, fmt.Errorf("revision: duplicate key %q at %s", key, pathOrRoot(path))
				}
				child, err := parseValue(dec, path+"/"+escapePointer(key))
				if err != nil {
					return nil, err
				}
				obj[key] = child
			}
			if _, err := dec.Token(); err != nil { // '}'
				return nil, fmt.Errorf("revision: parse %s: %w", pathOrRoot(path), err)
			}
			return obj, nil
		case '[':
			arr := []any{}
			for i := 0; dec.More(); i++ {
				child, err := parseValue(dec, path+"/"+strconv.Itoa(i))
				if err != nil {
					return nil, err
				}
				arr = append(arr, child)
			}
			if _, err := dec.Token(); err != nil { // ']'
				return nil, fmt.Errorf("revision: parse %s: %w", pathOrRoot(path), err)
			}
			return arr, nil
		}
		return nil, fmt.Errorf("revision: parse %s: unexpected %v", pathOrRoot(path), t)
	case json.Number:
		f, err := strconv.ParseFloat(string(t), 64)
		if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
			return nil, fmt.Errorf("revision: number %s at %s is not a finite double", t, pathOrRoot(path))
		}
		return f, nil
	default: // string, bool, nil
		return t, nil
	}
}

// Canonicalize returns the RFC 8785 (JSON Canonicalization Scheme) form of v.
//
// v must be built from map[string]any, []any, string, bool, nil and numbers
// (float64, float32, int kinds, uint kinds, json.Number). Other types,
// including structs, are rejected: convert them with ToValue first so the
// bytes never depend on Go struct tags or field order.
func Canonicalize(v any) ([]byte, error) {
	var buf bytes.Buffer
	if err := writeCanonical(&buf, v, ""); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ToValue converts any JSON-marshalable Go value (a struct, a typed map) to
// plain values by a JSON round trip through ParseJSON.
func ToValue(v any) (any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("revision: marshal: %w", err)
	}
	return ParseJSON(b)
}

func writeCanonical(buf *bytes.Buffer, v any, path string) error {
	switch t := v.(type) {
	case nil:
		buf.WriteString("null")
	case bool:
		if t {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case string:
		return writeString(buf, t, path)
	case float64:
		return writeNumber(buf, t, path)
	case float32:
		return writeNumber(buf, float64(t), path)
	case int:
		return writeNumber(buf, float64(t), path)
	case int8:
		return writeNumber(buf, float64(t), path)
	case int16:
		return writeNumber(buf, float64(t), path)
	case int32:
		return writeNumber(buf, float64(t), path)
	case int64:
		return writeNumber(buf, float64(t), path)
	case uint:
		return writeNumber(buf, float64(t), path)
	case uint8:
		return writeNumber(buf, float64(t), path)
	case uint16:
		return writeNumber(buf, float64(t), path)
	case uint32:
		return writeNumber(buf, float64(t), path)
	case uint64:
		return writeNumber(buf, float64(t), path)
	case json.Number:
		f, err := strconv.ParseFloat(string(t), 64)
		if err != nil {
			return fmt.Errorf("revision: number %s at %s: %w", t, pathOrRoot(path), err)
		}
		return writeNumber(buf, f, path)
	case []any:
		buf.WriteByte('[')
		for i, e := range t {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeCanonical(buf, e, path+"/"+strconv.Itoa(i)); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			if !utf8.ValidString(k) {
				return fmt.Errorf("revision: key at %s is not valid UTF-8", pathOrRoot(path))
			}
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return lessUTF16(keys[i], keys[j]) })
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeString(buf, k, path); err != nil {
				return err
			}
			buf.WriteByte(':')
			if err := writeCanonical(buf, t[k], path+"/"+escapePointer(k)); err != nil {
				return err
			}
		}
		buf.WriteByte('}')
	default:
		return fmt.Errorf("revision: unsupported type %T at %s (use ToValue)", v, pathOrRoot(path))
	}
	return nil
}

// writeNumber writes f the way ECMAScript's Number.prototype.toString does,
// which is what RFC 8785 §3.2.2.3 requires.
func writeNumber(buf *bytes.Buffer, f float64, path string) error {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return fmt.Errorf("revision: number at %s is not finite", pathOrRoot(path))
	}
	if f == 0 { // also -0
		buf.WriteByte('0')
		return nil
	}
	abs := math.Abs(f)
	format := byte('f')
	if abs < 1e-6 || abs >= 1e21 {
		format = 'e'
	}
	s := strconv.FormatFloat(f, format, -1, 64)
	if format == 'e' {
		// Go writes "1e-07" and "1e+21"; ECMAScript writes "1e-7" and "1e+21".
		if n := len(s); n >= 4 && s[n-4] == 'e' && s[n-2] == '0' {
			s = s[:n-2] + s[n-1:]
		}
	}
	buf.WriteString(s)
	return nil
}

// writeString escapes only what RFC 8785 §3.2.2.2 requires: '"', '\\' and
// control characters below U+0020. Everything else is written as UTF-8.
func writeString(buf *bytes.Buffer, s string, path string) error {
	if !utf8.ValidString(s) {
		return fmt.Errorf("revision: string at %s is not valid UTF-8", pathOrRoot(path))
	}
	buf.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '"':
			buf.WriteString(`\"`)
		case '\\':
			buf.WriteString(`\\`)
		case '\b':
			buf.WriteString(`\b`)
		case '\f':
			buf.WriteString(`\f`)
		case '\n':
			buf.WriteString(`\n`)
		case '\r':
			buf.WriteString(`\r`)
		case '\t':
			buf.WriteString(`\t`)
		default:
			if c < 0x20 {
				fmt.Fprintf(buf, `\u%04x`, c)
			} else {
				buf.WriteByte(c)
			}
		}
	}
	buf.WriteByte('"')
	return nil
}

// lessUTF16 orders strings by their UTF-16 code units (RFC 8785 §3.2.3).
func lessUTF16(a, b string) bool {
	ua := utf16.Encode([]rune(a))
	ub := utf16.Encode([]rune(b))
	for i := 0; i < len(ua) && i < len(ub); i++ {
		if ua[i] != ub[i] {
			return ua[i] < ub[i]
		}
	}
	return len(ua) < len(ub)
}

func escapePointer(s string) string {
	var b []byte
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '~':
			b = append(b, '~', '0')
		case '/':
			b = append(b, '~', '1')
		default:
			b = append(b, s[i])
		}
	}
	return string(b)
}

func pathOrRoot(p string) string {
	if p == "" {
		return "/"
	}
	return p
}

package compat

import (
	"encoding/json"
	"strings"
	"testing"
)

const baseManifest = `{
  "id": "flowdsl/mail-label", "name": "Label email", "version": "0.1.0",
  "kind": "action", "language": "go",
  "runtime": {"handler": "mail.label"},
  "inputs": [{"name": "in", "schema": {"type": "object", "required": ["messageId"], "properties": {"messageId": {"type": "string"}, "label": {"type": "string"}}}}],
  "outputs": [{"name": "done", "schema": {"type": "object", "properties": {"status": {"enum": ["labelled", "skipped"]}}}}],
  "settingsSchema": {"type": "object", "required": ["account"], "properties": {
    "account": {"type": "string", "title": "Mailbox"},
    "createMissing": {"type": "boolean", "default": true, "title": "Create missing labels"}}},
  "minRuntimeVersion": "0.2.0",
  "x-scopes": {"microsoft-365": ["Mail.ReadWrite"]}
}`

func manifest(t *testing.T, mutate func(m map[string]any)) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(baseManifest), &m); err != nil {
		t.Fatal(err)
	}
	if mutate != nil {
		mutate(m)
	}
	return m
}

func TestCompareManifests(t *testing.T) {
	cases := []struct {
		name string
		m    func(m map[string]any)
		want Class
	}{
		{"version only", func(m map[string]any) { m["version"] = "0.1.1" }, None},
		{"copy", func(m map[string]any) { m["name"] = "Label an email"; m["tags"] = []any{"mail"} }, Patch},
		{"new optional setting", func(m map[string]any) {
			at(t, m, "settingsSchema/properties")["folder"] = map[string]any{"type": "string"}
		}, Minor},
		{"new required setting, no default", func(m map[string]any) {
			at(t, m, "settingsSchema/properties")["folder"] = map[string]any{"type": "string", "title": "Folder"}
			at(t, m, "settingsSchema")["required"] = []any{"account", "folder"}
		}, Breaking},
		{"setting type changed", func(m map[string]any) {
			at(t, m, "settingsSchema/properties/createMissing")["type"] = "string"
		}, Breaking},
		{"input port accepts more", func(m map[string]any) {
			at(t, m, "inputs/0/schema")["required"] = []any{}
		}, Minor},
		{"input port requires more", func(m map[string]any) {
			at(t, m, "inputs/0/schema")["required"] = []any{"messageId", "label"}
		}, Breaking},
		{"output port can say more", func(m map[string]any) {
			at(t, m, "outputs/0/schema/properties/status")["enum"] = []any{"labelled", "skipped", "failed"}
		}, Breaking},
		{"output port removed", func(m map[string]any) { m["outputs"] = []any{} }, Breaking},
		{"new scope", func(m map[string]any) {
			m["x-scopes"] = map[string]any{"microsoft-365": []any{"Mail.ReadWrite", "Mail.Send"}}
		}, Breaking},
		{"scope dropped", func(m map[string]any) { m["x-scopes"] = map[string]any{} }, Minor},
		{"min runtime raised", func(m map[string]any) { m["minRuntimeVersion"] = "0.3.0" }, Minor},
		{"min runtime lowered", func(m map[string]any) { m["minRuntimeVersion"] = "0.1.0" }, Patch},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, err := CompareManifests(manifest(t, nil), manifest(t, c.m))
			if err != nil {
				t.Fatal(err)
			}
			expect(t, r, c.want)
		})
	}

	r, _ := CompareManifests(manifest(t, nil), manifest(t, func(m map[string]any) {
		m["x-scopes"] = map[string]any{"microsoft-365": []any{"Mail.ReadWrite", "Mail.Send"}, "google": []any{"gmail.send"}}
	}))
	if len(r.Consent.NewScopes) != 2 || r.Consent.NewScopes[0].Provider != "google" || r.Consent.NewScopes[0].Node != "flowdsl/mail-label" {
		t.Fatalf("consent %+v", r.Consent.NewScopes)
	}
	r, _ = CompareManifests(manifest(t, nil), manifest(t, func(m map[string]any) {
		at(t, m, "settingsSchema/properties")["folder"] = map[string]any{"type": "string", "title": "Folder"}
		at(t, m, "settingsSchema")["required"] = []any{"account", "folder"}
	}))
	if len(r.Consent.NewRequiredInputs) != 1 || r.Consent.NewRequiredInputs[0].Ask != "Folder" {
		t.Fatalf("consent %+v", r.Consent.NewRequiredInputs)
	}
}

func TestCheckBump(t *testing.T) {
	ok := []struct {
		from, to string
		c        Class
	}{
		{"1.2.3", "1.2.4", Patch},
		{"1.2.3", "1.3.0", Minor},
		{"1.2.3", "2.0.0", Breaking},
		{"1.2.3", "2.0.0", Patch}, // larger than needed is fine
		{"0.1.0", "0.1.1", Minor},
		{"0.1.0", "0.2.0", Breaking},
		{"1.2.3", "2.0.0-beta.1", Breaking},
		{"2.0.0-beta.1", "2.0.0", Patch},
	}
	for _, c := range ok {
		if err := CheckBump(c.from, c.to, c.c); err != nil {
			t.Errorf("%s -> %s %s: %v", c.from, c.to, c.c, err)
		}
	}
	bad := []struct {
		from, to string
		c        Class
	}{
		{"1.2.3", "1.2.4", Minor},
		{"1.2.3", "1.3.0", Breaking},
		{"0.1.0", "0.1.1", Breaking},
		{"1.2.3", "1.2.3", Patch},
		{"1.2.3", "1.2.2", Patch},
		{"1.2", "1.3.0", Patch},
	}
	for _, c := range bad {
		err := CheckBump(c.from, c.to, c.c)
		if err == nil {
			t.Errorf("%s -> %s %s: want error", c.from, c.to, c.c)
		} else if c.from == "1.2.3" && c.to == "1.2.4" && !strings.Contains(err.Error(), "needs a minor bump") {
			t.Errorf("message: %v", err)
		}
	}
}

func TestClassJSON(t *testing.T) {
	b, _ := json.Marshal(Report{Class: Breaking})
	if !strings.Contains(string(b), `"class":"breaking"`) {
		t.Fatal(string(b))
	}
	var c Class
	if err := json.Unmarshal([]byte(`"minor"`), &c); err != nil || c != Minor {
		t.Fatal(c, err)
	}
	if err := json.Unmarshal([]byte(`"huge"`), &c); err == nil {
		t.Fatal("want error")
	}
}

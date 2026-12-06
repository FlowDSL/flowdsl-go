// Package compat computes how compatible one revision of a FlowDSL document
// is with an earlier one, and what a person running the earlier one would
// have to agree to before moving to the later one.
//
// The class is computed, never declared: a publisher who forgets that a new
// node needs a new permission still gets a breaking change with a consent
// item. The rules are in the spec, docs/reference/revisions.md
// ("Compatibility").
//
// Packets follow the usual direction rule:
//   - a packet the flow accepts (an entrypoint, a consumed message) may get
//     looser, never stricter;
//   - a packet the flow produces (a sub-flow's output, a published event)
//     may get stricter, never looser.
//
// Anything the classifier has no rule for is at least "minor", so an
// unknown change is never applied as a silent patch.
//
// Profiles (such as a marketplace profile with setup questions and
// approvals) add their own rules through Extension.
package compat

import (
	"encoding/json"
	"fmt"
	"sort"
)

// Class is the compatibility class of a change or of a whole report.
type Class int

const (
	// None means the two revisions are equivalent.
	None Class = iota
	// Patch changes copy, layout or delivery tuning only.
	Patch
	// Minor changes behaviour without breaking a contract.
	Minor
	// Breaking breaks a contract, or needs the person's consent or answers.
	Breaking
)

var classNames = [...]string{"none", "patch", "minor", "breaking"}

func (c Class) String() string {
	if c < None || c > Breaking {
		return fmt.Sprintf("Class(%d)", int(c))
	}
	return classNames[c]
}

// ParseClass parses "none", "patch", "minor" or "breaking".
func ParseClass(s string) (Class, error) {
	for i, n := range classNames {
		if n == s {
			return Class(i), nil
		}
	}
	return None, fmt.Errorf("compat: unknown class %q", s)
}

func (c Class) MarshalJSON() ([]byte, error) { return json.Marshal(c.String()) }

func (c *Class) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	v, err := ParseClass(s)
	if err != nil {
		return err
	}
	*c = v
	return nil
}

// Change kinds produced by this package. Extensions may add their own.
const (
	KindPacketSchema     = "packet_schema"     // a packet, event or schema changed
	KindNodeAdded        = "node_added"        // a node was added to a flow
	KindNodeRemoved      = "node_removed"      // a node was removed from a flow
	KindNodeRenamed      = "node_renamed"      // a node's operationId changed
	KindNode             = "node"              // a node's kind, runtime, ports or idempotency changed
	KindEntrypoint       = "entrypoint"        // a flow or entrypoint was added, removed or re-typed
	KindFlowOutputs      = "flow_outputs"      // the set of nodes a flow ends at changed
	KindEdge             = "edge"              // routing changed: an edge or its condition
	KindPolicy           = "policy"            // delivery, retry, timeout or defaults
	KindCopy             = "copy"              // titles, summaries, descriptions, tags, x-ui
	KindManifestVersion  = "manifest_version"  // a locked node manifest moved
	KindSubflowInterface = "subflow_interface" // a locked sub-flow moved
	KindSchemaConsumed   = "schema_consumed"   // a consumed OpenAPI or AsyncAPI snapshot changed
	KindScopeAdded       = "scope_added"       // a new permission scope is needed
	KindScopeRemoved     = "scope_removed"     // a permission scope is no longer needed
	KindInputAdded       = "input_added"       // a setting or setup question was added
	KindInputRemoved     = "input_removed"     // a setting or setup question was removed
	KindInputDefault     = "input_default_removed"
	KindInputChanged     = "input_changed" // a setting's type, enum or requiredness changed
	KindRuntime          = "runtime"       // the runtime requirement changed
	KindOther            = "other"         // no specific rule; at least minor
)

// Change is one classified difference.
type Change struct {
	Kind   string `json:"kind"`
	Class  Class  `json:"class"`
	Path   string `json:"path"` // JSON Pointer into the document, "/lock/…" for the lock
	Detail string `json:"detail,omitempty"`
}

// ScopeConsent is a permission scope the new revision needs that the old
// one did not.
type ScopeConsent struct {
	Provider string `json:"provider"`
	Scope    string `json:"scope"`
	Node     string `json:"node"`
}

// InputConsent is a new answer the person has to give.
type InputConsent struct {
	ID  string `json:"id"`
	Ask string `json:"ask"`
}

// ConsentItem is a profile-defined consent item (an approval removed, data
// kept longer, a different billing unit…).
type ConsentItem struct {
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
	Path   string `json:"path,omitempty"`
}

// Consent lists what the person must agree to or answer. It is separate
// from the class: an upgrade with any consent item is never automatic.
type Consent struct {
	NewScopes         []ScopeConsent `json:"newScopes"`
	NewConnections    []string       `json:"newConnections"`
	NewRequiredInputs []InputConsent `json:"newRequiredInputs"`
	Items             []ConsentItem  `json:"items"`
}

// Empty reports whether nothing needs the person.
func (c Consent) Empty() bool {
	return len(c.NewScopes) == 0 && len(c.NewConnections) == 0 && len(c.NewRequiredInputs) == 0 && len(c.Items) == 0
}

// Report is the result of a comparison.
type Report struct {
	Class   Class    `json:"class"`
	Consent Consent  `json:"consent"`
	Changes []Change `json:"changes"`
}

func newReport() *Report {
	return &Report{Consent: Consent{
		NewScopes: []ScopeConsent{}, NewConnections: []string{},
		NewRequiredInputs: []InputConsent{}, Items: []ConsentItem{},
	}, Changes: []Change{}}
}

// NewReport returns an empty report, for extensions and tests.
func NewReport() *Report { return newReport() }

// Add records a change and raises the report class if needed.
func (r *Report) Add(c Change) {
	r.Changes = append(r.Changes, c)
	if c.Class > r.Class {
		r.Class = c.Class
	}
}

// AddScope records a consent item for a new scope.
func (r *Report) AddScope(s ScopeConsent) {
	for _, e := range r.Consent.NewScopes {
		if e.Provider == s.Provider && e.Scope == s.Scope {
			return
		}
	}
	r.Consent.NewScopes = append(r.Consent.NewScopes, s)
}

// AddConnection records a consent item for a new connection.
func (r *Report) AddConnection(name string) {
	for _, e := range r.Consent.NewConnections {
		if e == name {
			return
		}
	}
	r.Consent.NewConnections = append(r.Consent.NewConnections, name)
}

// AddInput records a new answer the person must give.
func (r *Report) AddInput(in InputConsent) {
	for _, e := range r.Consent.NewRequiredInputs {
		if e.ID == in.ID {
			return
		}
	}
	r.Consent.NewRequiredInputs = append(r.Consent.NewRequiredInputs, in)
}

// AddItem records a profile-defined consent item.
func (r *Report) AddItem(it ConsentItem) {
	r.Consent.Items = append(r.Consent.Items, it)
}

// Merge adds every change and consent item of o into r.
func (r *Report) Merge(o *Report) {
	for _, c := range o.Changes {
		r.Add(c)
	}
	for _, s := range o.Consent.NewScopes {
		r.AddScope(s)
	}
	for _, c := range o.Consent.NewConnections {
		r.AddConnection(c)
	}
	for _, in := range o.Consent.NewRequiredInputs {
		r.AddInput(in)
	}
	for _, it := range o.Consent.Items {
		r.AddItem(it)
	}
}

// AutoApplicable reports whether an installation that allows upgrades up to
// allowed may take this one without asking: the class is within allowed and
// nothing needs consent.
func (r *Report) AutoApplicable(allowed Class) bool {
	return r.Class != Breaking && r.Class <= allowed && r.Consent.Empty()
}

func (r *Report) finish() {
	sort.SliceStable(r.Changes, func(i, j int) bool {
		a, b := r.Changes[i], r.Changes[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.Detail < b.Detail
	})
	// Drop exact duplicates (a component used twice reports once per path).
	out := r.Changes[:0]
	for i, c := range r.Changes {
		if i > 0 && c == r.Changes[i-1] {
			continue
		}
		out = append(out, c)
	}
	r.Changes = out
	sort.SliceStable(r.Consent.NewScopes, func(i, j int) bool {
		a, b := r.Consent.NewScopes[i], r.Consent.NewScopes[j]
		if a.Provider != b.Provider {
			return a.Provider < b.Provider
		}
		return a.Scope < b.Scope
	})
	sort.Strings(r.Consent.NewConnections)
	sort.SliceStable(r.Consent.NewRequiredInputs, func(i, j int) bool {
		return r.Consent.NewRequiredInputs[i].ID < r.Consent.NewRequiredInputs[j].ID
	})
}

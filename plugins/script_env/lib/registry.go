package lib

import (
	"context"
	"errors"
	"sync"

	"github.com/lariv-in/lariv/core"
)

// Kind classifies a registered identifier.
type Kind string

const (
	// KindStatic identifies a binding registered with RegisterStatic.
	KindStatic Kind = "static"
	// KindFunction identifies a binding registered with RegisterContextual.
	KindFunction Kind = "function"
)

// Ctx is the request-time context for contextual bindings. Plugins fetch the
// database pool, filestore and similar from App themselves.
type Ctx struct {
	Context   context.Context
	App       *core.App
	SessionID *int64
}

// NativeFn is a host function callable from a script. Arguments and results use the
// JSON subset: nil, bool, int64, float64, string, []any and map[string]any.
type NativeFn func(ctx Ctx, args ...any) (any, error)

// Binding is what a contextual factory returns: a value or a function.
type Binding struct {
	Value any
	Fn    NativeFn
}

// Value wraps a static value as a Binding.
func Value(v any) Binding { return Binding{Value: v} }

// Func wraps a function as a Binding.
func Func(f NativeFn) Binding { return Binding{Fn: f} }

// Factory builds a binding per script run.
type Factory func(Ctx) Binding

// Info describes one registered identifier.
type Info struct {
	Name   string
	Kind   Kind
	Schema string
}

// Static is a resolved value binding.
type Static struct {
	Name  string
	Value any
}

// Function is a resolved callable binding.
type Function struct {
	Name string
	Fn   NativeFn
}

// Resolved holds the bindings materialized for a single script run.
type Resolved struct {
	Statics   []Static
	Functions []Function
}

type entry struct {
	name    string
	doc     string
	static  any
	factory Factory // nil for statics
}

// Registry holds bindings in registration order.
type Registry struct {
	mu    sync.RWMutex
	items []entry
}

// NewRegistry returns an empty, concurrency-safe Registry.
func NewRegistry() *Registry { return &Registry{} }

// upsert replaces an existing entry in place so registration order stays stable.
func (r *Registry) upsert(e entry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.items {
		if r.items[i].name == e.name {
			r.items[i] = e
			return
		}
	}
	r.items = append(r.items, e)
}

// RegisterStatic registers a value that is the same for every run. The value is
// normalized to the JSON subset; unsupported types are rejected.
func (r *Registry) RegisterStatic(name, doc string, v any) error {
	if name == "" {
		return errors.New("script_env: empty binding name")
	}
	nv, err := Normalize(v)
	if err != nil {
		return err
	}
	r.upsert(entry{name: name, doc: doc, static: nv})
	return nil
}

// RegisterContextual registers a factory evaluated at Resolve time.
// An empty name or nil factory is silently ignored.
func (r *Registry) RegisterContextual(name, doc string, f Factory) {
	if name == "" || f == nil {
		return
	}
	r.upsert(entry{name: name, doc: doc, factory: f})
}

// snapshot copies entries under RLock so callers never invoke factories while holding the mutex.
func (r *Registry) snapshot() []entry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]entry(nil), r.items...)
}

// AllNames lists registered names in registration order.
func (r *Registry) AllNames() []string {
	items := r.snapshot()
	out := make([]string, len(items))
	for i, e := range items {
		out[i] = e.name
	}
	return out
}

// Lookup returns the kind and docs of a registered name.
func (r *Registry) Lookup(name string) (Info, bool) {
	for _, e := range r.snapshot() {
		if e.name == name {
			k := KindStatic
			if e.factory != nil {
				k = KindFunction
			}
			return Info{Name: e.name, Kind: k, Schema: e.doc}, true
		}
	}
	return Info{}, false
}

// BindingDocs returns non-empty docs in registration order.
func (r *Registry) BindingDocs() []string {
	var out []string
	for _, e := range r.snapshot() {
		if e.doc != "" {
			out = append(out, e.doc)
		}
	}
	return out
}

// Resolve materializes static and contextual bindings for one run.
func (r *Registry) Resolve(ctx Ctx) Resolved {
	var res Resolved
	for _, e := range r.snapshot() {
		if e.factory == nil {
			res.Statics = append(res.Statics, Static{e.name, e.static})
			continue
		}
		b := e.factory(ctx)
		if b.Fn != nil {
			res.Functions = append(res.Functions, Function{e.name, b.Fn})
			continue
		}
		nv, err := Normalize(b.Value)
		if err != nil {
			continue // a bad contextual value is skipped rather than failing every run
		}
		res.Statics = append(res.Statics, Static{e.name, nv})
	}
	return res
}

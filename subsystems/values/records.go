package values

import (
	"encoding/json"
	"reflect"
	"sort"
	"sync"
)

type Property struct {
	name, kind string
	choices    []string
}

func NewProperty(name, kind string, choices []string) Property {
	return Property{name, kind, append([]string(nil), choices...)}
}
func (p Property) Name() string      { return p.name }
func (p Property) Kind() string      { return p.kind }
func (p Property) Choices() []string { return append([]string(nil), p.choices...) }

type Record struct {
	kind, id   string
	properties map[string]any
}

func NewRecord(kind, id string, properties map[string]any) Record {
	return Record{kind, id, clone(properties)}
}
func (r Record) Kind() string               { return r.kind }
func (r Record) ID() string                 { return r.id }
func (r Record) Value(name string) any      { return cloneValue(r.properties[name]) }
func (r Record) Properties() map[string]any { return clone(r.properties) }
func (r Record) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{"kind": r.kind, "id": r.id, "fields": r.properties})
}
func clone(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = cloneValue(v)
	}
	return out
}
func cloneValue(v any) any {
	if v == nil {
		return nil
	}
	return cloneReflect(reflect.ValueOf(v)).Interface()
}
func cloneReflect(v reflect.Value) reflect.Value {
	switch v.Kind() {
	case reflect.Interface:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}
		out := reflect.New(v.Type()).Elem()
		out.Set(cloneReflect(v.Elem()))
		return out
	case reflect.Map:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}
		out := reflect.MakeMapWithSize(v.Type(), v.Len())
		iter := v.MapRange()
		for iter.Next() {
			out.SetMapIndex(iter.Key(), cloneReflect(iter.Value()))
		}
		return out
	case reflect.Slice:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}
		out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := 0; i < v.Len(); i++ {
			out.Index(i).Set(cloneReflect(v.Index(i)))
		}
		return out
	default:
		return v
	}
}

type Named[T any] struct {
	mu      sync.RWMutex
	entries map[string]T
}

func (n *Named[T]) Register(name string, value T) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.entries == nil {
		n.entries = map[string]T{}
	}
	n.entries[name] = value
}
func (n *Named[T]) Get(name string) (T, bool) {
	n.mu.RLock()
	defer n.mu.RUnlock()
	v, ok := n.entries[name]
	return v, ok
}
func (n *Named[T]) Remove(name string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	_, ok := n.entries[name]
	delete(n.entries, name)
	return ok
}
func (n *Named[T]) Keys() []string {
	n.mu.RLock()
	defer n.mu.RUnlock()
	keys := make([]string, 0, len(n.entries))
	for k := range n.entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

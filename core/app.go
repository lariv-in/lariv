package core

import (
	"fmt"
	"strings"
)

// App is the shared runtime bus passed across plugin phases.
//
// It is backed by map[string]any because plugins may store arbitrary typed
// values on the bus. Phases receive *App (and nested namespaces are stored as
// *map[string]any) to avoid passing and returning a map[string]any per phase
// Begin/End call, reducing GC pressure.
//
// App.Getter, GetItem, SetItem, and PopItem are generic methods and require a
// Go toolchain supporting type parameters on methods (Go 1.27+).
type App map[string]any

// AppGetter fetches a typed value from an App.
// It mirrors getters.Getter, with *App in place of context.Context.
type AppGetter[T any] func(*App) (T, error)

// Getter returns an AppGetter that reads keys from the App it is called with.
// It follows the same layout as GetItem: every node except the leaf must be
// *map[string]any. The returned AppGetter yields an error when the key path is
// missing or the leaf value does not match type T.
func (*App) Getter[T any](keys ...string) AppGetter[T] {
	var zero T
	return func(app *App) (T, error) {
		value, ok := app.GetItem[T](keys...)
		if !ok {
			return zero, fmt.Errorf("Couldn't find the value for %s in the app", strings.Join(keys, "."))
		}
		return value, nil
	}
}

// GetItem reads a leaf value of type T at keys.
// Every intermediate node must be *map[string]any. It returns the zero value
// and false if keys is empty, any node along the path is missing or not a
// *map[string]any, or the leaf value cannot be asserted to T.
func (app *App) GetItem[T any](keys ...string) (T, bool) {
	var isOk bool = false
	var result T
	if len(keys) == 0 {
		return result, false
	}

	currentMap := (*map[string]any)(app)

	for i, currentKey := range keys {
		if i == len(keys)-1 {
			result, isOk = (*currentMap)[currentKey].(T)
			return result, isOk
		}
		currentMap, isOk = (*currentMap)[currentKey].(*map[string]any)
		if !isOk {
			return result, isOk
		}
	}

	return result, false
}

// SetItem stores value at keys on the App bus.
// Every intermediate node is expected to be *map[string]any; if an intermediate
// key is missing or holds another type, it is replaced with a new empty
// *map[string]any. Calling SetItem with no keys is a no-op.
func (app *App) SetItem[T any](value T, keys ...string) {
	currentMap := (*map[string]any)(app)

	for i, currentKey := range keys {
		if i == len(keys)-1 {
			(*currentMap)[currentKey] = value
			return
		}

		_, isChildMap := (*currentMap)[currentKey].(*map[string]any)
		if !isChildMap {
			(*currentMap)[currentKey] = &map[string]any{}
		}

		currentMap = (*currentMap)[currentKey].(*map[string]any)
	}
}

// PopItem removes and returns the leaf value of type T at keys.
// It returns (v, true) when the key exists and matches T, leaving the key
// deleted. It returns the zero value and false without modifying the App if
// keys is empty, any intermediate node is missing or not a *map[string]any, or
// the leaf value does not match T.
func (app *App) PopItem[T any](keys ...string) (T, bool) {
	var zero T
	if len(keys) == 0 {
		return zero, false
	}
	currentMap := (*map[string]any)(app)

	for i, currentKey := range keys {
		if i == len(keys)-1 {
			v, ok := (*currentMap)[currentKey].(T)
			if !ok {
				return zero, false
			}
			delete(*currentMap, currentKey)
			return v, true
		}

		nextMap, isChildMap := (*currentMap)[currentKey].(*map[string]any)
		if !isChildMap {
			return zero, false
		}

		currentMap = nextMap
	}
	return zero, false
}

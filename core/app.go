package core

import (
	"fmt"
	"strings"
)

type App map[string]any

// AppGetter fetches a value from an App.
// It mirrors getters.Getter, with *App in place of context.Context.
type AppGetter[T any] func(*App) (T, error)

// Getter returns an AppGetter that reads keys from the App it is called with.
// Assumes the same layout as GetItem: every node except the leaf is *map[string]any.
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

// Assumes that except for the leaf, all other items are *map[string]any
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

// Assumes that except for the leaf, all other items are *map[string]any, if not, it makes it a *map[string]any with an empty map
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

// Returns true when it found the item and deleted it, otherwise, returns false
// Fails when the type doesn't matches
func (app *App) PopItem[T any](keys ...string) (T, bool) {
	var zero T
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

		_, isChildMap := (*currentMap)[currentKey].(*map[string]any)
		if !isChildMap {
			(*currentMap)[currentKey] = &map[string]any{}
		}

		currentMap = (*currentMap)[currentKey].(*map[string]any)
	}
	return zero, false
}

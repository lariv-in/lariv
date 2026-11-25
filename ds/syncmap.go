package ds

import "sync"

// Check the docs for sync.Map for documentation on these methods
type SyncMap[K comparable, V any] struct {
	innerMap sync.Map
}

func (m *SyncMap[K, V]) Load(key K) (value V, ok bool) {
	v, ok := m.innerMap.Load(key)
	vT, ok1 := v.(V)
	return vT, ok && ok1
}

func (m *SyncMap[K, V]) Store(key K, value V) {
	m.innerMap.Store(key, value)
}

func (m *SyncMap[K, V]) Delete(key K) {
	m.innerMap.Delete(key)
}

func (m *SyncMap[K, V]) LoadAndDelete(key K) (value V, loaded bool) {
	v, ok := m.innerMap.LoadAndDelete(key)
	vT, ok1 := v.(V)
	return vT, ok && ok1
}

func (m *SyncMap[K, V]) LoadOrStore(key K, value V) (actual V, loaded bool) {
	v, ok := m.innerMap.LoadOrStore(key, value)
	vT, ok1 := v.(V)
	return vT, ok && ok1
}

func (m *SyncMap[K, V]) Swap(key K, value V) (previous V, loaded bool) {
	v, ok := m.innerMap.Swap(key, value)
	vT, ok1 := v.(V)
	return vT, ok && ok1
}

func (m *SyncMap[K, V]) CompareAndSwap(key K, old, new any) (swapped bool) {
	return m.innerMap.CompareAndSwap(key, old, new)
}

func (m *SyncMap[K, V]) CompareAndDelete(key K, old any) (deleted bool) {
	return m.innerMap.CompareAndDelete(key, old)
}

func (m *SyncMap[K, V]) Range(f func(key K, value V) bool) {
	m.innerMap.Range(func(k any, v any) bool {
		return f(k.(K), v.(V))
	})
}

func (m *SyncMap[K, V]) Clear() {
	m.innerMap.Clear()
}

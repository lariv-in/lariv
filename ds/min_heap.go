package ds

import (
	"iter"
	"slices"
	"unsafe"
)

type MinHeapItem[T comparable] struct {
	Priority int
	Value    T
}

type MinHeap[T comparable] []MinHeapItem[T]

func NewMinHeap[T comparable](items ...MinHeapItem[T]) MinHeap[T] {
	h := MinHeap[T](slices.Clone(items))
	for i := len(h)/2 - 1; i >= 0; i-- {
		h.siftDown(i)
	}
	return h
}

func (h *MinHeap[T]) Push(item MinHeapItem[T]) {
	*h = append(*h, item)
	h.siftUp(len(*h) - 1)
}

func (h *MinHeap[T]) Pop() (MinHeapItem[T], bool) {
	n := len(*h)
	if n == 0 {
		var zero MinHeapItem[T]
		return zero, false
	}

	top := (*h)[0]
	(*h)[0] = (*h)[n-1]
	var zero MinHeapItem[T]
	(*h)[n-1] = zero // prevent memory leak if T holds pointers
	*h = (*h)[:n-1]

	if len(*h) > 0 {
		h.siftDown(0)
	}
	return top, true
}

func (h MinHeap[T]) Peek() (MinHeapItem[T], bool) {
	if len(h) == 0 {
		var zero MinHeapItem[T]
		return zero, false
	}
	return h[0], true
}

func (h MinHeap[T]) Len() int {
	return len(h)
}

func IndexOfPtr[T any](items []T, target *T) (uint, bool) {
	if len(items) == 0 || target == nil {
		return 0, false
	}

	size := unsafe.Sizeof(items[0])
	if size == 0 {
		return 0, &items[0] == target
	}

	base := uintptr(unsafe.Pointer(&items[0]))
	ptr := uintptr(unsafe.Pointer(target))
	if ptr < base {
		return 0, false
	}

	offset := ptr - base
	if offset%size != 0 {
		return 0, false
	}

	idx := uint(offset / size)
	if idx >= uint(len(items)) {
		return 0, false
	}
	return idx, true
}

func (h *MinHeap[T]) Update(target *MinHeapItem[T], updater func(MinHeapItem[T]) MinHeapItem[T]) bool {
	targetIdx, isTargetInSlice := IndexOfPtr(*h, target)
	if !isTargetInSlice {
		return false
	}
	oldItem := (*h)[targetIdx]
	newItem := updater((*h)[targetIdx])
	(*h)[targetIdx] = newItem

	if newItem.Priority < oldItem.Priority {
		h.siftUp(int(targetIdx))
	} else if newItem.Priority > oldItem.Priority {
		h.siftDown(int(targetIdx))
	}
	return true
}

func (h *MinHeap[T]) UpdateByValue(target T, updater func(MinHeapItem[T]) MinHeapItem[T]) bool {
	for i := range *h {
		if (*h)[i].Value == target {
			targetSlicePtr := &(*h)[i]
			return h.Update(targetSlicePtr, updater)
		}
	}
	return false
}

func (h MinHeap[T]) siftUp(i int) {
	for i > 0 {
		parent := (i - 1) / 2
		if h[i].Priority >= h[parent].Priority {
			break
		}
		h[i], h[parent] = h[parent], h[i]
		i = parent
	}
}

func (h MinHeap[T]) siftDown(i int) {
	n := len(h)
	for {
		smallest := i
		left := 2*i + 1
		right := 2*i + 2

		if left < n && h[left].Priority < h[smallest].Priority {
			smallest = left
		}
		if right < n && h[right].Priority < h[smallest].Priority {
			smallest = right
		}
		if smallest == i {
			break
		}
		h[i], h[smallest] = h[smallest], h[i]
		i = smallest
	}
}

func (h *MinHeap[T]) PopIter() iter.Seq[MinHeapItem[T]] {
	return func(yield func(MinHeapItem[T]) bool) {
		for {
			item, ok := h.Pop()
			if !ok || !yield(item) {
				return
			}
		}
	}
}

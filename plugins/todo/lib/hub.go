package lib

import (
	"sync"
	"sync/atomic"
)

const fanoutCapacity = 256

// Hub fans checklist events out to the sockets watching one page.
// A page write lock keeps a snapshot from racing an update.
type Hub struct {
	mu    sync.Mutex
	pages map[int64]*pageSlot
}

type pageSlot struct {
	write sync.Mutex
	subs  map[uint64]*Subscription
	next  uint64
}

// Subscription is one socket's view of a page.
type Subscription struct {
	C      <-chan ServerEvent // Receive-only channel buffered to fanoutCapacity (256).
	ch     chan ServerEvent
	lagged atomic.Bool
	id     uint64
	pageID int64
	hub    *Hub
}

// NewHub returns an empty fanout.
func NewHub() *Hub {
	return &Hub{pages: map[int64]*pageSlot{}}
}

func (h *Hub) slot(pageID int64) *pageSlot {
	h.mu.Lock()
	defer h.mu.Unlock()
	slot, ok := h.pages[pageID]
	if !ok {
		slot = &pageSlot{subs: map[uint64]*Subscription{}}
		h.pages[pageID] = slot
	}
	return slot
}

// LockPage serializes writes and snapshot reads for one page.
func (h *Hub) LockPage(pageID int64) func() {
	slot := h.slot(pageID)
	slot.write.Lock()
	return slot.write.Unlock
}

// Subscribe registers a receiver. Subscribe before applying a sync batch so live events are not missed.
func (h *Hub) Subscribe(pageID int64) *Subscription {
	h.mu.Lock()
	defer h.mu.Unlock()
	slot, ok := h.pages[pageID]
	if !ok {
		slot = &pageSlot{subs: map[uint64]*Subscription{}}
		h.pages[pageID] = slot
	}
	slot.next++
	sub := &Subscription{
		ch:     make(chan ServerEvent, fanoutCapacity),
		id:     slot.next,
		pageID: pageID,
		hub:    h,
	}
	sub.C = sub.ch
	slot.subs[sub.id] = sub
	return sub
}

// Close drops the subscription. The channel stays open so a publisher cannot panic.
func (s *Subscription) Close() {
	if s == nil || s.hub == nil {
		return
	}
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	slot, ok := s.hub.pages[s.pageID]
	if !ok {
		return
	}
	delete(slot.subs, s.id)
}

// Lagged reports that this subscriber missed at least one event.
func (s *Subscription) Lagged() bool {
	return s.lagged.Load()
}

// Drain discards queued events and clears the lag flag. Call it while holding the page lock.
func (s *Subscription) Drain() {
	for {
		select {
		case <-s.ch:
		default:
			s.lagged.Store(false)
			return
		}
	}
}

// Publish sends event to every subscriber of the page.
// A full buffer marks that subscriber lagged and drops the event.
func (h *Hub) Publish(pageID int64, event ServerEvent) {
	h.mu.Lock()
	slot := h.pages[pageID]
	if slot == nil {
		h.mu.Unlock()
		return
	}
	subs := make([]*Subscription, 0, len(slot.subs))
	for _, sub := range slot.subs {
		subs = append(subs, sub)
	}
	h.mu.Unlock()
	for _, sub := range subs {
		if sub.lagged.Load() {
			continue
		}
		select {
		case sub.ch <- event:
		default:
			sub.lagged.Store(true)
		}
	}
}

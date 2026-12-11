// Package events is the boot log: every service reports what it does here,
// events are stored and pushed live to the web UI.
package events

import (
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/eliasthecactus/easypxe/internal/store"
)

type Hub struct {
	st   *store.Store
	mu   sync.Mutex
	subs map[chan store.Event]struct{}
}

func NewHub(st *store.Store) *Hub {
	return &Hub{st: st, subs: map[chan store.Event]struct{}{}}
}

// Emit records an event. mac and ip may be empty.
func (h *Hub) Emit(kind, level, mac, ip, format string, args ...any) {
	e := store.Event{
		Time: time.Now(), Kind: kind, Level: level, MAC: mac, IP: ip,
		Message: fmt.Sprintf(format, args...),
	}
	log.Printf("[%s] %s %s %s %s", kind, level, mac, ip, e.Message)
	if h.st != nil {
		if saved, err := h.st.AddEvent(e); err == nil {
			e = saved
		} else {
			log.Printf("events: store: %v", err)
		}
	}
	h.mu.Lock()
	for ch := range h.subs {
		select {
		case ch <- e:
		default: // slow subscriber: drop rather than block the services
		}
	}
	h.mu.Unlock()
}

func (h *Hub) Info(kind, mac, ip, format string, args ...any) {
	h.Emit(kind, "info", mac, ip, format, args...)
}
func (h *Hub) Warn(kind, mac, ip, format string, args ...any) {
	h.Emit(kind, "warn", mac, ip, format, args...)
}
func (h *Hub) Error(kind, mac, ip, format string, args ...any) {
	h.Emit(kind, "error", mac, ip, format, args...)
}

// Subscribe returns a channel of new events and a function to stop.
func (h *Hub) Subscribe() (<-chan store.Event, func()) {
	ch := make(chan store.Event, 64)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs, ch)
		h.mu.Unlock()
	}
}

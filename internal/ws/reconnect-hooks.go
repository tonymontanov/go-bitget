/*
FILE: internal/ws/reconnect-hooks.go

DESCRIPTION:
ReconnectHooks — a copy-on-write list of "the socket was re-established"
callbacks for stream clients that expose an OnXxxReconnect API on top of
one lazily-built *Conn. The list lives next to the Conn (not inside it),
so callbacks can be registered before the connection exists.

Wire ReconnectHooks.OnConnect into Config.OnConnect. Only RE-connects
are reported: the first connection of a Conn carries no state to
re-seed. Callbacks run synchronously on the Conn supervisor goroutine,
in registration order, BEFORE the read loop of the new socket starts —
they must not block (see Config.OnConnect).

The V3 / UTA stream keeps its own equivalent (uta/stream.go connSide).
*/

package ws

import (
	"sync"
	"sync/atomic"
)

// reconnectHook — one registered callback.
type reconnectHook struct {
	id uint64
	fn func()
}

// ReconnectHooks — zero value is ready to use.
type ReconnectHooks struct {
	// mu serialises Add / remove; OnConnect reads the list lock-free.
	mu     sync.Mutex
	list   atomic.Pointer[[]reconnectHook]
	nextID uint64
}

// Add registers fn and returns an idempotent remove func. A nil fn is
// ignored (the returned func is a no-op).
func (h *ReconnectHooks) Add(fn func()) (remove func()) {
	if fn == nil {
		return func() {}
	}
	h.mu.Lock()
	h.nextID++
	var id uint64 = h.nextID
	var old *[]reconnectHook = h.list.Load()
	var next []reconnectHook
	if old != nil {
		next = append(next, *old...)
	}
	next = append(next, reconnectHook{id: id, fn: fn})
	h.list.Store(&next)
	h.mu.Unlock()

	return func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		var cur *[]reconnectHook = h.list.Load()
		if cur == nil {
			return
		}
		var kept []reconnectHook = make([]reconnectHook, 0, len(*cur))
		var i int
		for i = 0; i < len(*cur); i++ {
			if (*cur)[i].id != id {
				kept = append(kept, (*cur)[i])
			}
		}
		h.list.Store(&kept)
	}
}

// OnConnect matches Config.OnConnect. It runs every registered callback
// on a re-connect and does nothing on the first connection.
func (h *ReconnectHooks) OnConnect(reconnect bool) {
	if !reconnect {
		return
	}
	var list *[]reconnectHook = h.list.Load()
	if list == nil {
		return
	}
	var i int
	for i = 0; i < len(*list); i++ {
		(*list)[i].fn()
	}
}

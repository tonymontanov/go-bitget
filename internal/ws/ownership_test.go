/*
FILE: internal/ws/ownership_test.go

DESCRIPTION:
Unit tests for Conn.UnsubscribeIfCurrent (a subscription is removed only
by its owner, never through a key reused by a newer Subscribe) and for
ReconnectHooks (re-connects only, idempotent remove, registration order).
No socket is needed: without Start the registry is exercised directly.
*/

package ws

import (
	"testing"
)

func TestUnsubscribeIfCurrent_KeepsNewerSubscriptionOfSameKey(t *testing.T) {
	var c *Conn = NewConn(Config{URL: "ws://127.0.0.1:1"}, nil, nil, nil)
	defer c.Close()
	var arg SubscriptionArg = SubscriptionArg{InstType: "USDT-FUTURES", Channel: "positions", InstID: "default"}
	var noop func(SubscriptionArg, string, []byte, int64, int64) = func(SubscriptionArg, string, []byte, int64, int64) {}
	var older *Subscription = &Subscription{Arg: arg, Handler: noop}
	var newer *Subscription = &Subscription{Arg: arg, Handler: noop}

	if err := c.Subscribe(older); err != nil {
		t.Fatalf("Subscribe(older): %v", err)
	}
	if err := c.Subscribe(newer); err != nil {
		t.Fatalf("Subscribe(newer): %v", err)
	}

	var removed bool
	var err error
	removed, err = c.UnsubscribeIfCurrent(older)
	if err != nil || removed {
		t.Fatalf("UnsubscribeIfCurrent(older) = %v, %v; want false, nil", removed, err)
	}
	c.mu.RLock()
	var current *Subscription = c.subs[arg.Key()]
	c.mu.RUnlock()
	if current != newer {
		t.Fatalf("the newer subscription was removed by the older owner")
	}

	removed, err = c.UnsubscribeIfCurrent(newer)
	if err != nil || !removed {
		t.Fatalf("UnsubscribeIfCurrent(newer) = %v, %v; want true, nil", removed, err)
	}
	c.mu.RLock()
	var left int = len(c.subs)
	c.mu.RUnlock()
	if left != 0 {
		t.Fatalf("registry still holds %d subscriptions", left)
	}
	if removed, err = c.UnsubscribeIfCurrent(nil); removed || err != nil {
		t.Fatalf("UnsubscribeIfCurrent(nil) = %v, %v", removed, err)
	}
}

func TestReconnectHooks_OnlyReconnectsInOrderAndRemove(t *testing.T) {
	var h ReconnectHooks
	var order []int
	var removeFirst func() = h.Add(func() { order = append(order, 1) })
	_ = h.Add(func() { order = append(order, 2) })
	_ = h.Add(nil)

	h.OnConnect(false)
	if len(order) != 0 {
		t.Fatalf("first connection fired hooks: %v", order)
	}
	h.OnConnect(true)
	if len(order) != 2 || order[0] != 1 || order[1] != 2 {
		t.Fatalf("hooks order = %v, want [1 2]", order)
	}
	removeFirst()
	removeFirst()
	order = order[:0]
	h.OnConnect(true)
	if len(order) != 1 || order[0] != 2 {
		t.Fatalf("after remove: %v, want [2]", order)
	}
}

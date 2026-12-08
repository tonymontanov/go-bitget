/*
FILE: spot/stream_private_reconnect_contract_test.go

DESCRIPTION:
Contract tests for the private-socket lifecycle hooks of the SPOT
StreamClient (OnPrivateReconnect / ReconnectPrivate) and for the
ownership rule of context-bound subscriptions: cancelling the ctx of
a Watch* call removes only the subscription that call registered —
never a newer one that reused the same key.
*/

package spot

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	bitget "github.com/tonymontanov/go-bitget/v2"
	spottypes "github.com/tonymontanov/go-bitget/v2/spot/types"
)

// detachGrace — time given to a ctx-watcher goroutine to act after
// its ctx was cancelled.
const detachGrace time.Duration = 200 * time.Millisecond

// dropActive closes the most recent server-side socket so the SDK
// supervisor reconnects.
func (m *streamMockServer) dropActive(t *testing.T) {
	t.Helper()
	var conn = m.activeConn()
	if conn == nil {
		t.Fatalf("no active connection to drop")
	}
	_ = conn.Close()
}

// waitSubscribe waits for the next subscribe op of the given channel.
func (m *streamMockServer) waitSubscribe(t *testing.T, channel string) {
	t.Helper()
	var deadline <-chan time.Time = time.After(2 * time.Second)
	for {
		select {
		case sub := <-m.subs:
			if sub["channel"] == channel {
				return
			}
		case <-deadline:
			t.Fatalf("subscribe %q not received", channel)
		}
	}
}

// noUnsubscribe fails when an unsubscribe op arrives within detachGrace.
func (m *streamMockServer) noUnsubscribe(t *testing.T) {
	t.Helper()
	select {
	case arg := <-m.unsubs:
		t.Fatalf("unexpected unsubscribe op: %v", arg)
	case <-time.After(detachGrace):
	}
}

func TestContract_StreamPrivate_OnPrivateReconnectAndReconnectPrivate(t *testing.T) {
	var mock *streamMockServer = newStreamMockServer(t)
	defer mock.close()
	var c *Client = makePrivateStreamClient(t, mock)

	if err := c.Stream().ReconnectPrivate("test"); err != nil {
		t.Fatalf("ReconnectPrivate before the first private subscription: %v", err)
	}
	var calls atomic.Int32
	var remove func() = c.Stream().OnPrivateReconnect(func() { calls.Add(1) })

	var err error = c.Stream().WatchOrders(context.Background(), "default", func(spottypes.OrderInfo) {}, nil)
	if err != nil {
		t.Fatalf("WatchOrders: %v", err)
	}
	mock.waitSubscribe(t, "orders")
	time.Sleep(50 * time.Millisecond)
	if calls.Load() != 0 {
		t.Fatalf("OnPrivateReconnect fired on the FIRST connection: %d", calls.Load())
	}

	// Server-side drop → relogin → resubscribe → callback.
	mock.dropActive(t)
	mock.waitSubscribe(t, "orders")
	waitFor(t, time.Second, func() bool { return calls.Load() == 1 })

	// Forced reconnect → callback again.
	waitFor(t, time.Second, func() bool { return mock.activeConn() != nil })
	if err = c.Stream().ReconnectPrivate("test"); err != nil {
		t.Fatalf("ReconnectPrivate: %v", err)
	}
	mock.waitSubscribe(t, "orders")
	waitFor(t, time.Second, func() bool { return calls.Load() == 2 })

	remove()
	mock.dropActive(t)
	mock.waitSubscribe(t, "orders")
	time.Sleep(50 * time.Millisecond)
	if calls.Load() != 2 {
		t.Fatalf("removed callback fired: %d", calls.Load())
	}

	_ = c.Stream().Close()
	err = c.Stream().ReconnectPrivate("test")
	var be *bitget.Error
	if !errors.As(err, &be) || be.Kind != bitget.ErrorKindInvalidRequest {
		t.Fatalf("ReconnectPrivate after Close: want ErrorKindInvalidRequest, got %v", err)
	}
}

// A late ctx cancellation of a replaced account subscription must not
// remove the newer subscription of the same ("default" coin) key.
func TestContract_WatchAccount_CancelOfReplacedSubscriptionKeepsNewOne(t *testing.T) {
	var mock *streamMockServer = newStreamMockServer(t)
	defer mock.close()
	var c *Client = makePrivateStreamClient(t, mock)
	defer func() { _ = c.Stream().Close() }()

	var first, second atomic.Int32
	var ctx1, ctx2 context.Context
	var cancel1, cancel2 context.CancelFunc
	ctx1, cancel1 = context.WithCancel(context.Background())
	ctx2, cancel2 = context.WithCancel(context.Background())
	defer cancel2()

	if err := c.Stream().WatchAccount(ctx1, "USDT", func(spottypes.AccountUpdate) { first.Add(1) }, nil); err != nil {
		t.Fatalf("WatchAccount #1: %v", err)
	}
	mock.waitSubscribe(t, "account")
	if err := c.Stream().WatchAccount(ctx2, "USDT", func(spottypes.AccountUpdate) { second.Add(1) }, nil); err != nil {
		t.Fatalf("WatchAccount #2: %v", err)
	}
	mock.waitSubscribe(t, "account")

	cancel1()
	mock.noUnsubscribe(t)

	mock.pushFrameWithCoin(t, "snapshot", "account", "", "default",
		[]map[string]any{{
			"coin": "USDT", "available": "1", "frozen": "0", "locked": "0",
			"limitAvailable": "0", "uTime": "1700000000050",
		}}, 1700000000050)
	waitFor(t, time.Second, func() bool { return second.Load() == 1 })
	if first.Load() != 0 {
		t.Fatalf("replaced handler received %d rows", first.Load())
	}

	// The owner's cancellation still removes its own subscription.
	cancel2()
	select {
	case arg := <-mock.unsubs:
		if arg["channel"] != "account" {
			t.Fatalf("unsubscribe of %v, want account", arg)
		}
	case <-time.After(time.Second):
		t.Fatalf("cancel of the current subscription sent no unsubscribe")
	}
}

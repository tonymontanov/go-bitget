/*
FILE: mix/stream_private_reconnect_contract_test.go

DESCRIPTION:
Contract tests for the private-socket lifecycle hooks of the MIX
StreamClient (OnPrivateReconnect / ReconnectPrivate) and for the
ownership rule of context-bound subscriptions: cancelling the ctx of
a Watch* call removes only the subscription that call registered —
never a newer one that reused the same (instType, channel, instId)
key.
*/

package mix

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	bitget "github.com/tonymontanov/go-bitget/v2"
	mixtypes "github.com/tonymontanov/go-bitget/v2/mix/types"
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

func TestContract_StreamPrivate_OnPrivateReconnect_OnlyFromSecondConnection(t *testing.T) {
	var mock *streamMockServer = newStreamMockServer(t)
	defer mock.close()
	var c *Client = makePrivateStreamClient(t, mock)
	defer func() { _ = c.Stream().Close() }()

	var calls atomic.Int32
	// Registered BEFORE the private socket exists.
	var remove func() = c.Stream().OnPrivateReconnect(func() { calls.Add(1) })

	var err error = c.Stream().WatchOrders(context.Background(), "default", func(mixtypes.OrderInfo) {}, nil)
	if err != nil {
		t.Fatalf("WatchOrders: %v", err)
	}
	mock.waitSubscribe(t, "orders")
	time.Sleep(50 * time.Millisecond)
	if calls.Load() != 0 {
		t.Fatalf("OnPrivateReconnect fired on the FIRST connection: %d", calls.Load())
	}

	// Server-side close → relogin → resubscribe → callback.
	mock.dropActive(t)
	mock.waitSubscribe(t, "orders")
	waitFor(t, time.Second, func() bool { return calls.Load() == 1 })

	remove()
	remove() // idempotent
	mock.dropActive(t)
	mock.waitSubscribe(t, "orders")
	time.Sleep(50 * time.Millisecond)
	if calls.Load() != 1 {
		t.Fatalf("removed callback fired: %d", calls.Load())
	}
}

func TestContract_StreamPrivate_ReconnectPrivate(t *testing.T) {
	var mock *streamMockServer = newStreamMockServer(t)
	defer mock.close()
	var c *Client = makePrivateStreamClient(t, mock)

	// No private socket yet: nothing to drop.
	if err := c.Stream().ReconnectPrivate("test"); err != nil {
		t.Fatalf("ReconnectPrivate before the first private subscription: %v", err)
	}

	var calls atomic.Int32
	defer c.Stream().OnPrivateReconnect(func() { calls.Add(1) })()
	var err error = c.Stream().WatchFills(context.Background(), "default", func(mixtypes.FillUpdate) {}, nil)
	if err != nil {
		t.Fatalf("WatchFills: %v", err)
	}
	mock.waitSubscribe(t, "fill")
	waitFor(t, time.Second, func() bool { return mock.activeConn() != nil })

	if err = c.Stream().ReconnectPrivate("test"); err != nil {
		t.Fatalf("ReconnectPrivate: %v", err)
	}
	mock.waitSubscribe(t, "fill")
	waitFor(t, time.Second, func() bool { return calls.Load() == 1 })

	_ = c.Stream().Close()
	err = c.Stream().ReconnectPrivate("test")
	var be *bitget.Error
	if !errors.As(err, &be) || be.Kind != bitget.ErrorKindInvalidRequest {
		t.Fatalf("ReconnectPrivate after Close: want ErrorKindInvalidRequest, got %v", err)
	}
}

// A late ctx cancellation of a replaced subscription must not remove
// the newer subscription of the same key (Z: positions on "default").
func TestContract_WatchPositions_CancelOfReplacedSubscriptionKeepsNewOne(t *testing.T) {
	var mock *streamMockServer = newStreamMockServer(t)
	defer mock.close()
	var c *Client = makePrivateStreamClient(t, mock)
	defer func() { _ = c.Stream().Close() }()

	var mu sync.Mutex
	var first, second int
	var ctx1, ctx2 context.Context
	var cancel1, cancel2 context.CancelFunc
	ctx1, cancel1 = context.WithCancel(context.Background())
	ctx2, cancel2 = context.WithCancel(context.Background())
	defer cancel2()

	var err error = c.Stream().WatchPositions(ctx1, "BTCUSDT", func(mixtypes.PositionInfo) {
		mu.Lock()
		first++
		mu.Unlock()
	}, nil)
	if err != nil {
		t.Fatalf("WatchPositions #1: %v", err)
	}
	mock.waitSubscribe(t, "positions")
	err = c.Stream().WatchPositions(ctx2, "BTCUSDT", func(mixtypes.PositionInfo) {
		mu.Lock()
		second++
		mu.Unlock()
	}, nil)
	if err != nil {
		t.Fatalf("WatchPositions #2: %v", err)
	}
	mock.waitSubscribe(t, "positions")

	cancel1()
	mock.noUnsubscribe(t)

	mock.pushFrame(t, "snapshot", "USDT-FUTURES", "positions", "default",
		[]map[string]any{{
			"instId": "BTCUSDT", "marginCoin": "USDT", "holdSide": "long", "marginMode": "crossed",
			"total": "0.1", "available": "0.1", "frozen": "0", "leverage": "5",
		}}, 1700000000050)
	waitFor(t, time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return second == 1
	})
	mu.Lock()
	var firstRows int = first
	mu.Unlock()
	if firstRows != 0 {
		t.Fatalf("replaced handler received %d rows", firstRows)
	}

	// The owner's cancellation still removes its own subscription.
	cancel2()
	select {
	case arg := <-mock.unsubs:
		if arg["channel"] != "positions" {
			t.Fatalf("unsubscribe of %v, want positions", arg)
		}
	case <-time.After(time.Second):
		t.Fatalf("cancel of the current subscription sent no unsubscribe")
	}
}

// Same ownership rule on the public socket (ticker).
func TestContract_WatchTicker_CancelOfReplacedSubscriptionKeepsNewOne(t *testing.T) {
	var mock *streamMockServer = newStreamMockServer(t)
	defer mock.close()
	var c *Client = makeStreamClient(t, mock)
	defer func() { _ = c.Stream().Close() }()

	var got atomic.Int32
	var ctx1, ctx2 context.Context
	var cancel1, cancel2 context.CancelFunc
	ctx1, cancel1 = context.WithCancel(context.Background())
	ctx2, cancel2 = context.WithCancel(context.Background())
	defer cancel2()

	if err := c.Stream().WatchTicker(ctx1, "BTCUSDT", func(mixtypes.MarketTicker) {}, nil); err != nil {
		t.Fatalf("WatchTicker #1: %v", err)
	}
	mock.waitSubscribe(t, "ticker")
	if err := c.Stream().WatchTicker(ctx2, "BTCUSDT", func(mixtypes.MarketTicker) { got.Add(1) }, nil); err != nil {
		t.Fatalf("WatchTicker #2: %v", err)
	}
	mock.waitSubscribe(t, "ticker")

	cancel1()
	mock.noUnsubscribe(t)

	mock.pushFrame(t, "snapshot", "USDT-FUTURES", "ticker", "BTCUSDT",
		[]map[string]any{{"instId": "BTCUSDT", "lastPr": "100", "ts": "1700000000000"}}, 1700000000000)
	waitFor(t, time.Second, func() bool { return got.Load() == 1 })
}

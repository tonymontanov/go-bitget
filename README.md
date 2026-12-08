# go-bitget

High-performance Go SDK for the **Bitget** exchange API, targeting
HFT / algorithmic trading.

Module path: `github.com/tonymontanov/go-bitget/v2`

Latest stable: **v1.2.2** — production-ready MIX (USDT-margined perps).
Latest milestone: **v2.0.0-m6** — mix↔spot private-WS symmetry. Closes `spot.WatchAccount` (per-asset shape) + `spot.WatchFills` + `mix.WatchFills`. Shared `bgcommon.WSFeeDetail` parser unifies the only piece of the fill push that's byte-identical across profiles.
Pending GA: **v2.0.0** — SPOT GA roll-up of `m1`–`m6` (spot examples + `examples/spot-smoke` harness; error-code + parity audit). See [`CHANGELOG.md`](./CHANGELOG.md) for release notes.

## Status

`v1.0` covers the **MIX (USDT-margined perpetuals)** category end-to-end.
**SPOT** is feature-complete under **v2.0** (`m1`–`m6`) and at the GA
roll-up stage (runnable spot examples + live smoke harness shipped).
The **UTA (V3)** family ships its REST core under v2.5 and its WebSocket
(`uta.StreamClient`) under v2.6.

| Module | Status | Notes |
| --- | --- | --- |
| **M0** scaffolding (root client, config, errors, logger, metrics, rate-limit event) | done | unit tests for codec / signer / error mapping / REST transport / WS protocol |
| M0 internal/auth (HMAC-SHA256 base64 for REST + WS) | done | property tests + composition tests covering each axis of the pre-hash |
| M0 internal/bgerr (`Error` / `Kind` / `MapBitgetCode` / `MapHTTPStatus`) | done | table-driven tests; ~115 V2 codes mapped across Auth/Invalid/RateLimit/Network/Exchange |
| M0 internal/rest (Bitget envelope `{code,msg,data,requestTime}`, `ACCESS-*` headers, observers) | done | httptest-based tests for GET / POST / 4xx / 5xx / ctx-cancel |
| M0 internal/ws (Conn, login, plain-text ping, reconnect+jitter, resubscribe, dispatch) | done | mock-server tests for public / private / reconnect / pre-Start subscribe |
| **M1** `mix/` REST core + market-data | done | `client.Mix()` factory, MIX `MarketDataClient` (GetSymbolInfo / GetOrderBook / GetMarketTicker / GetHistoricalCandles + 1m shortcut). |
| **M2** `mix/trading.go` (REST trading) | done | CreateOrder / ModifyOrder / CancelOrder + batch (place / modify / cancel, ≤50 rows) + CancelAllOrders (global, by productType+marginCoin). Client-side validation (size>0, price>0 on limit, identifier required on modify/cancel), per-row clientOid pairing in batches, RateLimitEvent meta filled with category + OrderCount. `mix.Client` now takes a `ClientSettings{ProductType, MarginMode, MarginCoin}` triple at construction. |
| **M3** `mix/account.go` (REST account) | done | GetAccount (`/accounts`, filtered by pinned marginCoin) / GetPosition (`/single-position`, zero-row filter, single non-empty leg) / GetOpenOrders (`/orders-pending`, internal cursor pagination via `idLessThan`, hard ceiling 10 pages × 100 orders) / GetOrderDetail (`/detail`, dispatches by orderId xor clientOid) / ClosePosition (`/close-positions`, market close in one-way mode; per-row failure → typed exchange error) / SetLeverage (`/set-leverage`, one-way mode) / SetPositionMode (`/set-position-mode`, account-global). |
| **M4** `mix/stream.go` (public WS + order-book engine) | done | WatchOrderbook (`books` channel: full-depth snapshot + incremental deltas, top-25 CRC32 validation, dirty-on-mismatch + auto-resubscribe round-trip), WatchTicker, WatchTrades (per-tick fan-out), WatchKline (`candle{tf}`); shared lazy-init public `*ws.Conn` multiplexes every channel; per-Watch ctx scopes the subscription, not the connection. |
| **M5** `mix/stream-private.go` (private WS) | done | WatchOrders / WatchPositions / WatchAccount on a lazily-dialed signed `*ws.Conn`; per-row fan-out so the caller handler is invoked once per state change; auth pre-flight returns `ErrorKindAuth` when the signer has no credentials. |
| **v1.0 release** | done | extended error-code coverage (~115 V2 codes); runnable `examples/` (marketdata, place-order, private-stream); `CHANGELOG.md`. |
| **v2.0-m1** `spot/` scaffolding | done | `spot.Client` + Trading / Account / MarketData / Stream sub-client stubs; factory wired into `bitget.Client.Spot()`; smoke tests pin the M1 contract. |
| **v2.0-m2** `spot/` MarketData + Trading REST | done | `MarketDataClient`: `GetSymbolInfo` / `GetOrderBook` (numeric `limit`, 1..150) / `GetMarketTicker` (24h roll-ups) / `GetHistoricalCandles` (+1m). `TradingClient`: `CreateOrder` / `ModifyOrder` / `CancelOrder` + batch (place / **native** modify / cancel, ≤50 rows) + per-symbol `CancelAllOrders` (`/cancel-symbol-order`). Native `batch-cancel-replace-order` (single REST call vs. mix client-side fan-out). `s-<32-hex>` modify-clientOid prefix. `internal/bgcommon` lifted batch + clientOid helpers (`GenClientOid` / `ChooseClientOid` / `BatchEnvelope` / `ValidateBatchSize`); `mix/` rewired through them with byte-stable error messages. Contract tests on a local `httptest.Server` pin every wired endpoint plus the "no productType / marginMode / marginCoin / tradeSide on the spot wire" regression. |
| **v2.0-m3** `spot/` Account + history REST | done | `AccountClient`: `GetAccountInfo` (`/account/info`) / `GetAccount` (`/account/assets`, all coins) / `GetOpenOrders` (`/trade/unfilled-orders`, paginated) / `GetOrderDetail` (POST `/trade/orderInfo`) / `GetOrderHistory` (`/trade/history-orders`, paginated, time-window) / `GetFills` (`/trade/fills`, paginated by tradeId, optional orderID filter). New `bgcommon.PaginateByCursor[T]` generic helper drives every paged call (mix `GetOpenOrders` rewired through it; ceiling message byte-stable). New types: `AccountInfo`, `Fill`. Contract tests pin pagination protocol on a stateful 250-row mock (3 pages: 100+100+50, cursor = last `orderId`). |
| **v2.0-m4** `spot/` public WebSocket | done | `StreamClient`: `WatchOrderbook` (full-depth + CRC32 resync via shared `bgcommon/orderbook.Engine`) / `WatchTicker` (24h roll-ups: `open24h` / `high24h` / `low24h` / `change24h` / ...; no mark/index/funding) / `WatchTrades` (fan-out + buy/sell normalisation) / `WatchKline` (7-element row decoder via `bgcommon.ParseCandleRow`). Lazy `*ws.Conn` over `cfg.WS.PublicURL` (multiplexes spot + future uta on the same socket). New `bgcommon.OrderbookFrame` / `TradeFrame` / `ParseTradeFrame` / `ParseCandleRow` lifted from mix; ticker shape stays profile-local. Subscribe args pin `instType="SPOT"` (regression guard tested on every `Watch*`). |
| **v2.0-m5** `spot/` private WebSocket | done | `StreamClient.WatchOrders` over lazy signed `*ws.Conn` (`cfg.WS.PrivateURL`); subscribe arg pins `instType=SPOT, channel=orders, instId=default` (Bitget V2 rejects per-symbol with `code=30001`); per-symbol semantics preserved client-side via the `instId` filter inside the dispatcher. Wire row reuses `bgcommon.FlexString` + `ParseDecimalOrZero` / `ParseInt64OrZero`; spot row omits mix-only fields (`tradeSide` / `posSide` / `marginCoin` / `marginMode` / `leverage` / `reduceOnly`). Auth pre-flight returns `ErrorKindAuth`; client-side validation returns `ErrorKindInvalidRequest`. `WatchPositions` intentionally omitted (cash-only spot has no positions); `WatchAccount` / `WatchFills` deferred to M6. |
| **v2.0-m6** mix↔spot private-WS symmetry | done | `spot.StreamClient.WatchAccount` over `coin="default"` + client-side per-coin filter; profile-local `spottypes.AccountUpdate` (per-asset, distinct from mix's per-margin-coin `roottypes.Balance`). `spot.StreamClient.WatchFills` + `mix.StreamClient.WatchFills` over `instId="default"` + client-side symbol filter; profile-local `spottypes.FillUpdate` / `mixtypes.FillUpdate` (mix carries `clientOid` / `posMode` / `tradeSide` / `profit` that spot does not). New `bgcommon.WSFeeDetail` + `ParseFeeDetailList` consumed by both profiles — the one piece of the fill push that has byte-identical wire across mix and spot. Audit pass on `mix/stream-private.go` extended contract-test coverage to M5 parity (orders filter / default-symbol / numeric-fields regression guards added; mix already implemented the M5 discipline since v1.2.x PARTIUSDT fixes). After M6 the mix and spot private surfaces are fully symmetric except `WatchPositions`, which is mix-only by venue contract. |
| **v2.5** `uta/` profile (REST core) + demo | done | V3 Public / Account / Trade / Position / Strategy, hedge mode, `Config.Demo` (`paptrading`) |
| **v2.6** `uta/` V3 WebSocket | done (private topics verified live 2026-09-23: order / fill / position / account on USDT-FUTURES + SPOT) | `uta.StreamClient`: `WatchTicker` / `WatchPublicTrades` / `WatchOrderBook` (books1/5/50 stateless; `books` local incremental book on the seq/pseq chain, resync on gap) + private account-wide `WatchOrders` / `WatchFills` / `WatchPositions` / `WatchAccount`; multi-handler fan-out over one wire subscription; `OnPublicReconnect` / `OnPrivateReconnect`; `Config.WS.UTAPublicURL` / `UTAPrivateURL` (demo host via `Config.Demo`). |
| **v2.8** V2 private-stream lifecycle | done (not verified live) | `mix` / `spot` `StreamClient.OnPrivateReconnect` / `ReconnectPrivate`; a `Watch*` ctx cancellation removes only its own subscription (`ws.Conn.UnsubscribeIfCurrent`); `spot.Trading.CancelSymbolOrders` (per-row cancel-all); cancel-batch rows attributed by `clientOid` / `orderId`. |

## Quick start

The MIX profile is wired through `client.Mix()`. Make sure the package
is imported (anonymously is fine) so its `init()` registers the
factory.

```go
import (
    bitget "github.com/tonymontanov/go-bitget/v2"
    "github.com/tonymontanov/go-bitget/v2/mix"
    roottypes "github.com/tonymontanov/go-bitget/v2/types"
)

cfg := bitget.DefaultConfig()
cfg.APIKey, cfg.SecretKey, cfg.Passphrase = "...", "...", "..."

client, err := bitget.NewClient(cfg)
if err != nil {
    log.Fatal(err)
}
defer client.Close()

// USDT-margined perpetuals + crossed margin + USDT margin coin (the
// SDK defaults). Use mix.NewClientWithSettings to override any of
// the three knobs (e.g. isolated margin or USDC-FUTURES).
mc := client.Mix().(*mix.Client)

// REST market data — production-ready in M1.
info, _ := mc.MarketData().GetSymbolInfo(ctx, "BTCUSDT")
ob,   _ := mc.MarketData().GetOrderBook(ctx, "BTCUSDT", 50)
tk,   _ := mc.MarketData().GetMarketTicker(ctx, "BTCUSDT")
candles, _ := mc.MarketData().GetHistoricalCandles(ctx, "BTCUSDT",
    roottypes.Timeframe1m, 100)

// REST trading — production-ready in M2.
import "github.com/shopspring/decimal"
import mixtypes "github.com/tonymontanov/go-bitget/v2/mix/types"

placed, _ := mc.Trading().CreateOrder(ctx, mixtypes.CreateOrderRequest{
    Symbol:        "BTCUSDT",
    Side:          roottypes.SideTypeBuy,
    OrderType:     roottypes.OrderTypeLimit,
    TimeInForce:   roottypes.TimeInForcePostOnly,
    Quantity:      decimal.RequireFromString("0.001"),
    Price:         decimal.RequireFromString("43500.5"),
    ClientOrderID: "core-uuid-1",
})

_ = mc.Trading().CancelOrder(ctx, roottypes.CancelOrderRequest{
    Symbol:  "BTCUSDT",
    OrderID: placed.OrderID,
})

// REST account / position queries — production-ready in M3.
balance, _ := mc.Account().GetAccount(ctx)
position, _ := mc.Account().GetPosition(ctx, "BTCUSDT")
openOrders, _ := mc.Account().GetOpenOrders(ctx, "BTCUSDT")
_ = mc.Account().SetLeverage(ctx, "BTCUSDT", 10)
_ = mc.Account().SetPositionMode(ctx, roottypes.PositionModeOneWay)

// Public WebSocket streams — production-ready in M4.
//
// All Watch* take a ctx scoping the subscription lifetime, a typed
// handler invoked once per delivered frame, and an errHandler called
// on decode errors / CRC mismatches (nil = log-only). The underlying
// public *ws.Conn is shared across every Watch* call and is lazily
// dialed on the first subscription.
streamCtx, streamCancel := context.WithCancel(ctx)
defer streamCancel()

_ = mc.Stream().WatchOrderbook(streamCtx, "BTCUSDT",
    func(ob roottypes.OrderBookSnapshot) {
        // Full local book — engine has applied snapshot/deltas and
        // validated the Bitget top-25 CRC32; mismatches trigger a
        // transparent unsubscribe→subscribe round-trip.
    },
    nil,
)
_ = mc.Stream().WatchTrades(streamCtx, "BTCUSDT",
    func(t roottypes.TradeUpdate) { /* one TradeUpdate per fill */ },
    nil,
)
_ = mc.Stream().WatchKline(streamCtx, "BTCUSDT", roottypes.Timeframe1m,
    func(k roottypes.KlineUpdate) { /* in-progress 1m candle updates */ },
    nil,
)

// Private WebSocket streams — production-ready in M5.
//
// They run on a separate signed *ws.Conn that is lazily dialed on
// the first private Watch* and performs the V2 login op
// transparently. Calling them without API credentials returns
// ErrorKindAuth.
_ = mc.Stream().WatchOrders(streamCtx, "BTCUSDT",
    func(o mixtypes.OrderInfo) { /* one OrderInfo per state change */ },
    nil,
)
_ = mc.Stream().WatchPositions(streamCtx, "BTCUSDT",
    func(p mixtypes.PositionInfo) { /* size / margin / pnl updates */ },
    nil,
)
_ = mc.Stream().WatchAccount(streamCtx,
    func(b roottypes.Balance) { /* per-margin-coin wallet snapshot */ },
    nil,
)

// WatchFills lands in v2.0.0-m6 — per-execution feed with mix-only
// fields (clientOid, posMode, tradeSide, profit) so callers can
// correlate fills to idempotency keys without going through orders.
_ = mc.Stream().WatchFills(streamCtx, "BTCUSDT",
    func(f mixtypes.FillUpdate) { /* one FillUpdate per execution */ },
    nil,
)
```

### Spot profile (v2.0.0-m2)

The spot profile mirrors the mix shape: import the package once, then
reach the typed sub-clients via `bitget.Client.Spot()`.

```go
import (
    bitget "github.com/tonymontanov/go-bitget/v2"
    "github.com/tonymontanov/go-bitget/v2/spot"
    spottypes "github.com/tonymontanov/go-bitget/v2/spot/types"
    roottypes "github.com/tonymontanov/go-bitget/v2/types"
    "github.com/shopspring/decimal"
)

cfg := bitget.DefaultConfig()
cfg.APIKey, cfg.SecretKey, cfg.Passphrase = "...", "...", "..."

client, _ := bitget.NewClient(cfg)
defer client.Close()

sc := client.Spot().(*spot.Client)

// REST market data — production-ready in v2.0.0-m2.
info,    _ := sc.MarketData().GetSymbolInfo(ctx, "BTCUSDT")
ob,      _ := sc.MarketData().GetOrderBook(ctx, "BTCUSDT", 50)
tk,      _ := sc.MarketData().GetMarketTicker(ctx, "BTCUSDT")
candles, _ := sc.MarketData().GetHistoricalCandles(ctx, "BTCUSDT",
    roottypes.Timeframe1m, 100)

// REST trading — production-ready in v2.0.0-m2.
//
// IMPORTANT: on spot, market BUY orders take Quantity in QUOTE
// (USDT) — Bitget interprets the field as "spend this much USDT
// at market". Limit orders and market SELLs take Quantity in BASE.
// The SDK ships req.Quantity verbatim; conversion (if needed)
// happens one layer up.
placed, _ := sc.Trading().CreateOrder(ctx, spottypes.CreateOrderRequest{
    Symbol:        "BTCUSDT",
    Side:          roottypes.SideTypeBuy,
    OrderType:     roottypes.OrderTypeLimit,
    TimeInForce:   roottypes.TimeInForcePostOnly,
    Quantity:      decimal.RequireFromString("0.001"),
    Price:         decimal.RequireFromString("43500.5"),
    ClientOrderID: "core-uuid-1",
})

// Native batch-cancel-replace — single REST call, no fan-out.
results, _ := sc.Trading().ModifyBatchOrders(ctx, []spottypes.ModifyOrderRequest{
    {Symbol: "BTCUSDT", ClientOrderID: "core-1", NewPrice: decimal.RequireFromString("43500")},
    {Symbol: "BTCUSDT", ClientOrderID: "core-2", NewPrice: decimal.RequireFromString("43600")},
})

_ = sc.Trading().CancelAllOrders(ctx, "BTCUSDT") // per-symbol on spot.

// Private WebSocket streams — production-ready in v2.0.0-m6.
//
// Three channels mirror the surface of mix.WatchOrders / Account /
// Fills (no WatchPositions on spot — cash-only). Wire-level the SDK
// always subscribes with the venue-mandated wildcard
// (instId="default" / coin="default") and applies per-symbol /
// per-coin filtering client-side. Pass empty string or "default" to
// opt out of the filter.
_ = sc.Stream().WatchOrders(streamCtx, "BTCUSDT",
    func(o spottypes.OrderInfo) { /* lifecycle: place / fill / cancel */ },
    nil,
)
_ = sc.Stream().WatchAccount(streamCtx, "USDT",
    func(a spottypes.AccountUpdate) { /* per-asset balance updates */ },
    nil,
)
_ = sc.Stream().WatchFills(streamCtx, "BTCUSDT",
    func(f spottypes.FillUpdate) { /* per-execution feed (no clientOid on spot) */ },
    nil,
)
```

### UTA profile — V3 streaming (v2.6.0)

The V3 Unified Trading Account keys everything on a per-call `category`;
its WebSocket lives on its own endpoints (`/v3/ws/...`, demo:
`wspap.bitget.com`, selected by `cfg.Demo`). Public topics are verified
against the live venue; the private ones are implemented from the docs and
still need a run with a UTA / Demo key.

```go
import (
    "errors"

    bitget "github.com/tonymontanov/go-bitget/v2"
    "github.com/tonymontanov/go-bitget/v2/uta"
    utatypes "github.com/tonymontanov/go-bitget/v2/uta/types"
)

cfg := bitget.DefaultConfig()
cfg.APIKey, cfg.SecretKey, cfg.Passphrase = "...", "...", "..." // private topics only
// cfg.Demo = true // → wss://wspap.bitget.com/v3/ws/... + a Demo API Key

client, _ := bitget.NewClient(cfg)
defer client.Close()

stream := client.UTA().(*uta.Client).Stream()
defer stream.Close()

// Public: (category, symbol). instType on the wire is the lower-case category.
_ = stream.WatchTicker(ctx, utatypes.CategoryUSDTFutures, "BTCUSDT",
    func(t utatypes.TickerUpdate) { /* last / BBO / mark / index / funding */ }, nil)
_ = stream.WatchPublicTrades(ctx, utatypes.CategoryUSDTFutures, "BTCUSDT",
    func(t utatypes.PublicTradeUpdate) { /* one call per trade, oldest first */ }, nil)

// depth ≤1 / ≤5 / ≤50 → books1 / books5 / books50 (stateless snapshots);
// depth > 50 → `books`: a local incremental book validated by seq / pseq.
_ = stream.WatchOrderBook(ctx, utatypes.CategoryUSDTFutures, "BTCUSDT", 200,
    func(ob utatypes.OrderBookUpdate) { /* full top-200 view after every push */ },
    func(err error) {
        if errors.Is(err, uta.ErrOrderBookResync) { /* gap → the SDK is resubscribing */ }
    })

// Private: ACCOUNT-WIDE topics ({"instType":"UTA","topic":"order"}) — every
// category / symbol arrives, filter by o.Category / o.Symbol.
_ = stream.WatchOrders(ctx, func(o utatypes.Order) { /* new | partially_filled | filled | cancelled */ }, nil)
_ = stream.WatchFills(ctx, func(f utatypes.Fill) {}, nil)
_ = stream.WatchPositions(ctx, func(p utatypes.CurrentPosition) {}, nil)
_ = stream.WatchAccount(ctx, func(a utatypes.AccountAssets) {}, nil)

// The venue does not replay order / fill events missed while the socket was
// down: re-seed over REST after every private RE-connect.
removeHook := stream.OnPrivateReconnect(func() { /* signal a REST re-seed; do not block */ })
defer removeHook()

// A watchdog that sees own fills over REST but no private pushes can force
// a fresh socket (relogin + resubscribe; the hook above fires afterwards).
_ = stream.ReconnectPrivate("private channel silent")
```

Outbound messages are gated at the venue's 10 per second per connection
(`Config.WS.WriteRateLimit`): a burst of `Watch*` calls is spread out
instead of getting the socket dropped without a close frame.

Unlike the V2 profiles, several `Watch*` calls for the same wire arg
**share one wire subscription**: each handler detaches with its own `ctx`
and the wire unsubscribe goes out with the last one — no consumer-side
fan-out needed. On the V2 profiles a second `Watch*` of the same arg
replaces the first handler; since v2.8.0 the first call's `ctx`
cancellation no longer removes the newer subscription. The V2
`mix` / `spot` `StreamClient` exposes the same `OnPrivateReconnect` /
`ReconnectPrivate` hooks (since v2.8.0).

End-to-end runnable demos live under [`examples/`](./examples):

MIX (v1.0):

- [`examples/marketdata`](./examples/marketdata) — public REST + WS
  orderbook (no creds).
- [`examples/place-order`](./examples/place-order) — signed REST: place
  a post-only LIMIT 5 % below ask, inspect, then cancel.
- [`examples/private-stream`](./examples/private-stream) — signed WS:
  subscribe to orders / positions / account for a symbol.

SPOT (v2.0):

- [`examples/spot-marketdata`](./examples/spot-marketdata) — public REST
  + WS orderbook (no creds).
- [`examples/spot-place-order`](./examples/spot-place-order) — signed
  REST: place a post-only LIMIT BUY 5 % below ask, inspect, then cancel.
- [`examples/spot-private-stream`](./examples/spot-private-stream) —
  signed WS: subscribe to orders / account / fills (no positions —
  cash-only).
- [`examples/spot-smoke`](./examples/spot-smoke) — production-readiness
  smoke harness: runs the full go-live checklist (public REST + WS,
  signed REST, private WS login, post-only trading round-trip) and
  prints a `PASS` / `FAIL` / `SKIP` summary. `-read-only` skips order
  placement; runs public-only when no credentials are set.

**MARGIN profile (v2.5):**

- [`examples/margin`](./examples/margin) — signed REST: place a post-only
  LIMIT BUY 5 % below ask, list open orders, then cancel, with a
  `-mode crossed|isolated` flag. Margin trades spot instruments, so
  prices come from the spot profile. Reads `BITGET_MARGIN_*` credentials
  (falling back to the generic `BITGET_*` triple).

**COPY-TRADING profile (v2.5):**

- [`examples/copytrading`](./examples/copytrading) — **read-only** signed
  REST across all four roles: lists the caller's followed traders
  (futures + spot) and, behind `-trader`, prints the lead-trader order
  summaries (a non-elite account gets an expected eligibility note, not a
  failure). `-product-type` selects the COIN / USDC futures venue (spot
  ignores it). Reads `BITGET_COPY_*` credentials (falling back to the
  generic `BITGET_*` triple).

**EARN + CONVERT profiles (v2.5):**

- [`examples/earn`](./examples/earn) — **read-only** signed REST across
  both profiles: the Earn account overview, the savings / shark-fin /
  on-chain-elite products and held positions, the crypto-loan currency
  table + ongoing orders, and the convert (flash-swap) currency list
  plus a sample RFQ quote (no subscribe / redeem / borrow / swap is
  executed). Reads `BITGET_EARN_*` credentials (falling back to the
  generic `BITGET_*` triple).

**BROKER / AGENT profile (v2.5):**

- [`examples/broker`](./examples/broker) — **read-only** signed REST: the
  broker sub-account quota + list, the institutional broker reporting
  (total commission, subaccounts), the agent / affiliate reporting
  (sub-customers, customer commissions, KYC) and the copy-trading broker
  trader list (no sub-account / withdrawal / API-key state is changed; a
  non-broker / non-agent key gets an expected eligibility note). Reads
  `BITGET_BROKER_*` credentials (falling back to the generic `BITGET_*`
  triple).

**COMMON / PUBLIC utilities (v2.5):**

- [`examples/common`](./examples/common) — the **unsigned** public section
  (server time + announcements) runs with no credentials; the **read-only**
  signed sections show the account-wide assets / trade-rate, a recent slice
  of tax records, the P2P merchant profile + merchant list, and the
  caller's virtual sub-accounts (no virtual sub-account / API-key state is
  changed). Reads the generic `BITGET_*` triple.

**UTA — V3 Unified Trading Account (v2.5):**

- [`examples/uta`](./examples/uta) — the **unsigned** market section (V3
  server time, instruments, ticker, book, candles, funding, position
  tiers) runs with no credentials; the **read-only** signed sections show
  the unified account assets / settings / fee-rate, open orders, recent
  fills, current positions and open strategy (plan) orders. Never places /
  cancels orders or changes leverage / hold mode. Set `BITGET_DEMO=1`
  (with a Demo API Key) to route through paper trading. Reads the generic
  `BITGET_*` triple.

The signed SPOT examples read `BITGET_SPOT_*` credentials (falling back
to the generic `BITGET_*` triple). Run with `go run ./examples/<name>`.

## Integration tests (live / DEMO)

The unit/contract suite (`go test ./...`) is fully offline and uses mock
servers. A separate **build-tagged** suite under [`integration/`](./integration)
hits the real Bitget host and is excluded from normal builds:

```bash
# Unsigned public checks only — no credentials needed:
go test -tags integration ./integration/ -run 'TestLive_(UTA_Server|UTA_Instr|UTA_Ticker|UTA_Funding|Common_)' -v

# Unsigned V3 public WebSocket (production + demo host): ticker, books5 and
# the seq-validated local `books` book must stream without a single resync:
go test -tags integration ./integration/ -run TestLive_UTA_Stream -v

# Full signed read-only suite against DEMO (paper) trading:
export BITGET_API_KEY=...        # a DEMO API Key (create one in Demo mode)
export BITGET_SECRET_KEY=...
export BITGET_PASSPHRASE=...
go test -tags integration ./integration/ -v

# Opt in to PAPER write tests (far-from-market limit orders, cancelled
# immediately) that confirm the V3 batch place/cancel response shape:
BITGET_ITEST_WRITE=1 go test -tags integration ./integration/ -run TestLive_UTA_Paper -v
```

Demo (paper) trading is **on by default** for this suite (`BITGET_DEMO=1`
implied; set `BITGET_DEMO=0` to target live — not recommended). Signed
tests `t.Skip` when no credentials are present. See
[`integration/harness_test.go`](./integration/harness_test.go) for the full
ENV contract.

## Dependencies

```
github.com/json-iterator/go      v1.1.12
github.com/shopspring/decimal    v1.4.0
github.com/gorilla/websocket     v1.5.3
```

The same minimal set used by the sibling `go-bybit` / `go-okx` SDKs.

## Layout

```
go-bitget/
  client.go / config.go / doc.go               # public root API
  errors.go / logger.go / metrics.go / rate-limit-event.go
  internal/
    auth/      — HMAC-SHA256 signing for Bitget REST + WS
    bgerr/     — Error type, ErrorKind, MapBitgetCode / MapHTTPStatus
    bglog/     — Logger interface + Field / NoopLogger
    bgmet/     — Counter / CounterFactory + NoopMetrics
    codec/     — jsoniter wrappers + ParseDecimal / ParseInt64 / RawJSON;
                 wire.go: allocation-light WS field types (WireDecimal /
                 WireInt64 / WireLevels / WireToken) + UnmarshalWire
    bgcommon/  — domain-agnostic helpers (level/candle parsing) shared
                 by mix/, spot/, uta/
    rest/      — low-level HTTP client, Bitget envelope { code, msg, data, requestTime }
    ws/        — Conn: connect / login / plain-text ping / reconnect+jitter / resubscribe
  types/                  # protocol-common domain types
                          #   Side / OrderType / TIF / OrderStatus /
                          #   ProductType / PositionMode / MarginMode /
                          #   OrderBookLevel / Snapshot / Candle /
                          #   Timeframe / TradeUpdate / KlineUpdate /
                          #   CancelOrderRequest / Balance / CoinBalance
  mix/                    # v1.0 — MIX (USDT-margined perps)
                          #   client.go         — *mix.Client + RegisterMixFactory init
                          #   market.go         — REST market-data (M1, done)
                          #   trading.go        — REST trading (M2, done)
                          #   account.go        — REST account/position (M3, done)
                          #   stream.go         — public WS (M4, done)
                          #   orderbook-engine.go — local book + CRC32 (M4)
                          #   stream-private.go — private WS (M5, done)
                          #   types/            — MIX-only domain types
                          #   contract_test.go  — JSON-fixture parser tests
  spot/                   # v2.0 — Bitget spot category
                          #   client.go         — *spot.Client + RegisterSpotFactory init
                          #   market.go         — REST market-data (m2, done)
                          #   trading.go        — REST trading (m2, done)
                          #   account.go        — REST account / history (m3, done)
                          #   stream.go         — public WS (m4, done)
                          #   stream-private.go — private WS: WatchOrders (m5),
                          #                       WatchAccount + WatchFills (m6, done)
                          #   types/            — spot-only domain types
  uta/                    # v2.5 / v2.6 — V3 Unified Trading Account
                          #   public.go / account.go / trade.go /
                          #   position.go / strategy.go — REST core (v2.5)
                          #   stream.go         — V3 WS: conns, multi-handler
                          #                       fan-out, ticker, publicTrade
                          #   stream-book.go    — WatchOrderBook: books1/5/50 +
                          #                       local `books` book (seq/pseq)
                          #   stream-private.go — order / fill / position / account
                          #   types/            — UTA domain types (+ stream.go)
  examples/               # runnable end-to-end demos (v1.0)
                          #   marketdata/      — public REST + WS book
                          #   place-order/     — signed REST trade
                          #   private-stream/  — signed WS streams
```

## Architecture (brief)

Domain-based: the user receives a "fat" sub-client per profile
(`mix.Client`, `spot.Client`, `uta.Client`). Each profile exposes four
domain sub-clients:

- `Trading()`     — Create/Modify/Cancel + Batch* + CancelAllOrders + CancelForgottenOrders.
- `Account()`     — Wallet balance, positions, open orders, leverage, margin-mode, ClosePosition.
- `MarketData()`  — Symbol-info, order-book snapshot, historical candles.
- `Stream()`      — Watch* (WebSocket subscriptions).

Low-level transport (`internal/rest`, `internal/ws`, `internal/auth`) is
hidden from the user and shared across every profile.

## Errors

All SDK methods return `*bitget.Error`. Branch on `Kind`:

```go
if bitget.IsRateLimit(err) { /* back off */ }
if bitget.IsAuth(err)       { /* terminate */ }
```

The Bitget code is preserved in `Error.BitgetCode` for debugging.
v1.0 maps **~115 V2 codes**; selected highlights below (see
[`internal/bgerr/codes.go`](./internal/bgerr/codes.go) for the full
table):

| Family | Bitget codes | Kind | Notes |
| --- | --- | --- | --- |
| Auth — credentials / IP / signature | `40001`-`40009` (sig fields), `40011`-`40014` (passphrase / status / perms), `40018` / `40038` (IP whitelist), `40022`-`40026` (account state), `40036` (passphrase error), `40037` (apikey not found), `40040` / `40041` (perm setup) | Auth | terminate; never retry |
| InvalidRequest — params / lifecycle / risk | `40007` / `40017` / `40034` (params), `22001` / `22002` (no-op cancel/close), `40768` (order not exist), `40923` (amend no-change), `40939` (reduce-only conflict), `40920` (position-mode lock), `45034` (clientOid duplicate), `45035` (price step), `45044`-`45045` / `45054` (leverage), `45055`-`45057` (cancel state), `45110`-`45120` (qty/price/value caps) | InvalidRequest | fix request before retry |
| RateLimit | `40029`, `45129` (cancel too frequent), `47001`, `59044` | RateLimit | back off |
| Network — transient | `40010` / `40015`, `40200` (server upgrade), `40725` (service error), `40908`-`40910` (concurrent ops), `45043` (settlement), `50031` (system error), `50066` (position closing) | Network | retryable with backoff |
| Exchange — business rejection | `40754`-`40758` (balance/position locks), `40798`-`40800` (margin/contract balance), `43012` (insufficient balance), `45002`-`45009` (asset/position/risk), `50020` / `50067` | Exchange | desk decides |

## Rate-limit observer

```go
cfg.RateLimitEventObserver = func(ev bitget.RateLimitEvent) {
    // ev.Endpoint, ev.Method, ev.Headers,
    // ev.OrderCount, ev.Symbols, ev.Category
}
```

The observer fires once per completed REST response (success or
exchange-level rejection) and is invoked synchronously from the
goroutine that issued the request. Implementations must be O(1) — a
non-blocking send to a buffered channel is the typical shape.

The headers map carries `X-RateLimit-Limit` / `X-RateLimit-Remaining` /
`X-RateLimit-Used` / `X-RateLimit-Reset` / `Retry-After` when Bitget
returns them. V3 (UTA) endpoints send none of those; their quota signal
is `X-Mbx-Used-Remain-Limit` (remaining requests in the window), forwarded
under that key.

## WebSocket

- Public stream:  `wss://ws.bitget.com/v2/ws/public`.
- Private stream: `wss://ws.bitget.com/v2/ws/private`.
- UTA (V3) streams: `wss://ws.bitget.com/v3/ws/public` / `.../v3/ws/private`
  (`Config.WS.UTAPublicURL` / `UTAPrivateURL`); with `Config.Demo` and the
  fields left empty → `wss://wspap.bitget.com/v3/ws/...`. V3 args are
  `{"instType":"usdt-futures","topic":"books","symbol":"BTCUSDT"}` (public,
  lower-case instType) and `{"instType":"UTA","topic":"order"}` (private,
  account-wide); the ping / login protocol is the V2 one, including the
  SECONDS login timestamp.
- Application-level keep-alive: plain-text TEXT frame body `ping`,
  echoed back as `pong` (every 20s by default).
- Login payload (private):

  ```json
  {"op":"login","args":[{"apiKey":"...","passphrase":"...","timestamp":"...","sign":"..."}]}
  ```

  with `sign = base64(HMAC_SHA256(secret, timestamp + "GET" + "/user/verify"))`.

  **`timestamp` is in SECONDS** (10 digits, e.g. `"1538054050"`) — Bitget V2
  WS deviates from its own REST convention (REST uses milliseconds). Sending
  ms made the server silently drop the login frame, the client hit the read
  deadline, reconnected, re-logged-in, timed out again, ad infinitum. The
  SDK uses `Signer.SecondsTimestamp` for the WS login path and
  `Signer.MillisTimestamp` for REST — fixed in v1.0.2 (see CHANGELOG).

Reconnect, backoff with jitter, resubscribe and login (for private) are
transparent to the caller.

## Code style

- File-level comments and GoDoc are written in English (this is a public
  project).
- Explicit variable declarations: `var name type = value`.
- `camelCase` for local identifiers, `PascalCase` for exported ones.
- `jsoniter` via `internal/codec` for hot-path JSON; `encoding/json` is
  not used directly.
- Every method takes `context.Context` as the first parameter; passing
  `context.Background()` inside a method that already has a `ctx` is
  forbidden.

## License

See `LICENSE` (Apache-2.0).

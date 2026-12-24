# Product: go-bitget

High-performance Go SDK for the Bitget exchange API, targeting HFT / algorithmic trading.

- Module path: `github.com/tonymontanov/go-bitget/v2`
- Status (README): MIX (USDT-margined perpetuals) is production-ready; SPOT is feature-complete under the v2.0 milestones (m1–m6), with the GA roll-up pending; see [CHANGELOG.md](../CHANGELOG.md).
- Project specification: [docs/TS-SINGLE-EXCHANGE-SDK.md](TS-SINGLE-EXCHANGE-SDK.md).

## Who it is for

Go engineers building trading connectors and low-latency services on Bitget; the desk's trading core and sibling tools.

## What it provides

- Classic V2 sections [mix](../mix/) and [spot](../spot/), plus [UTA V3](../uta/doc.go) where the category is selected per request.
- Shared [bgcommon](../internal/bgcommon/), [REST](../internal/rest/) and [WebSocket](../internal/ws/) layers, [codec](../internal/codec/) on hot paths, decimal values for prices and sizes, and flexible wire types for numeric strings.
- Typed errors preserving the original Bitget code, nonblocking rate-limit observers and order book support.

## Boundaries

- Keep the account profile, product selection and endpoint version explicit: a passing UTA check says nothing about a Classic order, and vice versa.
- Single exchange; cross-exchange unification stays with the caller.
- Live services, publication, tagging, committing and pushing require authorization ([SECURITY.md](SECURITY.md)).

## Success

A change preserves the account profile, product selection, endpoint version, signed request parameters, demo settings, individual outcomes and error codes, and passes a local contract test for the affected profile.

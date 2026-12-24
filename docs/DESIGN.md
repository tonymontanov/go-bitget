# Design principles: go-bitget

The invariants are in [AGENTS.md](../AGENTS.md); this page names the boundaries to preserve.

## Layering

- Start at [NewClient](../client.go). First identify the account profile and product.
- Classic V2 uses [mix](../mix/) or [spot](../spot/). [UTA V3](../uta/doc.go) takes a category per request.
- Put common behaviour in [bgcommon](../internal/bgcommon/), [REST](../internal/rest/) or [WebSocket](../internal/ws/); keep product rules in their section.
- Implement a shared operation once in the common layer and specialize it in each section. Never import one product section into another. Preserve factory registration, lazy initialization and section-specific types.

## Contract

- Preserve both the product selection and the endpoint version.
- Use [codec](../internal/codec/) for hot paths, decimal values for prices and sizes, and the existing flexible wire types for numeric strings.
- Preserve the original Bitget code on typed errors, the caller's context and nonblocking rate-limit observers.
- For UTA check both the signed request and the demo settings, including the distinct socket endpoints.
- Follow the file headers, explicit declarations and section conventions in [handoff.md](../handoff.md).

## Hot path

- The project sets a 100 µs target for processing one critical event inside the SDK. Do not count network time as parser time.
- Do not add reflection or allocations to hot paths; measure before and after under identical conditions.

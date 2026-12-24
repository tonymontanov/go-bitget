---
name: verify
description: Verify a change to the Bitget SDK before reporting it done — pick a contract test for the changed profile, run it, check the observation and state what remains unverified. Use before saying works, fixed or done.
---

# Verify a change

Read [docs/testing.md](../../docs/testing.md). Run from the module root.

## Steps

1. State the expected observation and the failure it must catch. For a bug, reproduce the case before the fix.
2. Run a targeted contract check, for example:
   `go test -count=1 -v ./uta -run '^TestContract_Trade_PlaceModifyCancel$'`
   The UTA trade test checks signing, the V3 order request and identifiers on the response. A passing UTA check says nothing about a Classic order.
3. Check the neighbouring case. For Classic changes use [mix contract tests](../../mix/contract_test.go) and the affected spot tests.
4. Formatting: `gofmt -l` on changed Go files. Vet: `go vet ./...`. Concurrency: `go test -race -count=1 <package>`.
5. Hot path: measure the parser, for example
   `go test ./uta -run '^$' -bench '^BenchmarkStreamTickerFrame$' -benchmem -count=3`.
   The project sets a 100 µs target for processing one critical event inside the SDK; compare median `ns/op`, `B/op` and `allocs/op` before and after.
6. Check that the selected tests ran: test names, assertions, skipped cases and exit status. No matching tests is no evidence.

## Report

Result first, then commands run, what they established, and any unverified property with its reason. A fixture verifies the implemented contract for those inputs; it cannot prove live venue behaviour.

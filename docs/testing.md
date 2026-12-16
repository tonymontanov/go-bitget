# Verifying changes to the Bitget SDK

## A local contract check

Run from the [module root](../go.mod). This [existing test](../uta/trade_contract_test.go) illustrates a specific contract. Select a test that actually exercises the change.

```sh
go test -count=1 -v ./uta -run '^TestContract_Trade_PlaceModifyCancel$'
```

The UTA trade test checks signing, the V3 order request and identifiers on the response. A passing UTA check says nothing about a Classic order.

For Classic changes use [mix contract tests](../mix/contract_test.go) and the affected spot tests. For the UTA stream measure the parser with `go test ./uta -run '^$' -bench '^BenchmarkStreamTickerFrame$' -benchmem -count=3`. The project sets a 100 µs target for processing one critical event inside the SDK.

## When changing behavior

- For a bug fix, confirm that the original case fails for the expected reason before the fix and passes afterwards. Add a focused regression case if needed. Include a nearby case that should remain unchanged. For a new operation test both valid and invalid input.
- Check that the selected tests ran. Inspect test names, assertions, skipped cases and the exit status. A run reporting no matching tests provides no evidence.
- Check formatting with `gofmt -l` on changed Go files. Run `go vet ./...` from the module root. For concurrent code use `go test -race -count=1 ./uta` when testing the example package, or substitute the package that owns the changed behavior. Inspect package tests for external dependencies first.
- For a hot path choose or add a benchmark for the changed operation. Use identical input, Go version, machine and settings. Select the benchmark by name with `-bench`, skip unrelated tests with `-run '^$'` and collect `-benchmem -count=3`. Compare median ns/op, B/op and allocs/op. Investigate increased allocations. Separate local processing costs from time spent waiting for a network response.
- Record the observed result and its limits. A fixture verifies the implemented contract for those inputs. It cannot prove the behavior of a live venue.

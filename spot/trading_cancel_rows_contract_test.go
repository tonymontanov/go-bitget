/*
FILE: spot/trading_cancel_rows_contract_test.go

DESCRIPTION:
Contract tests for the attribution of cancel outcomes to request rows:
CancelBatchOrders matches successList / failureList rows by clientOid
and orderId (position only as a fallback when every request row is
answered exactly once).
*/

package spot

import (
	"context"
	"errors"
	"testing"

	bitget "github.com/tonymontanov/go-bitget/v2"
	spottypes "github.com/tonymontanov/go-bitget/v2/spot/types"
	roottypes "github.com/tonymontanov/go-bitget/v2/types"
)

// cancelRowsCode returns the venue code of a per-row error ("" if none).
func cancelRowsCode(err error) string {
	var be *bitget.Error
	if errors.As(err, &be) {
		return be.BitgetCode
	}
	return ""
}

// Rows cancelled by orderId only: the failure row must land on its own
// request row (matched by orderId), not on the first id-less row.
func TestContract_Spot_CancelBatchOrders_ByOrderIDMatchesRowsByID(t *testing.T) {
	t.Parallel()
	const fixture = `{
		"code":"00000","msg":"success","requestTime":0,
		"data":{
			"successList":[{"orderId":"o2","clientOid":""}],
			"failureList":[{"orderId":"o1","clientOid":"","errorMsg":"refused","errorCode":"45056"}]
		}
	}`
	var client *bitget.Client
	_, client = mockBitget(t, map[string]string{
		"/api/v2/spot/trade/batch-cancel-order": fixture,
	}, nil)

	var results []spottypes.BatchOrderResult
	var err error
	results, err = spotOf(client).Trading().CancelBatchOrders(context.Background(), []roottypes.CancelOrderRequest{
		{Symbol: "BTCUSDT", OrderID: "o1"},
		{Symbol: "BTCUSDT", OrderID: "o2"},
	})
	if err != nil {
		t.Fatalf("CancelBatchOrders: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("len(results) = %d, want 2: %+v", len(results), results)
	}
	if results[0].Order != nil || cancelRowsCode(results[0].Err) != "45056" {
		t.Fatalf("row o1 must carry the refusal only: %+v", results[0])
	}
	if results[1].Err != nil || results[1].Order == nil || results[1].Order.OrderID != "o2" {
		t.Fatalf("row o2 must be the cancelled one: %+v", results[1])
	}
}

// Rows without any id: position is used only when every request row is
// answered exactly once; one cursor serves both lists.
func TestContract_Spot_CancelBatchOrders_PositionalFallbackOnlyOnFullAnswer(t *testing.T) {
	t.Parallel()
	const full = `{"code":"00000","msg":"success","requestTime":0,"data":{
		"successList":[{"orderId":"","clientOid":""}],
		"failureList":[{"orderId":"","clientOid":"","errorMsg":"refused","errorCode":"45056"}]}}`
	const partial = `{"code":"00000","msg":"success","requestTime":0,"data":{
		"successList":[],
		"failureList":[{"orderId":"","clientOid":"","errorMsg":"refused","errorCode":"45056"}]}}`
	var reqs []roottypes.CancelOrderRequest = []roottypes.CancelOrderRequest{
		{Symbol: "BTCUSDT", OrderID: "o1"},
		{Symbol: "BTCUSDT", OrderID: "o2"},
	}

	var client *bitget.Client
	_, client = mockBitget(t, map[string]string{"/api/v2/spot/trade/batch-cancel-order": full}, nil)
	var results []spottypes.BatchOrderResult
	var err error
	results, err = spotOf(client).Trading().CancelBatchOrders(context.Background(), reqs)
	if err != nil {
		t.Fatalf("CancelBatchOrders(full): %v", err)
	}
	if len(results) != 2 || results[0].Order == nil || results[0].Err != nil || cancelRowsCode(results[1].Err) != "45056" {
		t.Fatalf("full answer: want [cancelled, refused], got %+v", results)
	}

	_, client = mockBitget(t, map[string]string{"/api/v2/spot/trade/batch-cancel-order": partial}, nil)
	results, err = spotOf(client).Trading().CancelBatchOrders(context.Background(), reqs)
	if err != nil {
		t.Fatalf("CancelBatchOrders(partial): %v", err)
	}
	if len(results) != 3 || results[0].Err != nil || results[1].Err != nil || cancelRowsCode(results[2].Err) != "45056" {
		t.Fatalf("partial answer: the id-less refusal must stay unattributed (extra row), got %+v", results)
	}
}

// cancel-symbol-order: every envelope row is returned, so a refusal
// behind a first "not found" row stays visible. CancelAllOrders keeps
// its single-error contract (first failure row).
func TestContract_Spot_CancelSymbolOrders_ReturnsEveryRow(t *testing.T) {
	t.Parallel()
	const fixture = `{"code":"00000","msg":"success","requestTime":0,"data":{
		"successList":[{"orderId":"o1","clientOid":"c1"}],
		"failureList":[
			{"orderId":"o2","clientOid":"","errorMsg":"order not exist","errorCode":"43001"},
			{"orderId":"o3","clientOid":"c3","errorMsg":"refused","errorCode":"45056"}
		]}}`
	var client *bitget.Client
	_, client = mockBitget(t, map[string]string{"/api/v2/spot/trade/cancel-symbol-order": fixture}, nil)

	var results []spottypes.BatchOrderResult
	var err error
	results, err = spotOf(client).Trading().CancelSymbolOrders(context.Background(), "BTCUSDT")
	if err != nil {
		t.Fatalf("CancelSymbolOrders: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("len(results) = %d, want 3: %+v", len(results), results)
	}
	if results[0].Err != nil || results[0].Order == nil || results[0].Order.OrderID != "o1" ||
		results[0].Order.Status != roottypes.OrderStatusCancelled || results[0].ClientOrderID != "c1" {
		t.Fatalf("row 0: %+v", results[0])
	}
	if cancelRowsCode(results[1].Err) != "43001" || results[1].Order != nil {
		t.Fatalf("row 1: %+v", results[1])
	}
	if cancelRowsCode(results[2].Err) != "45056" || results[2].ClientOrderID != "c3" {
		t.Fatalf("row 2: %+v", results[2])
	}

	if _, err = spotOf(client).Trading().CancelSymbolOrders(context.Background(), ""); err == nil {
		t.Fatalf("CancelSymbolOrders(\"\"): want an error")
	}
	err = spotOf(client).Trading().CancelAllOrders(context.Background(), "BTCUSDT")
	if cancelRowsCode(err) != "43001" {
		t.Fatalf("CancelAllOrders must still report the first failure row, got %v", err)
	}
}

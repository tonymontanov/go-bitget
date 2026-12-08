/*
FILE: mix/trading_cancel_rows_contract_test.go

DESCRIPTION:
Contract tests for the attribution of cancel outcomes to request rows:
CancelBatchOrders matches successList / failureList rows by clientOid
and orderId (position only as a fallback when every request row is
answered exactly once).
*/

package mix

import (
	"context"
	"errors"
	"testing"

	bitget "github.com/tonymontanov/go-bitget/v2"
	mixtypes "github.com/tonymontanov/go-bitget/v2/mix/types"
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

// A row cancelled by orderId only, next to a row with a clientOid: the
// failure row must land on its own request row (matched by orderId).
func TestContract_CancelBatchOrders_ByOrderIDMatchesRowsByID(t *testing.T) {
	t.Parallel()
	const fixture = `{
		"code":"00000","msg":"success","requestTime":0,
		"data":{
			"successList":[{"orderId":"o-3","clientOid":""}],
			"failureList":[
				{"orderId":"o-1","clientOid":"","errorMsg":"refused","errorCode":"45056"},
				{"orderId":"o-2","clientOid":"c-2","errorMsg":"order not exist","errorCode":"40768"}
			]
		}
	}`
	var client *bitget.Client
	_, client = mockBitget(t, map[string]string{
		"/api/v2/mix/order/batch-cancel-orders": fixture,
	}, nil)

	var results []mixtypes.BatchOrderResult
	var err error
	results, err = mixOf(client).Trading().CancelBatchOrders(context.Background(), []roottypes.CancelOrderRequest{
		{Symbol: "BTCUSDT", OrderID: "o-1"},
		{Symbol: "BTCUSDT", OrderID: "o-2", ClientOrderID: "c-2"},
		{Symbol: "BTCUSDT", OrderID: "o-3"},
	})
	if err != nil {
		t.Fatalf("CancelBatchOrders: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("len(results) = %d, want 3: %+v", len(results), results)
	}
	if results[0].Order != nil || cancelRowsCode(results[0].Err) != "45056" {
		t.Fatalf("row o-1 must carry its refusal only: %+v", results[0])
	}
	if results[1].Order != nil || cancelRowsCode(results[1].Err) != "40768" {
		t.Fatalf("row o-2 must carry its not-found: %+v", results[1])
	}
	if results[2].Err != nil || results[2].Order == nil || results[2].Order.OrderID != "o-3" {
		t.Fatalf("row o-3 must be the cancelled one: %+v", results[2])
	}
}

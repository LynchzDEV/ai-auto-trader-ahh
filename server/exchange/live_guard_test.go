package exchange

import (
	"testing"
	"testing/quick"
)

func TestLiveOrderMutationsStayOff(t *testing.T) {
	t.Setenv("LIVE_TRADING", "")
	if err := rejectLiveMutation("POST", "/fapi/v1/order"); err == nil {
		t.Fatal("expected order placement to be blocked")
	}
	if err := rejectLiveMutation("POST", "/fapi/v1/algoOrder"); err == nil {
		t.Fatal("expected algo order to be blocked")
	}
	if err := rejectLiveMutation("DELETE", "/fapi/v1/allOpenOrders"); err == nil {
		t.Fatal("expected cancel to be blocked")
	}
	if err := rejectLiveMutation("POST", "/fapi/v1/leverage"); err == nil {
		t.Fatal("expected leverage change to be blocked")
	}
	if err := rejectLiveMutation("POST", "/fapi/v1/listenKey"); err != nil {
		t.Fatalf("listenKey is not an order: %v", err)
	}
	if err := rejectLiveMutation("GET", "/fapi/v1/order"); err != nil {
		t.Fatalf("reads stay allowed: %v", err)
	}

	t.Setenv("LIVE_TRADING", "true")
	if err := rejectLiveMutation("POST", "/fapi/v1/order"); err != nil {
		t.Fatal(err)
	}
}

// Any non-GET path that places or cancels an order stays blocked unless
// LIVE_TRADING=true. The check used to be easy to miss on a new endpoint.
func TestPropOrderMutationsBlocked(t *testing.T) {
	t.Setenv("LIVE_TRADING", "")
	f := func(kind uint8, symbol uint16) bool {
		paths := []string{
			"/fapi/v1/order",
			"/fapi/v1/algoOrder",
			"/fapi/v1/allOpenOrders",
			"/fapi/v1/leverage",
			"/fapi/v1/batchOrders",
		}
		methods := []string{"POST", "DELETE", "PUT"}
		path := paths[int(kind)%len(paths)]
		method := methods[int(symbol)%len(methods)]
		if err := rejectLiveMutation(method, path); err == nil {
			return false
		}
		return rejectLiveMutation("GET", path) == nil && rejectLiveMutation("POST", "/fapi/v1/listenKey") == nil
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 40}); err != nil {
		t.Fatal(err)
	}
}

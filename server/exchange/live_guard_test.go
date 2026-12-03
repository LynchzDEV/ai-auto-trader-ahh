package exchange

import (
	"testing"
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

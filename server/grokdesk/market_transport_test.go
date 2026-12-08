package grokdesk

import (
	"testing"
	"time"
)

func TestMarketTransportHasH2Health(t *testing.T) {
	if marketTransport.HTTP2 == nil || marketTransport.HTTP2.SendPingTimeout <= 0 || marketTransport.HTTP2.PingTimeout <= 0 {
		t.Fatal("market transport must ping idle h2 connections")
	}
	if marketHTTP.Timeout != 30*time.Second || marketHTTP.Transport != marketTransport {
		t.Fatal("market client must use the health-checked transport with 30s timeout")
	}
}

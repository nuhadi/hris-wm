package routes

import (
	"net/http/httptest"
	"testing"
)

func TestLoginClientHashIgnoresPortAndDoesNotExposeIP(t *testing.T) {
	a := loginClientHash("192.0.2.10:1234")
	b := loginClientHash("192.0.2.10:5678")
	if a != b || len(a) != 64 || a == "192.0.2.10" {
		t.Fatalf("unexpected client hash: %q, %q", a, b)
	}
	if a == loginClientHash("192.0.2.11:1234") {
		t.Fatal("distinct clients share a hash")
	}
}

func TestResolveLoginClientIPTrustsProxyOnlyFromPrivatePeer(t *testing.T) {
	reqLoopback := httptest.NewRequest("POST", "/v1/auth/login", nil)
	reqLoopback.RemoteAddr = "127.0.0.1:43210"
	reqLoopback.Header.Set("X-Real-IP", "203.0.113.5")
	if got := resolveLoginClientIP(reqLoopback); got != "203.0.113.5" {
		t.Fatalf("loopback peer should trust X-Real-IP, got %q", got)
	}

	reqPublic := httptest.NewRequest("POST", "/v1/auth/login", nil)
	reqPublic.RemoteAddr = "198.51.100.7:43210"
	reqPublic.Header.Set("X-Real-IP", "203.0.113.5")
	if got := resolveLoginClientIP(reqPublic); got != "198.51.100.7" {
		t.Fatalf("public peer must ignore X-Real-IP, got %q", got)
	}
}

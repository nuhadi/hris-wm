package routes

import "testing"

func TestNormalizeAllowedIPsAndMatch(t *testing.T) {
	ips, msg := normalizeAllowedIPs([]string{"203.0.113.10", " 103.10.20.0/24 ", "203.0.113.10"})
	if msg != "" {
		t.Fatalf("unexpected error: %s", msg)
	}
	if len(ips) != 2 || ips[0] != "203.0.113.10/32" || ips[1] != "103.10.20.0/24" {
		t.Fatalf("unexpected normalized IPs: %#v", ips)
	}
	if !isClientIPAllowed("203.0.113.10", ips) {
		t.Fatal("expected exact IP to match")
	}
	if !isClientIPAllowed("103.10.20.42", ips) {
		t.Fatal("expected CIDR IP to match")
	}
	if isClientIPAllowed("198.51.100.9", ips) {
		t.Fatal("expected non-office IP to be rejected")
	}
	if _, msg := normalizeAllowedIPs([]string{"not-an-ip"}); msg == "" {
		t.Fatal("expected invalid IP error")
	}
}

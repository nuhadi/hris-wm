package routes

import (
	"testing"
	"time"
)

func TestDynamicQRSignAndVerify(t *testing.T) {
	now := time.Unix(1700000010, 0)
	qr, exp := formatDynamicQR("br-1", "secret-key", now)
	if exp <= 0 || exp > 30 {
		t.Fatalf("unexpected expiresIn: %d", exp)
	}
	if ok, msg := verifyQRValue(qr, "br-1", "secret-key", true, now); !ok {
		t.Fatalf("expected valid dynamic QR, got error: %s", msg)
	}
	// Still valid within 1 slot tolerance (30s later).
	if ok, msg := verifyQRValue(qr, "br-1", "secret-key", true, now.Add(30*time.Second)); !ok {
		t.Fatalf("expected dynamic QR valid within 1 slot tolerance, got: %s", msg)
	}
	// Expired after 2+ slots (75s later).
	if ok, _ := verifyQRValue(qr, "br-1", "secret-key", true, now.Add(75*time.Second)); ok {
		t.Fatal("expected dynamic QR to expire after 2 slots")
	}
	// Static QR rejected when requireDynamic=true.
	if ok, _ := verifyQRValue("WMATT:br-1:secret-key", "br-1", "secret-key", true, now); ok {
		t.Fatal("expected static QR to be rejected when requireDynamic is enabled")
	}
}

func TestDetectAttendanceAnomalies(t *testing.T) {
	now := time.Unix(1700000000, 0)
	prevLat, prevLon := -6.200000, 106.816666
	prevAt := now.Add(-5 * time.Minute)

	// Exact same coords + suspicious 0.5m accuracy.
	flags := detectAttendanceAnomalies(-6.200000, 106.816666, 0.5, "111.94.95.121", now, &prevLat, &prevLon, "111.94.95.121", &prevAt)
	if len(flags) != 2 || flags[0] != "SUSPICIOUS_ACCURACY" || flags[1] != "EXACT_REPEAT_COORDS" {
		t.Fatalf("unexpected flags: %#v", flags)
	}

	// Impossible travel (>5km in 5 min).
	flagsTravel := detectAttendanceAnomalies(-6.300000, 106.900000, 12.0, "111.94.95.121", now, &prevLat, &prevLon, "111.94.95.121", &prevAt)
	if len(flagsTravel) != 1 || flagsTravel[0] != "IMPOSSIBLE_TRAVEL" {
		t.Fatalf("expected IMPOSSIBLE_TRAVEL, got %#v", flagsTravel)
	}

	// Normal movement & normal accuracy -> no flags.
	flagsNormal := detectAttendanceAnomalies(-6.200123, 106.816789, 15.0, "111.94.95.121", now, &prevLat, &prevLon, "111.94.95.121", &prevAt)
	if len(flagsNormal) != 0 {
		t.Fatalf("expected no flags for normal clock, got %#v", flagsNormal)
	}
}

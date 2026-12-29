package routes

import (
	"testing"
)

func TestLeaveBalanceFIFOAndPending(t *testing.T) {
	entries := []leaveLedgerEntry{
		{PolicyCode: "AL", Amount: 6, EffectiveDate: "2026-01-01", ExpiresAt: "2026-07-01"},
		{PolicyCode: "AL", Amount: 6, EffectiveDate: "2026-01-01", ExpiresAt: "2027-01-01"},
		{PolicyCode: "AL", Amount: -4, EffectiveDate: "2026-03-01"},
	}
	pendings := []leavePendingReservation{
		{Days: 1.5, BalanceStart: "2026-01-01", BalanceExp: "2027-01-01"},
	}
	granted, used, pending, available, expired := computeLeaveBalance(entries, pendings, "2026-04-01")
	if granted != 12 || used != 4 || pending != 1.5 || available != 6.5 || expired != 0 {
		t.Fatalf("unexpected balance before expiry: granted=%v used=%v pending=%v avail=%v exp=%v", granted, used, pending, available, expired)
	}

	// After 2026-07-01, the remaining 2 days of the first lot expire.
	granted, used, pending, available, expired = computeLeaveBalance(entries, pendings, "2026-07-02")
	if granted != 6 || used != 0 || pending != 1.5 || available != 4.5 || expired != 2 {
		t.Fatalf("unexpected balance after expiry: granted=%v used=%v pending=%v avail=%v exp=%v", granted, used, pending, available, expired)
	}
}

func TestLeaveFirstGrantAndProration(t *testing.T) {
	p := leavePolicy{
		Code:              "AL",
		Unit:              "quota",
		DefaultQuota:      12,
		EligibilityMonths: 0,
		RenewalMode:       "Fixed Date",
		RenewalMMDD:       "01-01",
		FirstGrantPolicy:  "Prorated",
		Active:            true,
	}
	e := leaveEmployeeInfo{
		EmployeeID:       "emp-1",
		EmploymentStatus: "Active",
		JoinDate:         "2026-07-01",
	}
	first := leaveFirstGrant(e, p)
	if first != "2026-07-01" {
		t.Fatalf("expected first grant 2026-07-01, got %s", first)
	}
	amt := leaveGrantAmount(p, first, first)
	if amt != 6 && amt != 6.5 {
		t.Fatalf("expected prorated amount ~6-6.5, got %v", amt)
	}
	p.FirstGrantPolicy = "Next renewal"
	if got := leaveFirstGrant(e, p); got != "2027-01-01" {
		t.Fatalf("expected next renewal 2027-01-01, got %s", got)
	}
}

func TestLeaveEligibilityAndDateHelpers(t *testing.T) {
	p := leavePolicy{
		Code:              "AL",
		EligibilityMonths: 12,
		Active:            true,
	}
	e := leaveEmployeeInfo{
		EmploymentStatus: "Active",
		JoinDate:         "2025-06-15",
	}
	if leaveEligible(e, p, "2026-06-14") {
		t.Fatalf("expected not eligible before 12 months")
	}
	if !leaveEligible(e, p, "2026-06-15") {
		t.Fatalf("expected eligible on 12-month anniversary")
	}
	if !leaveHalfStep(1.5) || leaveHalfStep(1.3) {
		t.Fatalf("half-step check failed")
	}
	if !leaveValidDate("2026-12-29") || leaveValidDate("2026-02-30") {
		t.Fatalf("valid date check failed")
	}
	if got := len(leaveDateRange("2026-12-28", "2026-12-30")); got != 3 {
		t.Fatalf("expected 3 dates in range, got %d", got)
	}
}

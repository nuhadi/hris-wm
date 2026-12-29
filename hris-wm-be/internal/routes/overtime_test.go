package routes

import (
	"testing"
)

func TestOvertimeCalcShiftExclusionAndOverlap(t *testing.T) {
	shift0817 := func(date string, offset int) otShiftDayRef {
		return buildOTShiftDayRef(date, offset, &otShiftEntry{Code: "MORNING", Name: "Morning", Start: "08:00", End: "17:00"}, nil)
	}

	// Overlapping with regular shift 15:00-19:00 => 120 min excluded, 120 min overtime
	res := otCalcFromShifts("2026-12-28", "2026-12-29", []otRangeInput{{Start: "15:00", End: "19:00", Day: 0}}, shift0817)
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	if res.Excluded != 120 || res.Minutes != 120 || res.After != 120 {
		t.Fatalf("unexpected calc: excluded=%d minutes=%d after=%d", res.Excluded, res.Minutes, res.After)
	}

	// Entirely inside regular shift
	res = otCalcFromShifts("2026-12-28", "2026-12-29", []otRangeInput{{Start: "09:00", End: "12:00", Day: 0}}, shift0817)
	if res.Error != "No overtime outside regular shift." {
		t.Fatalf("expected shift error, got %q", res.Error)
	}

	// Overlapping multiple ranges
	res = otCalcFromShifts("2026-12-28", "2026-12-29", []otRangeInput{
		{Start: "17:00", End: "20:00", Day: 0},
		{Start: "19:00", End: "21:00", Day: 0},
	}, shift0817)
	if res.Error != "Time ranges must not overlap." || len(res.Conflicts) != 2 {
		t.Fatalf("expected overlap conflict, got err=%q conflicts=%v", res.Error, res.Conflicts)
	}
}

func TestOvertimeCalcOvernightAndNoShift(t *testing.T) {
	noShift := func(date string, offset int) otShiftDayRef {
		return buildOTShiftDayRef(date, offset, nil, nil)
	}
	res := otCalcFromShifts("2026-12-28", "2026-12-29", []otRangeInput{
		{Start: "22:00", End: "02:00", Day: 0},
		{Start: "03:00", End: "05:00", Day: 1},
	}, noShift)
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	if res.Minutes != 360 || !res.Shift.Manual || len(res.ByDate) != 2 {
		t.Fatalf("unexpected overnight calc: minutes=%d manual=%v byDate=%v", res.Minutes, res.Shift.Manual, res.ByDate)
	}
}

func TestOvertimePayAndConversionHelpers(t *testing.T) {
	if got := otPayAmount(120, 40000); got != 80000 {
		t.Fatalf("expected 80000, got %d", got)
	}
	if !otIsCleaningPosition("  Cleaning   Service ") || otIsCleaningPosition("HR Staff") {
		t.Fatalf("cleaning service matching failed")
	}
	pol := otConversionPolicy{Enabled: true, MinutesPerDay: 480, Step: 0.5, ValidMonths: 12}
	if got := otConvLimit(pol, 300); got != 0.5 {
		t.Fatalf("expected conv limit 0.5, got %v", got)
	}
}

package routes

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/segmentio/ksuid"
	"hris-wm-be/internal/auth"
)

var otTimeRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

type otRangeInput struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Day   int    `json:"day"`
}

type otShiftDayRef struct {
	Offset  int      `json:"offset"`
	Date    string   `json:"date"`
	Status  string   `json:"status"`
	Labels  []string `json:"labels"`
	Start   *int     `json:"start"`
	End     *int     `json:"end"`
	Regular [][2]int `json:"regular"`
	Manual  bool     `json:"manual"`
}

type otShiftSnapshot struct {
	Status  string          `json:"status"`
	Labels  []string        `json:"labels"`
	Manual  bool            `json:"manual"`
	Days    []otShiftDayRef `json:"days"`
	Regular [][2]int        `json:"regular,omitempty"`
}

type otDateSubtotal struct {
	Date    string `json:"date"`
	Minutes int    `json:"minutes"`
}

type otCalcResult struct {
	Shift        otShiftSnapshot  `json:"shift"`
	Minutes      int              `json:"minutes"`
	InputMinutes int              `json:"inputMinutes"`
	Excluded     int              `json:"excluded"`
	Before       int              `json:"before"`
	After        int              `json:"after"`
	Other        int              `json:"other"`
	Raw          [][2]int         `json:"raw"`
	Eligible     [][2]int         `json:"eligible"`
	ByDate       []otDateSubtotal `json:"byDate"`
	Error        string           `json:"error"`
	Conflicts    []int            `json:"conflicts"`
}

type otRatePolicy struct {
	ID            string `json:"id"`
	EffectiveDate string `json:"effectiveDate"`
	StandardRate  int64  `json:"standardRate"`
	CleaningRate  int64  `json:"cleaningRate"`
	Reason        string `json:"reason"`
	ActorName     string `json:"actorName"`
}

type otRateSnapshot struct {
	Position  string `json:"position"`
	Rate      int64  `json:"rate"`
	Effective string `json:"effective"`
	Category  string `json:"category"`
}

type otConversionPolicy struct {
	Enabled       bool    `json:"enabled"`
	MinutesPerDay int     `json:"minutesPerDay"`
	Step          float64 `json:"step"`
	ValidMonths   int     `json:"validMonths"`
}

type otConversionDTO struct {
	ID                 string  `json:"id"`
	EmployeeID         string  `json:"employeeId"`
	Quantity           float64 `json:"quantity"`
	Minutes            int     `json:"minutes"`
	Days               float64 `json:"days"`
	RateMinutesPerDay  int     `json:"rateMinutesPerDay"`
	ValidMonths        int     `json:"validMonths"`
	Reason             string  `json:"reason"`
	Status             string  `json:"status"`
	CreatedAt          string  `json:"createdAt"`
}

func registerOvertimeRoutes(r *gin.RouterGroup, a *auth.Service) {
	r.GET("/overtime/summary/me", requirePermission(a, "overtime.self.view"), func(c *gin.Context) { otSummaryMe(c, a) })
	r.POST("/overtime/requests/preview", requirePermission(a, "overtime.self.submit"), func(c *gin.Context) { otPreviewRequest(c, a) })
	r.GET("/overtime/requests/me", requirePermission(a, "overtime.self.view"), func(c *gin.Context) { otListMyRequests(c, a) })
	r.GET("/overtime/requests", requireOvertimeHR(a, "overtime.manage.view"), func(c *gin.Context) { otListManagedRequests(c, a) })
	r.GET("/overtime/requests/:id", requireOvertimeAny(a), func(c *gin.Context) { otGetRequest(c, a, c.Param("id")) })
	r.GET("/overtime/requests/:id/attachment", requireOvertimeAny(a), func(c *gin.Context) { otDownloadAttachment(c, a, c.Param("id")) })
	r.POST("/overtime/requests", requirePermission(a, "overtime.self.submit"), func(c *gin.Context) { otCreateRequest(c, a) })
	r.POST("/overtime/requests/:id/cancel", requirePermission(a, "overtime.self.submit"), func(c *gin.Context) { otCancelRequest(c, a, c.Param("id")) })
	r.POST("/overtime/requests/:id/review", requireOvertimeHR(a, "overtime.manage.review"), func(c *gin.Context) { otReviewRequest(c, a, c.Param("id")) })

	r.GET("/overtime/conversions/me", requirePermission(a, "overtime.self.view"), func(c *gin.Context) { otListMyConversions(c, a) })
	r.POST("/overtime/conversions", requirePermission(a, "overtime.self.submit"), func(c *gin.Context) { otCreateDirectConversion(c, a) })

	r.GET("/overtime/policy", requireOvertimeAny(a), func(c *gin.Context) { otGetPolicy(c, a) })
	r.PUT("/overtime/policy/conversion", requireOvertimeHR(a, "overtime.manage.configure"), func(c *gin.Context) { otSaveConversionPolicy(c, a) })
	r.POST("/overtime/policy/rates", requireOvertimeHR(a, "overtime.manage.configure"), func(c *gin.Context) { otSaveRatePolicy(c, a) })
}

func requireOvertimeAny(a *auth.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := current(c)
		if !ok {
			fail(c, http.StatusUnauthorized, "Sesi tidak valid.")
			return
		}
		if a.Can(u, "overtime.self.view") || a.Can(u, "overtime.manage.view") || a.Can(u, "overtime.manage.configure") {
			c.Next()
			return
		}
		fail(c, http.StatusForbidden, "Akses tidak diizinkan.")
	}
}

func requireOvertimeHR(a *auth.Service, permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := current(c)
		if !ok {
			fail(c, http.StatusUnauthorized, "Sesi tidak valid.")
			return
		}
		if !leaveFullHR(u) || !a.Can(u, permission) {
			fail(c, http.StatusForbidden, "Akses khusus HR.")
			return
		}
		c.Next()
	}
}

func otParseTime(t string) (int, bool) {
	if !otTimeRe.MatchString(t) {
		return 0, false
	}
	h, _ := strconv.Atoi(t[:2])
	m, _ := strconv.Atoi(t[3:5])
	return h*60 + m, true
}

func otFormatClock(n int) string {
	n = ((n % 1440) + 1440) % 1440
	return fmt.Sprintf("%02d:%02d", n/60, n%60)
}

func otOverlap(a, b [2]int) bool {
	return a[0] < b[1] && b[0] < a[1]
}

func otRangeTimeline(r otRangeInput) ([2]int, bool) {
	st, ok1 := otParseTime(strings.TrimSpace(r.Start))
	en, ok2 := otParseTime(strings.TrimSpace(r.End))
	if !ok1 || !ok2 || (r.Day != 0 && r.Day != 1) {
		return [2]int{}, false
	}
	endDay := r.Day
	if en < st {
		endDay++
	}
	return [2]int{r.Day*1440 + st, endDay*1440 + en}, true
}

func otPayAmount(minutes int, rate int64) int64 {
	return int64(math.Round(float64(minutes) * float64(rate) / 60.0))
}

func otIsCleaningPosition(pos string) bool {
	clean := strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(pos))), " ")
	return clean == "cleaning service"
}

type otShiftEntry struct {
	Code  string
	Name  string
	Start string
	End   string
	Off   bool
}

func loadOTShiftRefForDate(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, userID, date string) otShiftDayRef {
	fetchShift := func(d string) *otShiftEntry {
		var start, end string
		var isOff bool
		err := db.QueryRowContext(ctx, `
			SELECT COALESCE(to_char(start_time,'HH24:MI'),''), COALESCE(to_char(end_time,'HH24:MI'),''), is_off
			FROM attendance_effective_shifts
			WHERE employee_id=$1 AND work_date=$2::date`, userID, d).Scan(&start, &end, &isOff)
		if err != nil {
			return nil
		}
		code := "SHIFT"
		name := "Scheduled"
		if isOff {
			code = "OFF"
			name = "Day off"
		}
		return &otShiftEntry{Code: code, Name: name, Start: start, End: end, Off: isOff}
	}
	return buildOTShiftDayRef(date, 0, fetchShift(date), fetchShift(leaveAddDays(date, -1)))
}

func buildOTShiftDayRef(date string, offset int, sh, prev *otShiftEntry) otShiftDayRef {
	valid := func(t *otShiftEntry) bool {
		if t == nil || t.Off || t.Code == "OFF" {
			return false
		}
		_, ok1 := otParseTime(t.Start)
		_, ok2 := otParseTime(t.End)
		return ok1 && ok2 && t.Start != t.End
	}
	var regular [][2]int
	var labels []string
	var startPtr, endPtr *int
	if valid(sh) {
		st, _ := otParseTime(sh.Start)
		en, _ := otParseTime(sh.End)
		sCopy, eCopy := st, en
		startPtr, endPtr = &sCopy, &eCopy
		endBound := en
		if endBound <= st {
			endBound = 1440
		}
		regular = append(regular, [2]int{st, endBound})
		suffix := ""
		if en < st {
			suffix = " (+1 day)"
		}
		labels = append(labels, sh.Name+" · "+sh.Start+"–"+sh.End+suffix)
	}
	if valid(prev) {
		ps, _ := otParseTime(prev.Start)
		pe, _ := otParseTime(prev.End)
		if pe < ps {
			regular = append(regular, [2]int{0, pe})
			labels = append(labels, "Previous overnight shift until "+prev.End)
		}
	}
	status := "No shift assigned"
	if sh != nil && (sh.Off || sh.Code == "OFF") {
		status = "Day off"
	} else if valid(sh) {
		status = "Scheduled"
	}
	return otShiftDayRef{
		Offset:  offset,
		Date:    date,
		Status:  status,
		Labels:  labels,
		Start:   startPtr,
		End:     endPtr,
		Regular: regular,
		Manual:  status == "No shift assigned",
	}
}

func otCalcFromShifts(d, today string, ranges []otRangeInput, shiftForDate func(date string, offset int) otShiftDayRef) otCalcResult {
	base := shiftForDate(d, 0)
	res := otCalcResult{
		Shift: otShiftSnapshot{
			Status:  base.Status,
			Labels:  base.Labels,
			Manual:  base.Manual,
			Regular: base.Regular,
			Days:    []otShiftDayRef{},
		},
		Raw:       [][2]int{},
		Eligible:  [][2]int{},
		ByDate:    []otDateSubtotal{},
		Conflicts: []int{},
	}
	if !leaveValidDate(d) || d > today {
		res.Error = "Choose a valid overtime date."
		return res
	}
	if len(ranges) == 0 || len(ranges) > 12 {
		res.Error = "Enter start and end time for every range."
		return res
	}
	raw := make([][2]int, 0, len(ranges))
	for _, r := range ranges {
		pair, ok := otRangeTimeline(r)
		if !ok {
			res.Error = "Enter start and end time for every range."
			return res
		}
		if pair[0] == pair[1] {
			res.Error = "Start and end time must be different."
			return res
		}
		raw = append(raw, pair)
	}
	conflictSet := map[int]bool{}
	for i := 0; i < len(raw); i++ {
		for j := i + 1; j < len(raw); j++ {
			if otOverlap(raw[i], raw[j]) {
				conflictSet[i] = true
				conflictSet[j] = true
			}
		}
	}
	if len(conflictSet) > 0 {
		for idx := range conflictSet {
			res.Conflicts = append(res.Conflicts, idx)
		}
		sort.Ints(res.Conflicts)
		res.Error = "Time ranges must not overlap."
		return res
	}
	sort.Slice(raw, func(i, j int) bool { return raw[i][0] < raw[j][0] })
	res.Raw = raw

	offsetSet := map[int]bool{}
	for _, p := range raw {
		startOff := p[0] / 1440
		endOff := (p[1] - 1) / 1440
		for off := startOff; off <= endOff; off++ {
			offsetSet[off] = true
		}
	}
	var offsets []int
	for off := range offsetSet {
		offsets = append(offsets, off)
	}
	sort.Ints(offsets)

	refs := make([]otShiftDayRef, 0, len(offsets))
	var combinedLabels []string
	manual := false
	for _, off := range offsets {
		refDate := leaveAddDays(d, off)
		ref := shiftForDate(refDate, off)
		refs = append(refs, ref)
		if ref.Manual {
			manual = true
		}
		labelText := ref.Status
		if len(ref.Labels) > 0 {
			labelText = strings.Join(ref.Labels, " · ")
		}
		combinedLabels = append(combinedLabels, ref.Date+" · "+labelText)
	}
	res.Shift.Days = refs
	res.Shift.Manual = manual
	res.Shift.Labels = combinedLabels

	inputMinutes := 0
	for _, p := range raw {
		inputMinutes += p[1] - p[0]
	}
	res.InputMinutes = inputMinutes

	var before, after, other, total int
	for _, day := range refs {
		offMin := day.Offset * 1440
		var segs [][2]int
		for _, p := range raw {
			if otOverlap(p, [2]int{offMin, offMin + 1440}) {
				a := p[0]
				if a < offMin {
					a = offMin
				}
				b := p[1]
				if b > offMin+1440 {
					b = offMin + 1440
				}
				segs = append(segs, [2]int{a - offMin, b - offMin})
			}
		}
		for _, reg := range day.Regular {
			var next [][2]int
			for _, seg := range segs {
				if !otOverlap(seg, reg) {
					next = append(next, seg)
					continue
				}
				if seg[0] < reg[0] {
					next = append(next, [2]int{seg[0], reg[0]})
				}
				if seg[1] > reg[1] {
					next = append(next, [2]int{reg[1], seg[1]})
				}
			}
			segs = next
		}
		subtotal := 0
		for _, seg := range segs {
			subtotal += seg[1] - seg[0]
			if day.Start == nil || day.End == nil {
				other += seg[1] - seg[0]
			} else {
				st := *day.Start
				en := *day.End
				bfr := 0
				minEnd := seg[1]
				if st < minEnd {
					minEnd = st
				}
				if minEnd > seg[0] {
					bfr = minEnd - seg[0]
				}
				aft := 0
				if en > st {
					maxStart := seg[0]
					if en > maxStart {
						maxStart = en
					}
					if seg[1] > maxStart {
						aft = seg[1] - maxStart
					}
				}
				before += bfr
				after += aft
				other += seg[1] - seg[0] - bfr - aft
			}
			res.Eligible = append(res.Eligible, [2]int{seg[0] + offMin, seg[1] + offMin})
		}
		res.ByDate = append(res.ByDate, otDateSubtotal{Date: day.Date, Minutes: subtotal})
		total += subtotal
	}
	res.Minutes = total
	res.Excluded = inputMinutes - total
	res.Before = before
	res.After = after
	res.Other = other
	if total == 0 {
		res.Error = "No overtime outside regular shift."
	}
	return res
}

func loadOTConversionPolicy(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (otConversionPolicy, error) {
	var p otConversionPolicy
	err := db.QueryRowContext(ctx, `SELECT enabled, minutes_per_day, step, valid_months FROM overtime_conversion_policies WHERE id=1`).
		Scan(&p.Enabled, &p.MinutesPerDay, &p.Step, &p.ValidMonths)
	if err == sql.ErrNoRows {
		return otConversionPolicy{Enabled: false, MinutesPerDay: 480, Step: 0.5, ValidMonths: 12}, nil
	}
	return p, err
}

func loadOTRatePolicies(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) ([]otRatePolicy, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, effective_date::text, standard_rate, cleaning_rate, reason, actor_name FROM overtime_rate_policies ORDER BY effective_date DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []otRatePolicy{}
	for rows.Next() {
		var r otRatePolicy
		if err := rows.Scan(&r.ID, &r.EffectiveDate, &r.StandardRate, &r.CleaningRate, &r.Reason, &r.ActorName); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func loadOTRateSnapshot(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, empID, date string) otRateSnapshot {
	var pos string
	_ = db.QueryRowContext(ctx, `SELECT COALESCE(position,'') FROM employee_directory WHERE id=$1`, empID).Scan(&pos)
	var eff string
	var std, clean int64 = 40000, 20000
	err := db.QueryRowContext(ctx, `SELECT effective_date::text, standard_rate, cleaning_rate FROM overtime_rate_policies WHERE effective_date <= $1::date ORDER BY effective_date DESC LIMIT 1`, date).
		Scan(&eff, &std, &clean)
	if err != nil {
		eff = "2000-01-01"
	}
	if otIsCleaningPosition(pos) {
		return otRateSnapshot{Position: pos, Rate: clean, Effective: eff, Category: "Cleaning Service"}
	}
	return otRateSnapshot{Position: pos, Rate: std, Effective: eff, Category: "Default"}
}

func getOTAvailableMinutes(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, empID string) (int, error) {
	var earned, converted int
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(SUM(approved_minutes),0) FROM overtime_requests WHERE employee_id=$1 AND status='Approved' AND disposition='Convertible'`, empID).Scan(&earned); err != nil {
		return 0, err
	}
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(SUM(minutes),0) FROM overtime_conversions WHERE employee_id=$1 AND status='Approved'`, empID).Scan(&converted); err != nil {
		return 0, err
	}
	avail := earned - converted
	if avail < 0 {
		avail = 0
	}
	return avail, nil
}

func otConvLimit(p otConversionPolicy, available int) float64 {
	unit := float64(p.MinutesPerDay) * p.Step
	if unit <= 0 {
		return 0
	}
	return math.Floor(float64(available)/unit) * p.Step
}

func otSummaryMe(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	e, err := loadLeaveEmployeeByUserID(c, a.DB, u.ID)
	if err != nil {
		fail(c, http.StatusNotFound, "Profil karyawan tidak ditemukan.")
		return
	}
	avail, err := getOTAvailableMinutes(c, a.DB, e.EmployeeID)
	if err != nil {
		writeError(c, err)
		return
	}
	convPol, err := loadOTConversionPolicy(c, a.DB)
	if err != nil {
		writeError(c, err)
		return
	}
	var reqCount, approvedMin, pendingCount int
	_ = a.DB.QueryRowContext(c, `SELECT COUNT(*), COALESCE(SUM(CASE WHEN status='Approved' THEN COALESCE(approved_minutes,0) ELSE 0 END),0), COALESCE(SUM(CASE WHEN status='Pending HR' THEN 1 ELSE 0 END),0) FROM overtime_requests WHERE employee_id=$1`, e.EmployeeID).
		Scan(&reqCount, &approvedMin, &pendingCount)
	_, _, _, clAvailable, _, _ := getLeaveBalanceForPolicy(c, a.DB, e.EmployeeID, "CL", attendanceToday(), "")
	ok(c, gin.H{
		"employee":           e,
		"requestedCount":     reqCount,
		"approvedMinutes":    approvedMin,
		"convertibleMinutes": avail,
		"pendingCount":       pendingCount,
		"clAvailable":        clAvailable,
		"conversionPolicy":   convPol,
	})
}

func otListMyConversions(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	rows, err := a.DB.QueryContext(c, `SELECT id, employee_id, quantity, minutes, days, rate_minutes_per_day, valid_months, reason, status, created_at FROM overtime_conversions WHERE user_id=$1 ORDER BY created_at DESC`, u.ID)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []otConversionDTO{}
	for rows.Next() {
		var x otConversionDTO
		var created time.Time
		if err := rows.Scan(&x.ID, &x.EmployeeID, &x.Quantity, &x.Minutes, &x.Days, &x.RateMinutesPerDay, &x.ValidMonths, &x.Reason, &x.Status, &created); err != nil {
			writeError(c, err)
			return
		}
		x.CreatedAt = created.Format(time.RFC3339)
		items = append(items, x)
	}
	ok(c, gin.H{"items": items})
}

// otCreateDirectConversion executes direct overtime-to-leave conversion with NO HR approval (auto-approved).
func otCreateDirectConversion(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	var p struct {
		Quantity float64 `json:"quantity"`
		Reason   string  `json:"reason"`
	}
	if !bind(c, &p) {
		return
	}
	p.Reason = strings.TrimSpace(p.Reason)
	if p.Reason == "" {
		fail(c, http.StatusBadRequest, "Reason is required.")
		return
	}

	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()

	convPol, err := loadOTConversionPolicy(c, tx)
	if err != nil {
		writeError(c, err)
		return
	}
	if !convPol.Enabled {
		fail(c, http.StatusForbidden, "Conversion disabled.")
		return
	}
	clPol, err := loadLeavePolicyByCode(c, tx, "CL")
	if err != nil || !clPol.Active {
		fail(c, http.StatusBadRequest, "Compensatory leave policy is inactive.")
		return
	}

	e, err := loadLeaveEmployeeByUserID(c, tx, u.ID)
	if err != nil {
		fail(c, http.StatusNotFound, "Profil karyawan tidak ditemukan.")
		return
	}
	// Serialize concurrent conversions for the same employee.
	var lockID string
	if err := tx.QueryRowContext(c, `SELECT id FROM employee_directory WHERE id=$1 FOR UPDATE`, e.EmployeeID).Scan(&lockID); err != nil {
		writeError(c, err)
		return
	}

	avail, err := getOTAvailableMinutes(c, tx, e.EmployeeID)
	if err != nil {
		writeError(c, err)
		return
	}
	maxQty := otConvLimit(convPol, avail)
	minutesFloat := p.Quantity * float64(convPol.MinutesPerDay)
	minutes := int(math.Round(minutesFloat))
	stepRatio := p.Quantity / convPol.Step
	if maxQty < convPol.Step || minutes > avail || p.Quantity < convPol.Step || p.Quantity > maxQty ||
		math.Abs(minutesFloat-float64(minutes)) > 1e-6 || math.Abs(stepRatio-math.Round(stepRatio)) > 1e-6 {
		fail(c, http.StatusBadRequest, fmt.Sprintf("Insufficient overtime balance or invalid quantity (max %g, step %g).", maxQty, convPol.Step))
		return
	}

	id := "CV-" + ksuid.New().String()
	today := attendanceToday()
	expiresAt := leaveAddMonths(today, convPol.ValidMonths)
	_, err = tx.ExecContext(c, `
		INSERT INTO overtime_conversions(id, employee_id, user_id, quantity, minutes, days, rate_minutes_per_day, valid_months, reason, status)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'Approved')`,
		id, e.EmployeeID, u.ID, p.Quantity, minutes, p.Quantity, convPol.MinutesPerDay, convPol.ValidMonths, p.Reason)
	if err != nil {
		writeError(c, err)
		return
	}
	if err := addLeaveLedgerEntry(c, tx, leaveLedgerEntry{
		ID:             "CVL-" + ksuid.New().String(),
		IdempotencyKey: id,
		EmployeeID:     e.EmployeeID,
		PolicyCode:     "CL",
		TxType:         "Overtime Conversion",
		Amount:         p.Quantity,
		EffectiveDate:  today,
		ExpiresAt:      expiresAt,
		Reason:         id + " · " + p.Reason,
		ActorName:      u.Name,
	}); err != nil {
		writeError(c, err)
		return
	}
	_, _ = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'overtime.converted','overtime','overtime_conversion',$3,$4)`,
		ksuid.New().String(), u.ID, id, fmt.Sprintf("%s mengonversi %d menit lembur menjadi %.1f hari CL.", u.Name, minutes, p.Quantity))
	if err := tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"id": id, "status": "Approved", "minutes": minutes, "days": p.Quantity, "expiresAt": expiresAt})
}

func otGetPolicy(c *gin.Context, a *auth.Service) {
	convPol, err := loadOTConversionPolicy(c, a.DB)
	if err != nil {
		writeError(c, err)
		return
	}
	rates, err := loadOTRatePolicies(c, a.DB)
	if err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"conversion": convPol, "rates": rates})
}

func otSaveConversionPolicy(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	var p otConversionPolicy
	if !bind(c, &p) {
		return
	}
	if p.MinutesPerDay < 1 || p.MinutesPerDay > 1440 || p.ValidMonths < 1 || p.ValidMonths > 36 ||
		(p.Step != 0.5 && p.Step != 1.0) || math.Abs(float64(p.MinutesPerDay)*p.Step-math.Round(float64(p.MinutesPerDay)*p.Step)) > 1e-6 {
		fail(c, http.StatusBadRequest, "Invalid conversion ratio or validity.")
		return
	}
	_, err := a.DB.ExecContext(c, `
		INSERT INTO overtime_conversion_policies(id, enabled, minutes_per_day, step, valid_months, updated_by, updated_at)
		VALUES(1,$1,$2,$3,$4,$5,now())
		ON CONFLICT (id) DO UPDATE SET enabled=$1, minutes_per_day=$2, step=$3, valid_months=$4, updated_by=$5, updated_at=now()`,
		p.Enabled, p.MinutesPerDay, p.Step, p.ValidMonths, u.ID)
	if err != nil {
		writeError(c, err)
		return
	}
	_, _ = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'overtime.conversion_policy_updated','overtime','overtime_conversion_policy','1',$3)`,
		ksuid.New().String(), u.ID, u.Name+" memperbarui kebijakan konversi lembur.")
	ok(c, p)
}

func otSaveRatePolicy(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	var p struct {
		EffectiveDate string `json:"effectiveDate"`
		StandardRate  int64  `json:"standardRate"`
		CleaningRate  int64  `json:"cleaningRate"`
		Reason        string `json:"reason"`
	}
	if !bind(c, &p) {
		return
	}
	p.Reason = strings.TrimSpace(p.Reason)
	today := attendanceToday()
	if !leaveValidDate(p.EffectiveDate) || p.EffectiveDate < today ||
		p.StandardRate <= 0 || p.CleaningRate <= 0 || p.StandardRate > 1_000_000_000 || p.CleaningRate > 1_000_000_000 ||
		p.Reason == "" {
		fail(c, http.StatusBadRequest, "Enter positive hourly rates, reason and a unique effective date today or later.")
		return
	}
	var exists bool
	if err := a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM overtime_rate_policies WHERE effective_date=$1::date)`, p.EffectiveDate).Scan(&exists); err != nil {
		writeError(c, err)
		return
	}
	if exists {
		fail(c, http.StatusConflict, "Enter positive hourly rates, reason and a unique effective date today or later.")
		return
	}
	id := "OTR-" + ksuid.New().String()
	_, err := a.DB.ExecContext(c, `
		INSERT INTO overtime_rate_policies(id, effective_date, standard_rate, cleaning_rate, reason, actor_name)
		VALUES($1,$2::date,$3,$4,$5,$6)`,
		id, p.EffectiveDate, p.StandardRate, p.CleaningRate, p.Reason, u.Name)
	if err != nil {
		writeError(c, err)
		return
	}
	_, _ = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'overtime.rates_updated','overtime','overtime_rate_policy',$3,$4)`,
		ksuid.New().String(), u.ID, id, u.Name+" memperbarui tarif lembur efektif "+p.EffectiveDate+".")
	ok(c, gin.H{"id": id, "effectiveDate": p.EffectiveDate, "standardRate": p.StandardRate, "cleaningRate": p.CleaningRate})
}

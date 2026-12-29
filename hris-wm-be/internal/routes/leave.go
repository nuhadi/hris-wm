package routes

import (
	"context"
	"database/sql"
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

var leavePolicyCodeRe = regexp.MustCompile(`^[A-Z0-9_-]{1,15}$`)
var leaveDateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

type leavePolicy struct {
	Code               string  `json:"code"`
	Name               string  `json:"name"`
	Unit               string  `json:"unit"`
	DefaultQuota       float64 `json:"defaultQuota"`
	EligibilityMonths  int     `json:"eligibilityMonths"`
	RenewalMode        string  `json:"renewalMode"`
	RenewalMMDD        string  `json:"renewalMmdd"`
	FirstGrantPolicy   string  `json:"firstGrantPolicy"`
	CarryOver          bool    `json:"carryOver"`
	Paid               bool    `json:"paid"`
	AttachmentRequired bool    `json:"attachmentRequired"`
	Active             bool    `json:"active"`
}

type leaveEmployeeInfo struct {
	EmployeeID       string `json:"employeeId"`
	UserID           string `json:"userId"`
	EmployeeCode     string `json:"employeeCode"`
	FullName         string `json:"fullName"`
	BranchID         string `json:"branchId"`
	BranchName       string `json:"branchName"`
	EmploymentStatus string `json:"employmentStatus"`
	JoinDate         string `json:"joinDate"`
	ResignationDate  string `json:"resignationDate,omitempty"`
	ManagerID        string `json:"managerId,omitempty"`
	ManagerUserID    string `json:"managerUserId,omitempty"`
}

type leaveLedgerEntry struct {
	ID                 string  `json:"id"`
	IdempotencyKey     string  `json:"idempotencyKey,omitempty"`
	EmployeeID         string  `json:"employeeId"`
	PolicyCode         string  `json:"policyCode"`
	PolicyName         string  `json:"policyName"`
	TxType             string  `json:"txType"`
	Amount             float64 `json:"amount"`
	EffectiveDate      string  `json:"effectiveDate"`
	EffectiveLeaveDate string  `json:"effectiveLeaveDate,omitempty"`
	ExpiresAt          string  `json:"expiresAt,omitempty"`
	Reason             string  `json:"reason"`
	ActorName          string  `json:"actorName"`
	CreatedAt          string  `json:"createdAt"`
}

type leaveBalanceSummary struct {
	PolicyCode         string  `json:"policyCode"`
	PolicyName         string  `json:"policyName"`
	Unit               string  `json:"unit"`
	Paid               bool    `json:"paid"`
	AttachmentRequired bool    `json:"attachmentRequired"`
	Eligible           bool    `json:"eligible"`
	EligibleDate       string  `json:"eligibleDate,omitempty"`
	Granted            float64 `json:"granted"`
	Used               float64 `json:"used"`
	Pending            float64 `json:"pending"`
	Available          float64 `json:"available"`
	Expired            float64 `json:"expired"`
}

type leaveBalanceLot struct {
	Date      string
	Expires   string
	Amount    float64
	Remaining float64
}

type leavePendingReservation struct {
	Days         float64
	BalanceStart string
	BalanceExp   string
}

func registerLeaveRoutes(r *gin.RouterGroup, a *auth.Service) {
	r.GET("/leave/policies", requireLeaveAny(a), func(c *gin.Context) { leaveListPolicies(c, a) })
	r.POST("/leave/policies", requirePermission(a, "leave.manage.configure"), func(c *gin.Context) { leaveSavePolicy(c, a, "") })
	r.PATCH("/leave/policies/:code", requirePermission(a, "leave.manage.configure"), func(c *gin.Context) { leaveSavePolicy(c, a, strings.ToUpper(strings.TrimSpace(c.Param("code")))) })

	r.GET("/leave/balances/me", requirePermission(a, "leave.self.view"), func(c *gin.Context) { leaveMyBalances(c, a) })
	r.GET("/leave/balances", requireLeaveHR(a, "leave.manage.view"), func(c *gin.Context) { leaveEmployeeBalances(c, a) })
	r.GET("/leave/employees", requireLeaveHR(a, "leave.manage.view"), func(c *gin.Context) { leaveListEmployees(c, a) })
	r.POST("/leave/renew", requireLeaveHR(a, "leave.manage.adjust"), func(c *gin.Context) { leaveRunRenewal(c, a) })
	r.POST("/leave/adjustments", requireLeaveHR(a, "leave.manage.adjust"), func(c *gin.Context) { leaveCreateAdjustment(c, a) })

	r.POST("/leave/requests/preview", requirePermission(a, "leave.self.submit"), func(c *gin.Context) { leavePreviewRequest(c, a) })
	r.GET("/leave/requests/me", requirePermission(a, "leave.self.view"), func(c *gin.Context) { leaveListMyRequests(c, a) })
	r.GET("/leave/requests", requirePermission(a, "leave.manage.view"), func(c *gin.Context) { leaveListManagedRequests(c, a) })
	r.GET("/leave/requests/:id", requireLeaveAny(a), func(c *gin.Context) { leaveGetRequest(c, a, c.Param("id")) })
	r.GET("/leave/requests/:id/attachment", requireLeaveAny(a), func(c *gin.Context) { leaveDownloadAttachment(c, a, c.Param("id")) })
	r.POST("/leave/requests", requirePermission(a, "leave.self.submit"), func(c *gin.Context) { leaveCreateRequest(c, a) })
	r.POST("/leave/requests/:id/cancel", requirePermission(a, "leave.self.submit"), func(c *gin.Context) { leaveCancelRequest(c, a, c.Param("id")) })
	r.POST("/leave/requests/:id/review", requirePermission(a, "leave.manage.review"), func(c *gin.Context) { leaveReviewRequest(c, a, c.Param("id")) })
}

func requireLeaveAny(a *auth.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := current(c)
		if !ok {
			fail(c, http.StatusUnauthorized, "Sesi tidak valid.")
			return
		}
		if a.Can(u, "leave.self.view") || a.Can(u, "leave.manage.view") || a.Can(u, "leave.manage.configure") {
			c.Next()
			return
		}
		fail(c, http.StatusForbidden, "Akses tidak diizinkan.")
	}
}

func leaveFullHR(u auth.User) bool {
	hr, admin := attendanceRoles(u)
	return hr || admin
}

func requireLeaveHR(a *auth.Service, permission string) gin.HandlerFunc {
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

func leaveValidDate(s string) bool {
	if !leaveDateRe.MatchString(s) {
		return false
	}
	t, err := time.Parse("2006-01-02", s)
	return err == nil && t.Format("2006-01-02") == s
}

func leaveAddDays(s string, n int) string {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return s
	}
	return t.AddDate(0, 0, n).Format("2006-01-02")
}

func leaveAddMonths(s string, months int) string {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return s
	}
	day := t.Day()
	first := time.Date(t.Year(), t.Month(), 1, 12, 0, 0, 0, time.UTC).AddDate(0, months, 0)
	lastDay := time.Date(first.Year(), first.Month()+1, 0, 12, 0, 0, 0, time.UTC).Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(first.Year(), first.Month(), day, 12, 0, 0, 0, time.UTC).Format("2006-01-02")
}

func leaveDateRange(start, end string) []string {
	if !leaveValidDate(start) || !leaveValidDate(end) || start > end {
		return nil
	}
	var out []string
	for d := start; d <= end && len(out) < 367; d = leaveAddDays(d, 1) {
		out = append(out, d)
	}
	return out
}

func leaveHalfStep(v float64) bool {
	return math.Abs(v*2-math.Round(v*2)) < 1e-9
}

func leaveGrantDate(joinDate string, months int) string {
	if joinDate != "" && leaveValidDate(joinDate) {
		return leaveAddMonths(joinDate, months)
	}
	if months == 0 {
		return "2000-01-01"
	}
	return ""
}

func leaveNextRenewal(p leavePolicy, first, asOf string) string {
	if p.RenewalMode == "Never" {
		return ""
	}
	if p.RenewalMode == "Anniversary" {
		z := first
		for z <= asOf {
			z = leaveAddMonths(z, 12)
		}
		return z
	}
	mmdd := p.RenewalMMDD
	if mmdd == "" {
		mmdd = "01-01"
	}
	z := asOf[:4] + "-" + mmdd
	if z <= asOf {
		t, _ := time.Parse("2006-01-02", asOf)
		z = t.AddDate(1, 0, 0).Format("2006") + "-" + mmdd
	}
	return z
}

func leaveFirstGrant(e leaveEmployeeInfo, p leavePolicy) string {
	t := leaveGrantDate(e.JoinDate, p.EligibilityMonths)
	if t == "" {
		return ""
	}
	if p.RenewalMode == "Fixed Date" && p.FirstGrantPolicy == "Next renewal" && !strings.HasSuffix(t, p.RenewalMMDD) {
		return leaveNextRenewal(p, t, t)
	}
	return t
}

func leaveGrantAmount(p leavePolicy, first, period string) float64 {
	if p.RenewalMode == "Fixed Date" && p.FirstGrantPolicy == "Prorated" && period == first && !strings.HasSuffix(first, p.RenewalMMDD) {
		n := leaveNextRenewal(p, first, first)
		nt, e1 := time.Parse("2006-01-02", n)
		ft, e2 := time.Parse("2006-01-02", first)
		pt, e3 := time.Parse("2006-01-02", nt.AddDate(-1, 0, 0).Format("2006")+"-"+p.RenewalMMDD)
		if e1 == nil && e2 == nil && e3 == nil && nt.After(pt) {
			ratio := float64(nt.Sub(ft)) / float64(nt.Sub(pt))
			return math.Ceil(p.DefaultQuota*ratio*2) / 2
		}
	}
	return p.DefaultQuota
}

func leaveEffective(e leaveEmployeeInfo, date string) bool {
	if e.EmploymentStatus == "Inactive" {
		return false
	}
	if e.JoinDate != "" && e.JoinDate > date {
		return false
	}
	if e.ResignationDate != "" && date >= e.ResignationDate {
		return false
	}
	return true
}

func leaveEligible(e leaveEmployeeInfo, p leavePolicy, date string) bool {
	if !p.Active || !leaveEffective(e, date) {
		return false
	}
	start := leaveGrantDate(e.JoinDate, p.EligibilityMonths)
	return start != "" && date >= start
}

func leaveCycle(e leaveEmployeeInfo, p leavePolicy, date string) (start, expiry string) {
	first := leaveFirstGrant(e, p)
	if first == "" {
		return "", ""
	}
	cur := first
	n := leaveNextRenewal(p, first, first)
	for n != "" && n <= date {
		cur = n
		n = leaveNextRenewal(p, first, n)
	}
	if p.CarryOver {
		return cur, ""
	}
	return cur, n
}

func computeLeaveBalance(entries []leaveLedgerEntry, pendings []leavePendingReservation, asOf string) (granted, used, pending, available, expired float64) {
	sorted := make([]leaveLedgerEntry, 0, len(entries))
	for _, x := range entries {
		if x.EffectiveDate <= asOf {
			sorted = append(sorted, x)
		}
	}
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].EffectiveDate != sorted[j].EffectiveDate {
			return sorted[i].EffectiveDate < sorted[j].EffectiveDate
		}
		return sorted[i].Amount > sorted[j].Amount
	})
	var lots []leaveBalanceLot
	for _, x := range sorted {
		if x.Amount > 0 {
			lots = append(lots, leaveBalanceLot{Date: x.EffectiveDate, Expires: x.ExpiresAt, Amount: x.Amount, Remaining: x.Amount})
			continue
		}
		need := -x.Amount
		var idxs []int
		for i, l := range lots {
			if l.Expires == "" || x.EffectiveDate < l.Expires {
				idxs = append(idxs, i)
			}
		}
		sort.Slice(idxs, func(i, j int) bool {
			ei := lots[idxs[i]].Expires
			ej := lots[idxs[j]].Expires
			if ei == "" {
				ei = "9999-12-31"
			}
			if ej == "" {
				ej = "9999-12-31"
			}
			return ei < ej
		})
		for _, idx := range idxs {
			take := math.Min(need, lots[idx].Remaining)
			lots[idx].Remaining -= take
			need -= take
			if need <= 1e-9 {
				break
			}
		}
	}
	var availRaw float64
	for _, l := range lots {
		if l.Expires == "" || asOf < l.Expires {
			granted += l.Amount
			availRaw += l.Remaining
		} else {
			expired += l.Remaining
		}
	}
	used = granted - availRaw
	for _, p := range pendings {
		if (p.BalanceExp == "" || asOf < p.BalanceExp) && (p.BalanceStart == "" || p.BalanceStart <= asOf) {
			pending += p.Days
		}
	}
	available = math.Max(0, math.Round((availRaw-pending)*10)/10)
	granted = math.Round(granted*10) / 10
	used = math.Round(used*10) / 10
	pending = math.Round(pending*10) / 10
	expired = math.Round(expired*10) / 10
	return
}

func loadLeavePolicies(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, activeOnly bool) ([]leavePolicy, error) {
	q := `SELECT code, name, unit, default_quota, eligibility_months, renewal_mode, renewal_mmdd, first_grant_policy, carry_over, paid, attachment_required, active FROM leave_policies`
	if activeOnly {
		q += ` WHERE active=true`
	}
	q += ` ORDER BY code`
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []leavePolicy{}
	for rows.Next() {
		var p leavePolicy
		if err := rows.Scan(&p.Code, &p.Name, &p.Unit, &p.DefaultQuota, &p.EligibilityMonths, &p.RenewalMode, &p.RenewalMMDD, &p.FirstGrantPolicy, &p.CarryOver, &p.Paid, &p.AttachmentRequired, &p.Active); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func loadLeavePolicyByCode(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, code string) (leavePolicy, error) {
	var p leavePolicy
	err := db.QueryRowContext(ctx, `SELECT code, name, unit, default_quota, eligibility_months, renewal_mode, renewal_mmdd, first_grant_policy, carry_over, paid, attachment_required, active FROM leave_policies WHERE code=$1`, code).
		Scan(&p.Code, &p.Name, &p.Unit, &p.DefaultQuota, &p.EligibilityMonths, &p.RenewalMode, &p.RenewalMMDD, &p.FirstGrantPolicy, &p.CarryOver, &p.Paid, &p.AttachmentRequired, &p.Active)
	return p, err
}

func loadLeaveEmployeeByUserID(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, userID string) (leaveEmployeeInfo, error) {
	var e leaveEmployeeInfo
	err := db.QueryRowContext(ctx, `
		SELECT d.id, d.linked_user_id, COALESCE(d.employee_code,''), d.full_name, COALESCE(d.branch_id,''), COALESCE(b.name,''),
			d.employment_status, COALESCE(d.join_date::text,''), COALESCE(d.resignation_date::text,''),
			COALESCE(d.manager_id,''), COALESCE(m.linked_user_id,'')
		FROM employee_directory d
		LEFT JOIN branches b ON b.id=d.branch_id
		LEFT JOIN employee_directory m ON m.id=d.manager_id AND m.deleted_at IS NULL
		WHERE d.linked_user_id=$1 AND d.deleted_at IS NULL`, userID).
		Scan(&e.EmployeeID, &e.UserID, &e.EmployeeCode, &e.FullName, &e.BranchID, &e.BranchName, &e.EmploymentStatus, &e.JoinDate, &e.ResignationDate, &e.ManagerID, &e.ManagerUserID)
	return e, err
}

func loadLeaveEmployeeByID(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, empID string) (leaveEmployeeInfo, error) {
	var e leaveEmployeeInfo
	err := db.QueryRowContext(ctx, `
		SELECT d.id, COALESCE(d.linked_user_id,''), COALESCE(d.employee_code,''), d.full_name, COALESCE(d.branch_id,''), COALESCE(b.name,''),
			d.employment_status, COALESCE(d.join_date::text,''), COALESCE(d.resignation_date::text,''),
			COALESCE(d.manager_id,''), COALESCE(m.linked_user_id,'')
		FROM employee_directory d
		LEFT JOIN branches b ON b.id=d.branch_id
		LEFT JOIN employee_directory m ON m.id=d.manager_id AND m.deleted_at IS NULL
		WHERE d.id=$1 AND d.deleted_at IS NULL`, empID).
		Scan(&e.EmployeeID, &e.UserID, &e.EmployeeCode, &e.FullName, &e.BranchID, &e.BranchName, &e.EmploymentStatus, &e.JoinDate, &e.ResignationDate, &e.ManagerID, &e.ManagerUserID)
	return e, err
}

func loadLeaveLedgerForEmployee(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, empID string) ([]leaveLedgerEntry, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT l.id, COALESCE(l.idempotency_key,''), l.employee_id, l.policy_code, p.name, l.tx_type, l.amount,
			l.effective_date::text, COALESCE(l.effective_leave_date::text,''), COALESCE(l.expires_at::text,''),
			l.reason, l.actor_name, l.created_at
		FROM leave_ledger l
		JOIN leave_policies p ON p.code=l.policy_code
		WHERE l.employee_id=$1
		ORDER BY l.effective_date DESC, l.created_at DESC`, empID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []leaveLedgerEntry{}
	for rows.Next() {
		var x leaveLedgerEntry
		var created time.Time
		if err := rows.Scan(&x.ID, &x.IdempotencyKey, &x.EmployeeID, &x.PolicyCode, &x.PolicyName, &x.TxType, &x.Amount,
			&x.EffectiveDate, &x.EffectiveLeaveDate, &x.ExpiresAt, &x.Reason, &x.ActorName, &created); err != nil {
			return nil, err
		}
		x.CreatedAt = created.Format(time.RFC3339)
		out = append(out, x)
	}
	return out, rows.Err()
}

func loadLeavePendingReservations(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, empID, policyCode, skipID string) ([]leavePendingReservation, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT days, COALESCE(balance_start::text,''), COALESCE(balance_expiry::text,'')
		FROM leave_requests
		WHERE employee_id=$1 AND policy_code=$2 AND status IN ('Pending Manager','Pending HR') AND ($3='' OR id<>$3)`, empID, policyCode, skipID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []leavePendingReservation
	for rows.Next() {
		var r leavePendingReservation
		if err := rows.Scan(&r.Days, &r.BalanceStart, &r.BalanceExp); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func getLeaveBalanceForPolicy(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, empID, policyCode, asOf, skipID string) (granted, used, pending, available, expired float64, err error) {
	allLedger, err := loadLeaveLedgerForEmployee(ctx, db, empID)
	if err != nil {
		return 0, 0, 0, 0, 0, err
	}
	var filtered []leaveLedgerEntry
	for _, x := range allLedger {
		if x.PolicyCode == policyCode {
			filtered = append(filtered, x)
		}
	}
	pendings, err := loadLeavePendingReservations(ctx, db, empID, policyCode, skipID)
	if err != nil {
		return 0, 0, 0, 0, 0, err
	}
	granted, used, pending, available, expired = computeLeaveBalance(filtered, pendings, asOf)
	return
}

// addLeaveLedgerEntry inserts an immutable leave ledger transaction (reusable by Overtime direct conversion).
func addLeaveLedgerEntry(ctx context.Context, tx *sql.Tx, entry leaveLedgerEntry) error {
	if entry.ID == "" {
		entry.ID = "LB-" + ksuid.New().String()
	}
	var idem any
	if entry.IdempotencyKey != "" {
		idem = entry.IdempotencyKey
	}
	var effLeave, expires any
	if entry.EffectiveLeaveDate != "" {
		effLeave = entry.EffectiveLeaveDate
	}
	if entry.ExpiresAt != "" {
		expires = entry.ExpiresAt
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO leave_ledger(id, idempotency_key, employee_id, policy_code, tx_type, amount, effective_date, effective_leave_date, expires_at, reason, actor_name)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (idempotency_key) DO NOTHING`,
		entry.ID, idem, entry.EmployeeID, entry.PolicyCode, entry.TxType, entry.Amount,
		entry.EffectiveDate, effLeave, expires, entry.Reason, entry.ActorName)
	return err
}

func runLeaveRenewalTx(ctx context.Context, tx *sql.Tx, asOf, onlyEmpID string) (int, error) {
	policies, err := loadLeavePolicies(ctx, tx, true)
	if err != nil {
		return 0, err
	}
	q := `
		SELECT d.id, COALESCE(d.linked_user_id,''), COALESCE(d.employee_code,''), d.full_name, COALESCE(d.branch_id,''), '',
			d.employment_status, COALESCE(d.join_date::text,''), COALESCE(d.resignation_date::text,''),
			COALESCE(d.manager_id,''), ''
		FROM employee_directory d
		WHERE d.deleted_at IS NULL AND d.employment_status='Active'`
	var args []any
	if onlyEmpID != "" {
		q += ` AND d.id=$1`
		args = append(args, onlyEmpID)
	}
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	var emps []leaveEmployeeInfo
	for rows.Next() {
		var e leaveEmployeeInfo
		if err := rows.Scan(&e.EmployeeID, &e.UserID, &e.EmployeeCode, &e.FullName, &e.BranchID, &e.BranchName, &e.EmploymentStatus, &e.JoinDate, &e.ResignationDate, &e.ManagerID, &e.ManagerUserID); err != nil {
			rows.Close()
			return 0, err
		}
		emps = append(emps, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	count := 0
	for _, e := range emps {
		if !leaveEffective(e, asOf) {
			continue
		}
		for _, p := range policies {
			if p.Unit != "quota" || p.DefaultQuota <= 0 {
				continue
			}
			first := leaveFirstGrant(e, p)
			if first == "" || first > asOf {
				continue
			}
			periods := []string{first}
			next := leaveNextRenewal(p, first, first)
			for next != "" && next <= asOf && len(periods) < 100 {
				periods = append(periods, next)
				next = leaveNextRenewal(p, first, next)
			}
			prev := periods[len(periods)-1]
			key := e.EmployeeID + "|" + p.Code + "|" + prev
			var expires any
			if !p.CarryOver {
				if nx := leaveNextRenewal(p, first, prev); nx != "" {
					expires = nx
				}
			}
			reason := "Scheduled renewal"
			if prev == first {
				reason = "First eligibility"
			}
			res, err := tx.ExecContext(ctx, `
				INSERT INTO leave_ledger(id, idempotency_key, employee_id, policy_code, tx_type, amount, effective_date, expires_at, reason, actor_name)
				VALUES($1,$2,$3,$4,'Renewal',$5,$6,$7,$8,'System')
				ON CONFLICT (idempotency_key) DO NOTHING`,
				"LB-"+ksuid.New().String(), key, e.EmployeeID, p.Code, leaveGrantAmount(p, first, prev), prev, expires, reason)
			if err != nil {
				return count, err
			}
			if aff, _ := res.RowsAffected(); aff > 0 {
				count++
			}
		}
	}
	return count, nil
}

func buildBalanceSummaries(ctx context.Context, a *auth.Service, e leaveEmployeeInfo, asOf string) ([]leaveBalanceSummary, []leaveLedgerEntry, error) {
	policies, err := loadLeavePolicies(ctx, a.DB, true)
	if err != nil {
		return nil, nil, err
	}
	ledger, err := loadLeaveLedgerForEmployee(ctx, a.DB, e.EmployeeID)
	if err != nil {
		return nil, nil, err
	}
	byPolicy := map[string][]leaveLedgerEntry{}
	for _, x := range ledger {
		byPolicy[x.PolicyCode] = append(byPolicy[x.PolicyCode], x)
	}
	summaries := make([]leaveBalanceSummary, 0, len(policies))
	for _, p := range policies {
		s := leaveBalanceSummary{
			PolicyCode:         p.Code,
			PolicyName:         p.Name,
			Unit:               p.Unit,
			Paid:               p.Paid,
			AttachmentRequired: p.AttachmentRequired,
			Eligible:           leaveEligible(e, p, asOf),
			EligibleDate:       leaveGrantDate(e.JoinDate, p.EligibilityMonths),
		}
		if p.Unit == "quota" {
			pendings, err := loadLeavePendingReservations(ctx, a.DB, e.EmployeeID, p.Code, "")
			if err != nil {
				return nil, nil, err
			}
			s.Granted, s.Used, s.Pending, s.Available, s.Expired = computeLeaveBalance(byPolicy[p.Code], pendings, asOf)
		}
		summaries = append(summaries, s)
	}
	return summaries, ledger, nil
}

func leaveListPolicies(c *gin.Context, a *auth.Service) {
	includeAll := c.Query("all") == "1"
	if includeAll {
		u, _ := current(c)
		if !a.Can(u, "leave.manage.configure") && !a.Can(u, "leave.manage.view") {
			includeAll = false
		}
	}
	items, err := loadLeavePolicies(c, a.DB, !includeAll)
	if err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"items": items})
}

func leaveSavePolicy(c *gin.Context, a *auth.Service, existingCode string) {
	u, _ := current(c)
	var p leavePolicy
	if !bind(c, &p) {
		return
	}
	p.Code = strings.ToUpper(strings.TrimSpace(p.Code))
	p.Name = strings.TrimSpace(p.Name)
	p.RenewalMMDD = strings.TrimSpace(p.RenewalMMDD)
	if p.RenewalMMDD == "" {
		p.RenewalMMDD = "01-01"
	}
	if p.FirstGrantPolicy == "" {
		p.FirstGrantPolicy = "At eligibility"
	}
	if existingCode != "" && p.Code == "" {
		p.Code = existingCode
	}
	if !leavePolicyCodeRe.MatchString(p.Code) || p.Name == "" || (p.Unit != "quota" && p.Unit != "unlimited") ||
		p.DefaultQuota < 0 || !leaveHalfStep(p.DefaultQuota) || p.EligibilityMonths < 0 || p.EligibilityMonths > 120 ||
		(p.RenewalMode != "Anniversary" && p.RenewalMode != "Fixed Date" && p.RenewalMode != "Never") ||
		(p.FirstGrantPolicy != "At eligibility" && p.FirstGrantPolicy != "Next renewal" && p.FirstGrantPolicy != "Prorated") ||
		(p.RenewalMode == "Fixed Date" && !leaveValidDate("2027-"+p.RenewalMMDD)) {
		fail(c, http.StatusBadRequest, "Invalid or duplicate leave policy.")
		return
	}
	if existingCode != "" && p.Code != existingCode {
		fail(c, http.StatusBadRequest, "Kode leave policy tidak dapat diubah.")
		return
	}
	if p.Unit == "unlimited" {
		p.DefaultQuota = 0
	}
	if existingCode == "" {
		var exists bool
		if err := a.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM leave_policies WHERE code=$1)`, p.Code).Scan(&exists); err != nil {
			writeError(c, err)
			return
		}
		if exists {
			fail(c, http.StatusConflict, "Invalid or duplicate leave policy.")
			return
		}
		_, err := a.DB.ExecContext(c, `
			INSERT INTO leave_policies(code, name, unit, default_quota, eligibility_months, renewal_mode, renewal_mmdd, first_grant_policy, carry_over, paid, attachment_required, active, updated_by)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
			p.Code, p.Name, p.Unit, p.DefaultQuota, p.EligibilityMonths, p.RenewalMode, p.RenewalMMDD, p.FirstGrantPolicy, p.CarryOver, p.Paid, p.AttachmentRequired, p.Active, u.ID)
		if err != nil {
			writeError(c, err)
			return
		}
	} else {
		res, err := a.DB.ExecContext(c, `
			UPDATE leave_policies SET name=$2, unit=$3, default_quota=$4, eligibility_months=$5, renewal_mode=$6, renewal_mmdd=$7, first_grant_policy=$8, carry_over=$9, paid=$10, attachment_required=$11, active=$12, updated_by=$13, updated_at=now()
			WHERE code=$1`,
			p.Code, p.Name, p.Unit, p.DefaultQuota, p.EligibilityMonths, p.RenewalMode, p.RenewalMMDD, p.FirstGrantPolicy, p.CarryOver, p.Paid, p.AttachmentRequired, p.Active, u.ID)
		if err != nil {
			writeError(c, err)
			return
		}
		if aff, _ := res.RowsAffected(); aff == 0 {
			fail(c, http.StatusNotFound, "Leave policy tidak ditemukan.")
			return
		}
	}
	_, _ = a.DB.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'leave.policy_saved','leave','leave_policy',$3,$4)`,
		ksuid.New().String(), u.ID, p.Code, u.Name+" menyimpan kebijakan cuti "+p.Code+" ("+p.Name+").")
	ok(c, p)
}

func leaveMyBalances(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	e, err := loadLeaveEmployeeByUserID(c, a.DB, u.ID)
	if err == sql.ErrNoRows {
		fail(c, http.StatusNotFound, "Profil karyawan tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	today := attendanceToday()
	tx, err := a.DB.BeginTx(c, nil)
	if err == nil {
		_, _ = runLeaveRenewalTx(c, tx, today, e.EmployeeID)
		_ = tx.Commit()
	}
	balances, ledger, err := buildBalanceSummaries(c, a, e, today)
	if err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"employee": e, "balances": balances, "ledger": ledger})
}

func leaveListEmployees(c *gin.Context, a *auth.Service) {
	rows, err := a.DB.QueryContext(c, `
		SELECT d.id, COALESCE(d.employee_code,''), d.full_name, COALESCE(b.name,''), d.employment_status, COALESCE(d.join_date::text,'')
		FROM employee_directory d
		LEFT JOIN branches b ON b.id=d.branch_id
		WHERE d.deleted_at IS NULL
		ORDER BY d.full_name LIMIT 1000`)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, code, name, branch, status, join string
		if err := rows.Scan(&id, &code, &name, &branch, &status, &join); err != nil {
			writeError(c, err)
			return
		}
		items = append(items, gin.H{"employeeId": id, "employeeCode": code, "fullName": name, "branchName": branch, "employmentStatus": status, "joinDate": join})
	}
	ok(c, gin.H{"items": items})
}

func leaveEmployeeBalances(c *gin.Context, a *auth.Service) {
	empID := strings.TrimSpace(c.Query("employeeId"))
	if empID == "" {
		fail(c, http.StatusBadRequest, "employeeId wajib diisi.")
		return
	}
	e, err := loadLeaveEmployeeByID(c, a.DB, empID)
	if err == sql.ErrNoRows {
		fail(c, http.StatusNotFound, "Karyawan tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	today := attendanceToday()
	tx, err := a.DB.BeginTx(c, nil)
	if err == nil {
		_, _ = runLeaveRenewalTx(c, tx, today, e.EmployeeID)
		_ = tx.Commit()
	}
	balances, ledger, err := buildBalanceSummaries(c, a, e, today)
	if err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"employee": e, "balances": balances, "ledger": ledger})
}

func leaveRunRenewal(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	count, err := runLeaveRenewalTx(c, tx, attendanceToday(), "")
	if err != nil {
		writeError(c, err)
		return
	}
	_, _ = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'leave.renewal_run','leave','leave_ledger','bulk',$3)`,
		ksuid.New().String(), u.ID, u.Name+" menjalankan renewal cuti ("+strconv.Itoa(count)+" grant baru).")
	if err := tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"created": count})
}

func leaveCreateAdjustment(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	var p struct {
		EmployeeID    string  `json:"employeeId"`
		PolicyCode    string  `json:"policyCode"`
		Direction     int     `json:"direction"`
		Days          float64 `json:"days"`
		EffectiveDate string  `json:"effectiveDate"`
		ExpiryDate    string  `json:"expiryDate"`
		Reason        string  `json:"reason"`
	}
	if !bind(c, &p) {
		return
	}
	p.PolicyCode = strings.ToUpper(strings.TrimSpace(p.PolicyCode))
	p.Reason = strings.TrimSpace(p.Reason)
	if (p.Direction != 1 && p.Direction != -1) || p.Days <= 0 || !leaveHalfStep(p.Days) || !leaveValidDate(p.EffectiveDate) ||
		(p.ExpiryDate != "" && (!leaveValidDate(p.ExpiryDate) || p.ExpiryDate < p.EffectiveDate)) || p.Reason == "" {
		fail(c, http.StatusBadRequest, "Invalid adjustment or insufficient balance.")
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	e, err := loadLeaveEmployeeByID(c, tx, p.EmployeeID)
	if err == sql.ErrNoRows {
		fail(c, http.StatusNotFound, "Karyawan tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if e.EmploymentStatus != "Active" {
		fail(c, http.StatusBadRequest, "Karyawan tidak aktif.")
		return
	}
	pol, err := loadLeavePolicyByCode(c, tx, p.PolicyCode)
	if err == sql.ErrNoRows || !pol.Active || pol.Unit != "quota" {
		fail(c, http.StatusBadRequest, "Leave policy tidak aktif atau bukan tipe quota.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	// Lock employee row to serialize concurrent balance mutations.
	var lockID string
	if err := tx.QueryRowContext(c, `SELECT id FROM employee_directory WHERE id=$1 FOR UPDATE`, e.EmployeeID).Scan(&lockID); err != nil {
		writeError(c, err)
		return
	}
	amount := p.Days * float64(p.Direction)
	if amount < 0 {
		_, _, _, avail, _, err := getLeaveBalanceForPolicy(c, tx, e.EmployeeID, pol.Code, p.EffectiveDate, "")
		if err != nil {
			writeError(c, err)
			return
		}
		if avail < -amount {
			fail(c, http.StatusBadRequest, "Invalid adjustment or insufficient balance.")
			return
		}
	}
	var expiresAt string
	if p.ExpiryDate != "" {
		expiresAt = leaveAddDays(p.ExpiryDate, 1)
	} else {
		_, cyExp := leaveCycle(e, pol, p.EffectiveDate)
		expiresAt = cyExp
	}
	id := "ADJ-" + ksuid.New().String()
	var expArg any
	if expiresAt != "" {
		expArg = expiresAt
	}
	_, err = tx.ExecContext(c, `
		INSERT INTO leave_ledger(id, employee_id, policy_code, tx_type, amount, effective_date, expires_at, reason, actor_id, actor_name)
		VALUES($1,$2,$3,'Manual Adjustment',$4,$5,$6,$7,$8,$9)`,
		id, e.EmployeeID, pol.Code, amount, p.EffectiveDate, expArg, p.Reason, u.ID, u.Name)
	if err != nil {
		writeError(c, err)
		return
	}
	_, _ = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'leave.quota_adjusted','leave','leave_ledger',$3,$4)`,
		ksuid.New().String(), u.ID, id, u.Name+" menyesuaikan kuota "+pol.Code+" untuk "+e.FullName+".")
	if err := tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"id": id, "amount": amount})
}

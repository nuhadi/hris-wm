package routes

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/segmentio/ksuid"
	"hris-wm-be/internal/auth"
)

const leaveMaxAttachmentBytes = 2 * 1024 * 1024

type leaveRequestEvent struct {
	ID        string `json:"id"`
	Action    string `json:"action"`
	Reason    string `json:"reason"`
	ActorName string `json:"actorName"`
	CreatedAt string `json:"createdAt"`
}

type leaveRequestDTO struct {
	ID                    string              `json:"id"`
	EmployeeID            string              `json:"employeeId"`
	UserID                string              `json:"userId"`
	EmployeeCode          string              `json:"employeeCode"`
	EmployeeName          string              `json:"employeeName"`
	BranchName            string              `json:"branchName"`
	PolicyCode            string              `json:"policyCode"`
	PolicyName            string              `json:"policyName"`
	Paid                  bool                `json:"paid"`
	StartDate             string              `json:"startDate"`
	EndDate               string              `json:"endDate"`
	WorkDates             []string            `json:"workDates"`
	Days                  float64             `json:"days"`
	IsHalfDay             bool                `json:"isHalfDay"`
	Reason                string              `json:"reason"`
	AttachmentName        string              `json:"attachmentName,omitempty"`
	HasAttachment         bool                `json:"hasAttachment"`
	Status                string              `json:"status"`
	CanReview             bool                `json:"canReview"`
	CanCancel             bool                `json:"canCancel"`
	CreatedAt             string              `json:"createdAt"`
	Events                []leaveRequestEvent `json:"events,omitempty"`
	ManagerEmployeeID     string              `json:"-"`
	AttachmentKey         string              `json:"-"`
	AttachmentContentType string              `json:"-"`
}

type leaveDaysBreakdown struct {
	Dates   []string `json:"dates"`
	Work    []string `json:"work"`
	Off     []string `json:"off"`
	Unknown []string `json:"unknown"`
}

func computeLeaveDays(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, userID, start, end string) (leaveDaysBreakdown, error) {
	dates := leaveDateRange(start, end)
	out := leaveDaysBreakdown{Dates: dates, Work: []string{}, Off: []string{}, Unknown: []string{}}
	if len(dates) == 0 {
		return out, nil
	}
	rows, err := db.QueryContext(ctx, `
		SELECT work_date::text, is_off
		FROM attendance_effective_shifts
		WHERE employee_id=$1 AND work_date >= $2::date AND work_date <= $3::date`, userID, start, end)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	shifts := map[string]bool{}
	for rows.Next() {
		var d string
		var isOff bool
		if err := rows.Scan(&d, &isOff); err != nil {
			return out, err
		}
		shifts[d] = isOff
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	for _, d := range dates {
		isOff, ok := shifts[d]
		if !ok {
			out.Unknown = append(out.Unknown, d)
		} else if isOff {
			out.Off = append(out.Off, d)
		} else {
			out.Work = append(out.Work, d)
		}
	}
	return out, nil
}

func leaveCanReview(u auth.User, a *auth.Service, r leaveRequestDTO) bool {
	if !a.Can(u, "leave.manage.review") || u.ID == r.UserID {
		return false
	}
	hr, admin := attendanceRoles(u)
	if r.Status == "Pending HR" {
		return hr || admin
	}
	if r.Status == "Pending Manager" {
		if admin {
			return true
		}
		if r.ManagerEmployeeID == "" {
			return false
		}
		var mgrUserID string
		err := a.DB.QueryRowContext(context.Background(), `SELECT COALESCE(linked_user_id,'') FROM employee_directory WHERE id=$1 AND deleted_at IS NULL`, r.ManagerEmployeeID).Scan(&mgrUserID)
		return err == nil && mgrUserID != "" && mgrUserID == u.ID
	}
	return false
}

func leaveCanView(u auth.User, a *auth.Service, r leaveRequestDTO) bool {
	if u.ID == r.UserID {
		return true
	}
	if !a.Can(u, "leave.manage.view") {
		return false
	}
	if leaveFullHR(u) {
		return true
	}
	if r.ManagerEmployeeID == "" {
		return false
	}
	var mgrUserID string
	err := a.DB.QueryRowContext(context.Background(), `SELECT COALESCE(linked_user_id,'') FROM employee_directory WHERE id=$1 AND deleted_at IS NULL`, r.ManagerEmployeeID).Scan(&mgrUserID)
	return err == nil && mgrUserID != "" && mgrUserID == u.ID
}

func leavePreviewRequest(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	var p struct {
		PolicyCode string `json:"policyCode"`
		StartDate  string `json:"startDate"`
		EndDate    string `json:"endDate"`
		IsHalfDay  bool   `json:"isHalfDay"`
	}
	if !bind(c, &p) {
		return
	}
	e, err := loadLeaveEmployeeByUserID(c, a.DB, u.ID)
	if err != nil {
		fail(c, http.StatusNotFound, "Profil karyawan tidak ditemukan.")
		return
	}
	pol, err := loadLeavePolicyByCode(c, a.DB, strings.ToUpper(strings.TrimSpace(p.PolicyCode)))
	if err != nil {
		fail(c, http.StatusBadRequest, "Leave policy tidak ditemukan.")
		return
	}
	days, err := computeLeaveDays(c, a.DB, u.ID, p.StartDate, p.EndDate)
	if err != nil {
		writeError(c, err)
		return
	}
	requested := float64(len(days.Work))
	if p.IsHalfDay {
		requested = 0.5
	}
	var available float64
	if pol.Unit == "quota" {
		_, _, _, available, _, _ = getLeaveBalanceForPolicy(c, a.DB, e.EmployeeID, pol.Code, attendanceToday(), "")
	}
	ok(c, gin.H{
		"workingDays":   len(days.Work),
		"offDays":       len(days.Off),
		"unknownDays":   len(days.Unknown),
		"requestedDays": requested,
		"unit":          pol.Unit,
		"available":     available,
	})
}

func parseLeaveAttachment(c *gin.Context, a *auth.Service, required bool) (name, key, contentType string, errMsg string, status int) {
	file, header, err := c.Request.FormFile("attachment")
	if err != nil {
		if required {
			return "", "", "", "Supporting document is required.", http.StatusBadRequest
		}
		return "", "", "", "", 0
	}
	defer file.Close()
	if header.Size > leaveMaxAttachmentBytes {
		return "", "", "", "Only PDF/JPG/PNG up to 2 MB.", http.StatusBadRequest
	}
	ext := strings.ToLower(filepath.Ext(header.Filename))
	switch ext {
	case ".pdf":
		contentType = "application/pdf"
	case ".jpg", ".jpeg":
		contentType = "image/jpeg"
	case ".png":
		contentType = "image/png"
	default:
		return "", "", "", "Only PDF/JPG/PNG up to 2 MB.", http.StatusBadRequest
	}
	name = filepath.Base(header.Filename)
	if a.Storage == nil {
		return name, "", contentType, "", 0
	}
	objName := fmt.Sprintf("leave/%s%s", ksuid.New().String(), ext)
	storedKey, putErr := a.Storage.Put(c.Request.Context(), objName, contentType, header.Size, file)
	if putErr != nil {
		return "", "", "", "Gagal mengunggah dokumen pendukung.", http.StatusInternalServerError
	}
	return name, storedKey, contentType, "", 0
}

func leaveCreateRequest(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	var policyCode, startDate, endDate, reason string
	var isHalfDay bool
	var attName, attKey, attCT string
	ct := c.GetHeader("Content-Type")
	isMultipart := strings.HasPrefix(ct, "multipart/form-data")
	if isMultipart {
		policyCode = strings.ToUpper(strings.TrimSpace(c.PostForm("policyCode")))
		startDate = strings.TrimSpace(c.PostForm("startDate"))
		endDate = strings.TrimSpace(c.PostForm("endDate"))
		reason = strings.TrimSpace(c.PostForm("reason"))
		isHalfDay = c.PostForm("isHalfDay") == "true" || c.PostForm("duration") == "Half Day"
	} else {
		var p struct {
			PolicyCode string `json:"policyCode"`
			StartDate  string `json:"startDate"`
			EndDate    string `json:"endDate"`
			IsHalfDay  bool   `json:"isHalfDay"`
			Reason     string `json:"reason"`
		}
		if !bind(c, &p) {
			return
		}
		policyCode = strings.ToUpper(strings.TrimSpace(p.PolicyCode))
		startDate = strings.TrimSpace(p.StartDate)
		endDate = strings.TrimSpace(p.EndDate)
		isHalfDay = p.IsHalfDay
		reason = strings.TrimSpace(p.Reason)
	}

	e, err := loadLeaveEmployeeByUserID(c, a.DB, u.ID)
	if err == sql.ErrNoRows {
		fail(c, http.StatusNotFound, "Profil karyawan tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	pol, err := loadLeavePolicyByCode(c, a.DB, policyCode)
	if err == sql.ErrNoRows || !pol.Active {
		fail(c, http.StatusBadRequest, "Check leave eligibility, dates and reason.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	today := attendanceToday()
	dates := leaveDateRange(startDate, endDate)
	if reason == "" || startDate < today || len(dates) == 0 || len(dates) >= 367 || !leaveEligible(e, pol, startDate) || !leaveEligible(e, pol, endDate) {
		fail(c, http.StatusBadRequest, "Check leave eligibility, dates and reason.")
		return
	}
	breakdown, err := computeLeaveDays(c, a.DB, u.ID, startDate, endDate)
	if err != nil {
		writeError(c, err)
		return
	}
	if len(breakdown.Unknown) > 0 {
		fail(c, http.StatusBadRequest, fmt.Sprintf("Published shifts are missing for %d day(s). Ask HR to publish the schedule.", len(breakdown.Unknown)))
		return
	}
	if len(breakdown.Work) == 0 || (isHalfDay && (startDate != endDate || len(breakdown.Work) != 1)) {
		fail(c, http.StatusBadRequest, "Choose a scheduled workday; half day must be one day.")
		return
	}

	if isMultipart {
		var msg string
		var code int
		attName, attKey, attCT, msg, code = parseLeaveAttachment(c, a, pol.AttachmentRequired)
		if msg != "" {
			fail(c, code, msg)
			return
		}
	} else if pol.AttachmentRequired {
		fail(c, http.StatusBadRequest, "Supporting document is required.")
		return
	}

	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()

	var lockID string
	if err := tx.QueryRowContext(c, `SELECT id FROM employee_directory WHERE id=$1 FOR UPDATE`, e.EmployeeID).Scan(&lockID); err != nil {
		writeError(c, err)
		return
	}
	var overlaps bool
	if err := tx.QueryRowContext(c, `
		SELECT EXISTS(
			SELECT 1 FROM leave_requests
			WHERE employee_id=$1 AND status NOT IN ('Rejected','Cancelled') AND start_date <= $3::date AND end_date >= $2::date
		)`, e.EmployeeID, startDate, endDate).Scan(&overlaps); err != nil {
		writeError(c, err)
		return
	}
	if overlaps {
		fail(c, http.StatusConflict, "Overlaps an existing leave request.")
		return
	}

	days := float64(len(breakdown.Work))
	if isHalfDay {
		days = 0.5
	}
	cyStart, cyExpiry := leaveCycle(e, pol, startDate)
	if pol.Unit == "quota" {
		if cyExpiry != "" && endDate >= cyExpiry {
			fail(c, http.StatusBadRequest, "Insufficient credited balance or crosses renewal; split by cycle.")
			return
		}
		_, _, _, avail, _, err := getLeaveBalanceForPolicy(c, tx, e.EmployeeID, pol.Code, startDate, "")
		if err != nil {
			writeError(c, err)
			return
		}
		if avail < days {
			fail(c, http.StatusBadRequest, "Insufficient credited balance or crosses renewal; split by cycle.")
			return
		}
	}

	initialStatus := "Pending HR"
	if e.ManagerID != "" && e.ManagerID != e.EmployeeID && e.ManagerUserID != "" {
		var mgrActive bool
		_ = tx.QueryRowContext(c, `SELECT employment_status='Active' AND deleted_at IS NULL AND (resignation_date IS NULL OR resignation_date > $2::date) FROM employee_directory WHERE id=$1`, e.ManagerID, today).Scan(&mgrActive)
		if mgrActive {
			initialStatus = "Pending Manager"
		}
	}
	workJSON, _ := json.Marshal(breakdown.Work)
	id := "LV-" + ksuid.New().String()
	var bsArg, beArg any
	if cyStart != "" {
		bsArg = cyStart
	}
	if cyExpiry != "" {
		beArg = cyExpiry
	}
	_, err = tx.ExecContext(c, `
		INSERT INTO leave_requests(
			id, employee_id, user_id, policy_code, policy_name, paid, start_date, end_date, work_dates,
			days, is_half_day, reason, attachment_name, attachment_key, attachment_content_type,
			balance_start, balance_expiry, status
		) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)`,
		id, e.EmployeeID, u.ID, pol.Code, pol.Name, pol.Paid, startDate, endDate, workJSON,
		days, isHalfDay, reason, attName, attKey, attCT, bsArg, beArg, initialStatus)
	if err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO leave_request_events(id, request_id, action, reason, actor_id, actor_name) VALUES($1,$2,'Submitted','',$3,$4)`,
		ksuid.New().String(), id, u.ID, u.Name)
	if err != nil {
		writeError(c, err)
		return
	}
	if initialStatus == "Pending Manager" && e.ManagerUserID != "" {
		_, _ = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) VALUES(md5($1||$2),$2,'leave_review','Pengajuan cuti menunggu review',$3,'/leave') ON CONFLICT DO NOTHING`,
			id, e.ManagerUserID, u.Name+" mengajukan "+pol.Name+" ("+startDate+" s.d. "+endDate+").")
	} else {
		_, _ = tx.ExecContext(c, `
			INSERT INTO notifications(id,user_id,notification_type,title,body,target_path)
			SELECT md5($1||usr.id), usr.id, 'leave_review', 'Pengajuan cuti menunggu review HR', $2, '/leave'
			FROM users usr
			JOIN user_roles ur ON ur.user_id=usr.id
			JOIN role_permissions rp ON rp.role_id=ur.role_id
			JOIN permissions perm ON perm.id=rp.permission_id
			WHERE usr.status='Active' AND usr.id<>$3 AND perm.permission_key='leave.manage.configure'
			GROUP BY usr.id ON CONFLICT DO NOTHING`,
			id, u.Name+" mengajukan "+pol.Name+" ("+startDate+" s.d. "+endDate+").", u.ID)
	}
	_, _ = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'leave.requested','leave','leave_request',$3,$4)`,
		ksuid.New().String(), u.ID, id, u.Name+" mengajukan "+pol.Name+" "+startDate+" s.d. "+endDate+".")
	if err := tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	broadcastNotification()
	ok(c, gin.H{"id": id, "status": initialStatus})
}

func scanLeaveRequest(rows interface{ Scan(...any) error }) (leaveRequestDTO, error) {
	var r leaveRequestDTO
	var workRaw []byte
	var created time.Time
	err := rows.Scan(
		&r.ID, &r.EmployeeID, &r.UserID, &r.EmployeeCode, &r.EmployeeName, &r.BranchName,
		&r.PolicyCode, &r.PolicyName, &r.Paid, &r.StartDate, &r.EndDate, &workRaw,
		&r.Days, &r.IsHalfDay, &r.Reason, &r.AttachmentName, &r.AttachmentKey, &r.AttachmentContentType,
		&r.Status, &created, &r.ManagerEmployeeID,
	)
	if err != nil {
		return r, err
	}
	_ = json.Unmarshal(workRaw, &r.WorkDates)
	r.HasAttachment = r.AttachmentName != ""
	r.CreatedAt = created.Format(time.RFC3339)
	return r, nil
}

const leaveRequestSelectSQL = `
	SELECT r.id, r.employee_id, r.user_id, COALESCE(d.employee_code,''), d.full_name, COALESCE(b.name,''),
		r.policy_code, r.policy_name, r.paid, r.start_date::text, r.end_date::text, r.work_dates,
		r.days, r.is_half_day, r.reason, r.attachment_name, r.attachment_key, r.attachment_content_type,
		r.status, r.created_at, COALESCE(d.manager_id,'')
	FROM leave_requests r
	JOIN employee_directory d ON d.id=r.employee_id
	LEFT JOIN branches b ON b.id=d.branch_id`

func leaveListMyRequests(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	rows, err := a.DB.QueryContext(c, leaveRequestSelectSQL+` WHERE r.user_id=$1 ORDER BY r.created_at DESC`, u.ID)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []leaveRequestDTO{}
	for rows.Next() {
		r, err := scanLeaveRequest(rows)
		if err != nil {
			writeError(c, err)
			return
		}
		r.CanCancel = r.UserID == u.ID && strings.HasPrefix(r.Status, "Pending") && a.Can(u, "leave.self.submit")
		r.CanReview = false
		items = append(items, r)
	}
	ok(c, gin.H{"items": items})
}

func leaveListManagedRequests(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	var rows *sql.Rows
	var err error
	if leaveFullHR(u) {
		rows, err = a.DB.QueryContext(c, leaveRequestSelectSQL+` ORDER BY r.created_at DESC LIMIT 500`)
	} else {
		rows, err = a.DB.QueryContext(c, leaveRequestSelectSQL+`
			WHERE d.manager_id = (SELECT id FROM employee_directory WHERE linked_user_id=$1 AND deleted_at IS NULL)
			ORDER BY r.created_at DESC LIMIT 500`, u.ID)
	}
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []leaveRequestDTO{}
	for rows.Next() {
		r, err := scanLeaveRequest(rows)
		if err != nil {
			writeError(c, err)
			return
		}
		r.CanReview = leaveCanReview(u, a, r)
		r.CanCancel = r.UserID == u.ID && strings.HasPrefix(r.Status, "Pending") && a.Can(u, "leave.self.submit")
		items = append(items, r)
	}
	ok(c, gin.H{"items": items})
}

func leaveGetRequest(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	r, err := scanLeaveRequest(a.DB.QueryRowContext(c, leaveRequestSelectSQL+` WHERE r.id=$1`, id))
	if err == sql.ErrNoRows {
		fail(c, http.StatusNotFound, "Pengajuan cuti tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if !leaveCanView(u, a, r) {
		fail(c, http.StatusForbidden, "Akses tidak diizinkan.")
		return
	}
	evRows, err := a.DB.QueryContext(c, `SELECT id, action, reason, actor_name, created_at FROM leave_request_events WHERE request_id=$1 ORDER BY created_at ASC`, id)
	if err != nil {
		writeError(c, err)
		return
	}
	defer evRows.Close()
	r.Events = []leaveRequestEvent{}
	for evRows.Next() {
		var ev leaveRequestEvent
		var t time.Time
		if err := evRows.Scan(&ev.ID, &ev.Action, &ev.Reason, &ev.ActorName, &t); err != nil {
			writeError(c, err)
			return
		}
		ev.CreatedAt = t.Format(time.RFC3339)
		r.Events = append(r.Events, ev)
	}
	r.CanReview = leaveCanReview(u, a, r)
	r.CanCancel = r.UserID == u.ID && strings.HasPrefix(r.Status, "Pending") && a.Can(u, "leave.self.submit")
	ok(c, r)
}

func leaveDownloadAttachment(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	r, err := scanLeaveRequest(a.DB.QueryRowContext(c, leaveRequestSelectSQL+` WHERE r.id=$1`, id))
	if err == sql.ErrNoRows {
		fail(c, http.StatusNotFound, "Pengajuan cuti tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if !leaveCanView(u, a, r) {
		fail(c, http.StatusForbidden, "Akses tidak diizinkan.")
		return
	}
	if r.AttachmentKey == "" || a.Storage == nil {
		fail(c, http.StatusNotFound, "Lampiran tidak tersedia.")
		return
	}
	obj, err := a.Storage.Open(c.Request.Context(), r.AttachmentKey)
	if err != nil {
		fail(c, http.StatusNotFound, "Lampiran tidak ditemukan.")
		return
	}
	defer obj.Close()
	ct := r.AttachmentContentType
	if ct == "" {
		ct = "application/octet-stream"
	}
	c.Header("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, r.AttachmentName))
	c.Header("Content-Type", ct)
	_, _ = io.Copy(c.Writer, obj)
}

func leaveCancelRequest(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	var p struct {
		Reason string `json:"reason"`
	}
	if !bind(c, &p) {
		return
	}
	p.Reason = strings.TrimSpace(p.Reason)
	if p.Reason == "" {
		fail(c, http.StatusBadRequest, "Alasan pembatalan wajib diisi.")
		return
	}
	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()
	r, err := scanLeaveRequest(tx.QueryRowContext(c, leaveRequestSelectSQL+` WHERE r.id=$1 FOR UPDATE OF r`, id))
	if err == sql.ErrNoRows {
		fail(c, http.StatusNotFound, "Pengajuan cuti tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if r.UserID != u.ID || !strings.HasPrefix(r.Status, "Pending") {
		fail(c, http.StatusForbidden, "Invalid cancellation.")
		return
	}
	_, err = tx.ExecContext(c, `UPDATE leave_requests SET status='Cancelled', updated_at=now() WHERE id=$1`, id)
	if err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO leave_request_events(id, request_id, action, reason, actor_id, actor_name) VALUES($1,$2,'Cancelled',$3,$4,$5)`,
		ksuid.New().String(), id, p.Reason, u.ID, u.Name)
	if err != nil {
		writeError(c, err)
		return
	}
	_, _ = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'leave.cancelled','leave','leave_request',$3,$4)`,
		ksuid.New().String(), u.ID, id, u.Name+" membatalkan pengajuan cuti "+id+".")
	if err := tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"id": id, "status": "Cancelled"})
}

func leaveReviewRequest(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	var p struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if !bind(c, &p) {
		return
	}
	p.Reason = strings.TrimSpace(p.Reason)
	if (p.Decision != "Approved" && p.Decision != "Rejected") || p.Reason == "" {
		fail(c, http.StatusBadRequest, "Decision and review notes are required.")
		return
	}

	tx, err := a.DB.BeginTx(c, nil)
	if err != nil {
		writeError(c, err)
		return
	}
	defer tx.Rollback()

	r, err := scanLeaveRequest(tx.QueryRowContext(c, leaveRequestSelectSQL+` WHERE r.id=$1 FOR UPDATE OF r`, id))
	if err == sql.ErrNoRows {
		fail(c, http.StatusNotFound, "Pengajuan cuti tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if !leaveCanReview(u, a, r) {
		fail(c, http.StatusForbidden, "Access denied or already decided.")
		return
	}

	var nextStatus, action string
	if p.Decision == "Rejected" {
		nextStatus = "Rejected"
		action = "Rejected"
	} else if r.Status == "Pending Manager" {
		nextStatus = "Pending HR"
		action = "Manager approved"
	} else {
		// HR final approval: lock employee row and re-validate eligibility, shift roster, and balance.
		var lockID string
		if err := tx.QueryRowContext(c, `SELECT id FROM employee_directory WHERE id=$1 FOR UPDATE`, r.EmployeeID).Scan(&lockID); err != nil {
			writeError(c, err)
			return
		}
		e, err := loadLeaveEmployeeByID(c, tx, r.EmployeeID)
		if err != nil {
			writeError(c, err)
			return
		}
		pol, err := loadLeavePolicyByCode(c, tx, r.PolicyCode)
		if err != nil {
			writeError(c, err)
			return
		}
		breakdown, err := computeLeaveDays(c, tx, r.UserID, r.StartDate, r.EndDate)
		if err != nil {
			writeError(c, err)
			return
		}
		if !leaveEligible(e, pol, r.StartDate) || len(breakdown.Unknown) > 0 || strings.Join(breakdown.Work, "|") != strings.Join(r.WorkDates, "|") {
			fail(c, http.StatusConflict, "Published roster / eligibility changed; reject and re-request.")
			return
		}
		if pol.Unit == "quota" {
			_, _, _, avail, _, err := getLeaveBalanceForPolicy(c, tx, r.EmployeeID, r.PolicyCode, r.StartDate, r.ID)
			if err != nil {
				writeError(c, err)
				return
			}
			if avail < r.Days {
				fail(c, http.StatusConflict, "Balance changed; insufficient available quota.")
				return
			}
			cyStart, cyExpiry := leaveCycle(e, pol, r.StartDate)
			today := attendanceToday()
			effDate := today
			if cyStart != "" && cyStart > effDate {
				effDate = cyStart
			}
			var expArg any
			if cyExpiry != "" {
				expArg = cyExpiry
			}
			_, err = tx.ExecContext(c, `
				INSERT INTO leave_ledger(id, employee_id, policy_code, tx_type, amount, effective_date, effective_leave_date, expires_at, reason, actor_id, actor_name)
				VALUES($1,$2,$3,'Leave Used',$4,$5,$6,$7,$8,$9,$10)`,
				"USE-"+ksuid.New().String(), r.EmployeeID, r.PolicyCode, -r.Days, effDate, r.StartDate, expArg, r.ID, u.ID, u.Name)
			if err != nil {
				writeError(c, err)
				return
			}
		}
		nextStatus = "Approved"
		action = "HR approved"
	}

	_, err = tx.ExecContext(c, `UPDATE leave_requests SET status=$2, updated_at=now() WHERE id=$1`, id, nextStatus)
	if err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO leave_request_events(id, request_id, action, reason, actor_id, actor_name) VALUES($1,$2,$3,$4,$5,$6)`,
		ksuid.New().String(), id, action, p.Reason, u.ID, u.Name)
	if err != nil {
		writeError(c, err)
		return
	}
	if nextStatus == "Pending HR" {
		_, _ = tx.ExecContext(c, `
			INSERT INTO notifications(id,user_id,notification_type,title,body,target_path)
			SELECT md5($1||usr.id), usr.id, 'leave_review', 'Pengajuan cuti menunggu review HR', $2, '/leave'
			FROM users usr
			JOIN user_roles ur ON ur.user_id=usr.id
			JOIN role_permissions rp ON rp.role_id=ur.role_id
			JOIN permissions perm ON perm.id=rp.permission_id
			WHERE usr.status='Active' AND usr.id<>$3 AND perm.permission_key='leave.manage.configure'
			GROUP BY usr.id ON CONFLICT DO NOTHING`,
			id+"-hr", r.EmployeeName+" · "+r.PolicyName+" telah disetujui manager.", r.UserID)
	} else {
		_, _ = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) VALUES(md5($1||$2||$3),$2,'leave_decision',$4,$5,'/leave') ON CONFLICT DO NOTHING`,
			id, r.UserID, nextStatus, "Cuti · "+nextStatus, p.Reason)
	}
	_, _ = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'leave.reviewed','leave','leave_request',$3,$4)`,
		ksuid.New().String(), u.ID, id, u.Name+" "+action+" "+id+".")
	if err := tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	broadcastNotification()
	ok(c, gin.H{"id": id, "status": nextStatus})
}

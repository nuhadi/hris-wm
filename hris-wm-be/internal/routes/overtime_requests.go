package routes

import (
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

type otRequestEvent struct {
	ID        string `json:"id"`
	Action    string `json:"action"`
	Reason    string `json:"reason"`
	ActorName string `json:"actorName"`
	CreatedAt string `json:"createdAt"`
}

type otRequestDTO struct {
	ID                    string           `json:"id"`
	EmployeeID            string           `json:"employeeId"`
	UserID                string           `json:"userId"`
	EmployeeCode          string           `json:"employeeCode"`
	EmployeeName          string           `json:"employeeName"`
	BranchName            string           `json:"branchName"`
	WorkDate              string           `json:"workDate"`
	StartTime             string           `json:"startTime"`
	EndTime               string           `json:"endTime"`
	Ranges                [][2]string      `json:"ranges"`
	TimelineRanges        [][2]int         `json:"timelineRanges"`
	ByDate                []otDateSubtotal `json:"byDate"`
	ShiftSnapshot         otShiftSnapshot  `json:"shiftSnapshot"`
	BreakdownBefore       int              `json:"breakdownBefore"`
	BreakdownAfter        int              `json:"breakdownAfter"`
	BreakdownOther        int              `json:"breakdownOther"`
	BreakdownExcluded     int              `json:"breakdownExcluded"`
	Minutes               int              `json:"minutes"`
	ApprovedMinutes       *int             `json:"approvedMinutes,omitempty"`
	RequestedCompensation string           `json:"requestedCompensation"`
	Disposition           string           `json:"disposition"`
	RateSnapshot          *otRateSnapshot  `json:"rateSnapshot,omitempty"`
	PayableAmount         *int64           `json:"payableAmount,omitempty"`
	Reason                string           `json:"reason"`
	AttachmentName        string           `json:"attachmentName,omitempty"`
	HasAttachment         bool             `json:"hasAttachment"`
	Status                string           `json:"status"`
	CanReview             bool             `json:"canReview"`
	CanCancel             bool             `json:"canCancel"`
	CreatedAt             string           `json:"createdAt"`
	Events                []otRequestEvent `json:"events,omitempty"`
	AttachmentKey         string           `json:"-"`
	AttachmentContentType string           `json:"-"`
}

func otPreviewRequest(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	var p struct {
		Date   string         `json:"date"`
		Ranges []otRangeInput `json:"ranges"`
	}
	if !bind(c, &p) {
		return
	}
	res := otCalcFromShifts(strings.TrimSpace(p.Date), attendanceToday(), p.Ranges, func(date string, offset int) otShiftDayRef {
		ref := loadOTShiftRefForDate(c, a.DB, u.ID, date)
		ref.Offset = offset
		return ref
	})
	ok(c, res)
}

func parseOTAttachment(c *gin.Context, a *auth.Service) (name, key, contentType, errMsg string, status int) {
	file, header, err := c.Request.FormFile("attachment")
	if err != nil {
		return "", "", "", "Supporting document is required.", http.StatusBadRequest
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
	objName := fmt.Sprintf("overtime/%s%s", ksuid.New().String(), ext)
	storedKey, putErr := a.Storage.Put(c.Request.Context(), objName, contentType, header.Size, file)
	if putErr != nil {
		return "", "", "", "Gagal mengunggah dokumen pendukung.", http.StatusInternalServerError
	}
	return name, storedKey, contentType, "", 0
}

func otCreateRequest(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	ct := c.GetHeader("Content-Type")
	isMultipart := strings.HasPrefix(ct, "multipart/form-data")
	if !isMultipart {
		fail(c, http.StatusBadRequest, "Supporting document is required.")
		return
	}
	workDate := strings.TrimSpace(c.PostForm("date"))
	reason := strings.TrimSpace(c.PostForm("reason"))
	requestedComp := strings.TrimSpace(c.PostForm("requestedCompensation"))
	rangesRaw := c.PostForm("ranges")
	var ranges []otRangeInput
	if err := json.Unmarshal([]byte(rangesRaw), &ranges); err != nil {
		fail(c, http.StatusBadRequest, "Enter start and end time for every range.")
		return
	}
	if requestedComp != "Payable" && requestedComp != "Convertible" {
		fail(c, http.StatusBadRequest, "Select a compensation type.")
		return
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
	if !leaveEffective(e, workDate) || reason == "" {
		fail(c, http.StatusBadRequest, "Check employment eligibility, date and reason.")
		return
	}
	calc := otCalcFromShifts(workDate, attendanceToday(), ranges, func(date string, offset int) otShiftDayRef {
		ref := loadOTShiftRefForDate(c, a.DB, u.ID, date)
		ref.Offset = offset
		return ref
	})
	if calc.Error != "" {
		fail(c, http.StatusBadRequest, calc.Error)
		return
	}
	for _, sub := range calc.ByDate {
		if !leaveEffective(e, sub.Date) {
			fail(c, http.StatusBadRequest, "Check employment eligibility on every affected date.")
			return
		}
	}

	attName, attKey, attCT, msg, status := parseOTAttachment(c, a)
	if msg != "" {
		fail(c, status, msg)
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
	// Check absolute timestamp overlap against all non-rejected/cancelled OT requests.
	existingRows, err := tx.QueryContext(c, `
		SELECT work_date::text, timeline_ranges_json
		FROM overtime_requests
		WHERE employee_id=$1 AND status NOT IN ('Rejected','Cancelled')`, e.EmployeeID)
	if err != nil {
		writeError(c, err)
		return
	}
	newDate, _ := time.Parse("2006-01-02", workDate)
	overlaps := false
	for existingRows.Next() {
		var ed string
		var tRaw []byte
		if err := existingRows.Scan(&ed, &tRaw); err != nil {
			existingRows.Close()
			writeError(c, err)
			return
		}
		var exRanges [][2]int
		_ = json.Unmarshal(tRaw, &exRanges)
		exDate, err := time.Parse("2006-01-02", ed)
		if err != nil {
			continue
		}
		deltaMin := int(exDate.Sub(newDate).Minutes())
		for _, nr := range calc.Raw {
			for _, er := range exRanges {
				if otOverlap(nr, [2]int{er[0] + deltaMin, er[1] + deltaMin}) {
					overlaps = true
					break
				}
			}
			if overlaps {
				break
			}
		}
		if overlaps {
			break
		}
	}
	existingRows.Close()
	if overlaps {
		fail(c, http.StatusConflict, "Overlapping overtime request.")
		return
	}

	toClock := func(rs [][2]int) [][2]string {
		out := make([][2]string, 0, len(rs))
		for _, p := range rs {
			out = append(out, [2]string{otFormatClock(p[0]), otFormatClock(p[1])})
		}
		return out
	}
	clockRanges := toClock(calc.Raw)
	eligClockRanges := toClock(calc.Eligible)
	rateSnap := loadOTRateSnapshot(c, tx, e.EmployeeID, workDate)

	rangesJSON, _ := json.Marshal(clockRanges)
	tlJSON, _ := json.Marshal(calc.Raw)
	eligTLJSON, _ := json.Marshal(calc.Eligible)
	eligJSON, _ := json.Marshal(eligClockRanges)
	byDateJSON, _ := json.Marshal(calc.ByDate)
	shiftJSON, _ := json.Marshal(calc.Shift)
	rateJSON, _ := json.Marshal(rateSnap)

	id := "OT-" + ksuid.New().String()
	_, err = tx.ExecContext(c, `
		INSERT INTO overtime_requests(
			id, employee_id, user_id, work_date, start_time, end_time,
			ranges_json, timeline_ranges_json, eligible_timeline_ranges_json, eligible_ranges_json,
			by_date_json, shift_snapshot_json,
			breakdown_before, breakdown_after, breakdown_other, breakdown_excluded,
			minutes, requested_compensation, rate_snapshot_json, reason,
			attachment_name, attachment_key, attachment_content_type, status
		) VALUES($1,$2,$3,$4::date,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,'Pending HR')`,
		id, e.EmployeeID, u.ID, workDate, clockRanges[0][0], clockRanges[len(clockRanges)-1][1],
		rangesJSON, tlJSON, eligTLJSON, eligJSON,
		byDateJSON, shiftJSON,
		calc.Before, calc.After, calc.Other, calc.Excluded,
		calc.Minutes, requestedComp, rateJSON, reason,
		attName, attKey, attCT)
	if err != nil {
		writeError(c, err)
		return
	}
	evNote := ""
	if calc.Shift.Manual {
		evNote = "Manual shift verification required"
	}
	_, err = tx.ExecContext(c, `INSERT INTO overtime_request_events(id, request_id, action, reason, actor_id, actor_name) VALUES($1,$2,'Submitted',$3,$4,$5)`,
		ksuid.New().String(), id, evNote, u.ID, u.Name)
	if err != nil {
		writeError(c, err)
		return
	}
	_, _ = tx.ExecContext(c, `
		INSERT INTO notifications(id,user_id,notification_type,title,body,target_path)
		SELECT md5($1||usr.id), usr.id, 'overtime_review', 'Pengajuan lembur menunggu review HR', $2, '/overtime'
		FROM users usr
		JOIN user_roles ur ON ur.user_id=usr.id
		JOIN role_permissions rp ON rp.role_id=ur.role_id
		JOIN permissions perm ON perm.id=rp.permission_id
		WHERE usr.status='Active' AND usr.id<>$3 AND perm.permission_key='overtime.manage.review'
		GROUP BY usr.id ON CONFLICT DO NOTHING`,
		id, u.Name+" mengajukan lembur tanggal "+workDate+".", u.ID)
	_, _ = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'overtime.requested','overtime','overtime_request',$3,$4)`,
		ksuid.New().String(), u.ID, id, u.Name+" mengajukan lembur tanggal "+workDate+".")
	if err := tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	broadcastNotification()
	ok(c, gin.H{"id": id, "status": "Pending HR", "minutes": calc.Minutes})
}

func scanOTRequest(rows interface{ Scan(...any) error }) (otRequestDTO, error) {
	var r otRequestDTO
	var rangesRaw, tlRaw, byDateRaw, shiftRaw, rateRaw []byte
	var appMin sql.NullInt64
	var payAmt sql.NullInt64
	var created time.Time
	err := rows.Scan(
		&r.ID, &r.EmployeeID, &r.UserID, &r.EmployeeCode, &r.EmployeeName, &r.BranchName,
		&r.WorkDate, &r.StartTime, &r.EndTime, &rangesRaw, &tlRaw, &byDateRaw, &shiftRaw,
		&r.BreakdownBefore, &r.BreakdownAfter, &r.BreakdownOther, &r.BreakdownExcluded,
		&r.Minutes, &appMin, &r.RequestedCompensation, &r.Disposition, &rateRaw, &payAmt,
		&r.Reason, &r.AttachmentName, &r.AttachmentKey, &r.AttachmentContentType, &r.Status, &created,
	)
	if err != nil {
		return r, err
	}
	_ = json.Unmarshal(rangesRaw, &r.Ranges)
	_ = json.Unmarshal(tlRaw, &r.TimelineRanges)
	_ = json.Unmarshal(byDateRaw, &r.ByDate)
	_ = json.Unmarshal(shiftRaw, &r.ShiftSnapshot)
	var rs otRateSnapshot
	if len(rateRaw) > 0 && json.Unmarshal(rateRaw, &rs) == nil && rs.Rate > 0 {
		r.RateSnapshot = &rs
	}
	if appMin.Valid {
		v := int(appMin.Int64)
		r.ApprovedMinutes = &v
	}
	if payAmt.Valid {
		v := payAmt.Int64
		r.PayableAmount = &v
	}
	r.HasAttachment = r.AttachmentName != ""
	r.CreatedAt = created.Format(time.RFC3339)
	return r, nil
}

const otRequestSelectSQL = `
	SELECT r.id, r.employee_id, r.user_id, COALESCE(d.employee_code,''), d.full_name, COALESCE(b.name,''),
		r.work_date::text, r.start_time, r.end_time, r.ranges_json, r.timeline_ranges_json, r.by_date_json, r.shift_snapshot_json,
		r.breakdown_before, r.breakdown_after, r.breakdown_other, r.breakdown_excluded,
		r.minutes, r.approved_minutes, r.requested_compensation, r.disposition, r.rate_snapshot_json, r.payable_amount,
		r.reason, r.attachment_name, r.attachment_key, r.attachment_content_type, r.status, r.created_at
	FROM overtime_requests r
	JOIN employee_directory d ON d.id=r.employee_id
	LEFT JOIN branches b ON b.id=d.branch_id`

func otCanReview(u auth.User, a *auth.Service, r otRequestDTO) bool {
	return leaveFullHR(u) && a.Can(u, "overtime.manage.review") && u.ID != r.UserID && r.Status == "Pending HR"
}

func otListMyRequests(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	rows, err := a.DB.QueryContext(c, otRequestSelectSQL+` WHERE r.user_id=$1 ORDER BY r.created_at DESC`, u.ID)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []otRequestDTO{}
	for rows.Next() {
		r, err := scanOTRequest(rows)
		if err != nil {
			writeError(c, err)
			return
		}
		r.CanCancel = r.UserID == u.ID && r.Status == "Pending HR" && a.Can(u, "overtime.self.submit")
		r.CanReview = false
		if r.Status != "Approved" || r.Disposition != "Payable" {
			r.RateSnapshot = nil
			r.PayableAmount = nil
		}
		items = append(items, r)
	}
	ok(c, gin.H{"items": items})
}

func otListManagedRequests(c *gin.Context, a *auth.Service) {
	u, _ := current(c)
	rows, err := a.DB.QueryContext(c, otRequestSelectSQL+` ORDER BY r.created_at DESC LIMIT 500`)
	if err != nil {
		writeError(c, err)
		return
	}
	defer rows.Close()
	items := []otRequestDTO{}
	for rows.Next() {
		r, err := scanOTRequest(rows)
		if err != nil {
			writeError(c, err)
			return
		}
		r.CanReview = otCanReview(u, a, r)
		r.CanCancel = r.UserID == u.ID && r.Status == "Pending HR" && a.Can(u, "overtime.self.submit")
		items = append(items, r)
	}
	ok(c, gin.H{"items": items})
}

func otGetRequest(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	r, err := scanOTRequest(a.DB.QueryRowContext(c, otRequestSelectSQL+` WHERE r.id=$1`, id))
	if err == sql.ErrNoRows {
		fail(c, http.StatusNotFound, "Pengajuan lembur tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	isHR := leaveFullHR(u) && a.Can(u, "overtime.manage.view")
	if u.ID != r.UserID && !isHR {
		fail(c, http.StatusForbidden, "Akses tidak diizinkan.")
		return
	}
	if !isHR && (r.Status != "Approved" || r.Disposition != "Payable") {
		r.RateSnapshot = nil
		r.PayableAmount = nil
	}
	evRows, err := a.DB.QueryContext(c, `SELECT id, action, reason, actor_name, created_at FROM overtime_request_events WHERE request_id=$1 ORDER BY created_at ASC`, id)
	if err != nil {
		writeError(c, err)
		return
	}
	defer evRows.Close()
	r.Events = []otRequestEvent{}
	for evRows.Next() {
		var ev otRequestEvent
		var t time.Time
		if err := evRows.Scan(&ev.ID, &ev.Action, &ev.Reason, &ev.ActorName, &t); err != nil {
			writeError(c, err)
			return
		}
		ev.CreatedAt = t.Format(time.RFC3339)
		r.Events = append(r.Events, ev)
	}
	r.CanReview = otCanReview(u, a, r)
	r.CanCancel = r.UserID == u.ID && r.Status == "Pending HR" && a.Can(u, "overtime.self.submit")
	ok(c, r)
}

func otDownloadAttachment(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	r, err := scanOTRequest(a.DB.QueryRowContext(c, otRequestSelectSQL+` WHERE r.id=$1`, id))
	if err == sql.ErrNoRows {
		fail(c, http.StatusNotFound, "Pengajuan lembur tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	isHR := leaveFullHR(u) && a.Can(u, "overtime.manage.view")
	if u.ID != r.UserID && !isHR {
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

func otCancelRequest(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	var p struct {
		Reason string `json:"reason"`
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
	r, err := scanOTRequest(tx.QueryRowContext(c, otRequestSelectSQL+` WHERE r.id=$1 FOR UPDATE OF r`, id))
	if err == sql.ErrNoRows {
		fail(c, http.StatusNotFound, "Pengajuan lembur tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if r.UserID != u.ID || r.Status != "Pending HR" {
		fail(c, http.StatusForbidden, "Invalid cancellation.")
		return
	}
	_, err = tx.ExecContext(c, `UPDATE overtime_requests SET status='Cancelled', updated_at=now() WHERE id=$1`, id)
	if err != nil {
		writeError(c, err)
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO overtime_request_events(id, request_id, action, reason, actor_id, actor_name) VALUES($1,$2,'Cancelled',$3,$4,$5)`,
		ksuid.New().String(), id, p.Reason, u.ID, u.Name)
	if err != nil {
		writeError(c, err)
		return
	}
	_, _ = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'overtime.cancelled','overtime','overtime_request',$3,$4)`,
		ksuid.New().String(), u.ID, id, u.Name+" membatalkan pengajuan lembur "+id+".")
	if err := tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	ok(c, gin.H{"id": id, "status": "Cancelled"})
}

func otReviewRequest(c *gin.Context, a *auth.Service, id string) {
	u, _ := current(c)
	var p struct {
		Decision        string `json:"decision"`
		ApprovedMinutes int    `json:"approvedMinutes"`
		Reason          string `json:"reason"`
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
	r, err := scanOTRequest(tx.QueryRowContext(c, otRequestSelectSQL+` WHERE r.id=$1 FOR UPDATE OF r`, id))
	if err == sql.ErrNoRows {
		fail(c, http.StatusNotFound, "Pengajuan lembur tidak ditemukan.")
		return
	}
	if err != nil {
		writeError(c, err)
		return
	}
	if !otCanReview(u, a, r) {
		fail(c, http.StatusForbidden, "Access denied or already decided.")
		return
	}
	nextStatus := "Rejected"
	action := "Rejected"
	if p.Decision == "Approved" {
		if p.ApprovedMinutes < 1 || p.ApprovedMinutes > r.Minutes {
			fail(c, http.StatusBadRequest, "Invalid approved duration or compensation policy.")
			return
		}
		dis := r.RequestedCompensation
		if dis == "Convertible" {
			convPol, err := loadOTConversionPolicy(c, tx)
			if err != nil {
				writeError(c, err)
				return
			}
			if !convPol.Enabled {
				fail(c, http.StatusBadRequest, "Leave conversion is disabled pending HR/Legal policy validation. Reject with reason or enable approved policy first.")
				return
			}
		}
		snap := otRateSnapshot{}
		if r.RateSnapshot != nil {
			snap = *r.RateSnapshot
		} else {
			snap = loadOTRateSnapshot(c, tx, r.EmployeeID, r.WorkDate)
		}
		var payable int64
		if dis == "Payable" {
			payable = otPayAmount(p.ApprovedMinutes, snap.Rate)
		}
		snapJSON, _ := json.Marshal(snap)
		_, err = tx.ExecContext(c, `
			UPDATE overtime_requests
			SET status='Approved', approved_minutes=$2, disposition=$3, rate_snapshot_json=$4, payable_amount=$5, updated_at=now()
			WHERE id=$1`, id, p.ApprovedMinutes, dis, snapJSON, payable)
		if err != nil {
			writeError(c, err)
			return
		}
		nextStatus = "Approved"
		action = "HR approved"
	} else {
		_, err = tx.ExecContext(c, `UPDATE overtime_requests SET status='Rejected', updated_at=now() WHERE id=$1`, id)
		if err != nil {
			writeError(c, err)
			return
		}
	}
	_, err = tx.ExecContext(c, `INSERT INTO overtime_request_events(id, request_id, action, reason, actor_id, actor_name) VALUES($1,$2,$3,$4,$5,$6)`,
		ksuid.New().String(), id, action, p.Reason, u.ID, u.Name)
	if err != nil {
		writeError(c, err)
		return
	}
	_, _ = tx.ExecContext(c, `INSERT INTO notifications(id,user_id,notification_type,title,body,target_path) VALUES(md5($1||$2||$3),$2,'overtime_decision',$4,$5,'/overtime') ON CONFLICT DO NOTHING`,
		id, r.UserID, nextStatus, "Overtime · "+nextStatus, p.Reason)
	_, _ = tx.ExecContext(c, `INSERT INTO audit_events(id,actor_id,action,module,target_type,target_id,summary) VALUES($1,$2,'overtime.reviewed','overtime','overtime_request',$3,$4)`,
		ksuid.New().String(), u.ID, id, u.Name+" "+action+" "+id+".")
	if err := tx.Commit(); err != nil {
		writeError(c, err)
		return
	}
	broadcastNotification()
	ok(c, gin.H{"id": id, "status": nextStatus})
}

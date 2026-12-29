package routes

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"math"
	"net"
	"strings"

	"github.com/lib/pq"
)

type branchSettings struct {
	Latitude         *float64  `json:"latitude"`
	Longitude        *float64  `json:"longitude"`
	RadiusM          *int      `json:"radiusM"`
	RequireWifi      *bool     `json:"requireWifi"`
	AllowedIPs       *[]string `json:"allowedIps"`
	RequireDynamicQR *bool     `json:"requireDynamicQr"`
	RequireSelfie    *bool     `json:"requireSelfie"`
	ScheduleType     *string   `json:"scheduleType"`
	FixedStart       *string   `json:"fixedStart"`
	FixedEnd         *string   `json:"fixedEnd"`
	FixedDays        *[]int    `json:"fixedDays"`
	Description      *string   `json:"description"`
}

func normalizeAllowedIPs(raw []string) ([]string, string) {
	seen := map[string]bool{}
	out := []string{}
	for _, entry := range raw {
		val := strings.TrimSpace(entry)
		if val == "" {
			continue
		}
		var canonical string
		if _, network, err := net.ParseCIDR(val); err == nil {
			canonical = network.String()
		} else if ip := net.ParseIP(val); ip != nil {
			if v4 := ip.To4(); v4 != nil {
				canonical = v4.String() + "/32"
			} else {
				canonical = ip.String() + "/128"
			}
		} else {
			return nil, "IP atau CIDR Wi-Fi tidak valid: " + val
		}
		if !seen[canonical] {
			seen[canonical] = true
			out = append(out, canonical)
		}
	}
	return out, ""
}

func isClientIPAllowed(clientIP string, allowed []string) bool {
	ip := net.ParseIP(strings.TrimSpace(clientIP))
	if ip == nil {
		return false
	}
	for _, entry := range allowed {
		if _, network, err := net.ParseCIDR(strings.TrimSpace(entry)); err == nil && network.Contains(ip) {
			return true
		}
		if allowedIP := net.ParseIP(strings.TrimSpace(entry)); allowedIP != nil && allowedIP.Equal(ip) {
			return true
		}
	}
	return false
}

func validateBranchSettings(p branchSettings, creating bool) string {
	locationCount := 0
	if p.Latitude != nil {
		locationCount++
	}
	if p.Longitude != nil {
		locationCount++
	}
	if p.RadiusM != nil {
		locationCount++
	}
	if creating && locationCount != 3 || !creating && locationCount != 0 && locationCount != 3 {
		return "Latitude, longitude, dan radius wajib diisi bersama."
	}
	if locationCount == 3 && (math.IsNaN(*p.Latitude) || math.IsNaN(*p.Longitude) || math.IsInf(*p.Latitude, 0) || math.IsInf(*p.Longitude, 0) || math.Abs(*p.Latitude) > 90 || math.Abs(*p.Longitude) > 180 || *p.RadiusM < 20 || *p.RadiusM > 2000) {
		return "Koordinat atau radius tidak valid (20–2000 meter)."
	}
	if creating && p.ScheduleType == nil {
		return "Pilih schedule type cabang."
	}
	if p.ScheduleType != nil && *p.ScheduleType != "monthly" && *p.ScheduleType != "fixed" {
		return "Schedule type tidak valid."
	}
	if p.ScheduleType != nil && *p.ScheduleType == "fixed" {
		if p.FixedStart == nil || p.FixedEnd == nil || p.FixedDays == nil || !attendanceTime(*p.FixedStart) || !attendanceTime(*p.FixedEnd) || len(*p.FixedDays) == 0 {
			return "Fixed Schedule memerlukan jam mulai, jam selesai, dan hari kerja."
		}
		seen := map[int]bool{}
		for _, day := range *p.FixedDays {
			if day < 0 || day > 6 || seen[day] {
				return "Hari kerja Fixed Schedule tidak valid."
			}
			seen[day] = true
		}
	}
	if p.Description != nil && len(strings.TrimSpace(*p.Description)) > 1000 {
		return "Keterangan maksimal 1000 karakter."
	}
	if p.AllowedIPs != nil {
		normalized, msg := normalizeAllowedIPs(*p.AllowedIPs)
		if msg != "" {
			return msg
		}
		*p.AllowedIPs = normalized
		if p.RequireWifi != nil && *p.RequireWifi && len(normalized) == 0 {
			return "Masukkan minimal satu IP atau CIDR Wi-Fi kantor jika pembatasan Wi-Fi diaktifkan."
		}
	}
	return ""
}

func saveBranchLocation(ctx context.Context, tx *sql.Tx, branchID, actorID string, p branchSettings) error {
	if p.Latitude == nil {
		if p.RequireWifi != nil || p.AllowedIPs != nil || p.RequireDynamicQR != nil || p.RequireSelfie != nil {
			ips := []string{}
			hasIPs := p.AllowedIPs != nil
			if hasIPs {
				ips = *p.AllowedIPs
			}
			_, err := tx.ExecContext(ctx, `UPDATE attendance_locations SET require_wifi=COALESCE($2,require_wifi),allowed_ips=CASE WHEN $3 THEN $4 ELSE allowed_ips END,require_dynamic_qr=COALESCE($5,require_dynamic_qr),require_selfie=COALESCE($6,require_selfie),updated_by=$7,updated_at=now() WHERE branch_id=$1`, branchID, p.RequireWifi, hasIPs, pq.Array(ips), p.RequireDynamicQR, p.RequireSelfie, actorID)
			return err
		}
		return nil
	}
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		return err
	}
	secret := base64.RawURLEncoding.EncodeToString(token)
	reqWifi := p.RequireWifi != nil && *p.RequireWifi
	reqDynamic := p.RequireDynamicQR != nil && *p.RequireDynamicQR
	reqSelfie := p.RequireSelfie != nil && *p.RequireSelfie
	ips := []string{}
	if p.AllowedIPs != nil {
		ips = *p.AllowedIPs
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO attendance_locations(branch_id,latitude,longitude,radius_m,qr_token,require_wifi,allowed_ips,require_dynamic_qr,require_selfie,updated_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT(branch_id) DO UPDATE SET latitude=EXCLUDED.latitude,longitude=EXCLUDED.longitude,radius_m=EXCLUDED.radius_m,require_wifi=CASE WHEN $11 THEN EXCLUDED.require_wifi ELSE attendance_locations.require_wifi END,allowed_ips=CASE WHEN $12 THEN EXCLUDED.allowed_ips ELSE attendance_locations.allowed_ips END,require_dynamic_qr=CASE WHEN $13 THEN EXCLUDED.require_dynamic_qr ELSE attendance_locations.require_dynamic_qr END,require_selfie=CASE WHEN $14 THEN EXCLUDED.require_selfie ELSE attendance_locations.require_selfie END,updated_by=EXCLUDED.updated_by,updated_at=now()`, branchID, *p.Latitude, *p.Longitude, *p.RadiusM, secret, reqWifi, pq.Array(ips), reqDynamic, reqSelfie, actorID, p.RequireWifi != nil, p.AllowedIPs != nil, p.RequireDynamicQR != nil, p.RequireSelfie != nil)
	return err
}

func materializeFixedShifts(ctx context.Context, db *sql.DB, from, until, actorID string) error {
	_, err := db.ExecContext(ctx, `INSERT INTO attendance_shifts(id,employee_id,work_date,branch_id,start_time,end_time,is_off,updated_by,source)
 SELECT 'fixed-'||md5(d.id||day.work_date::text),u.id,day.work_date,b.id,
 CASE WHEN extract(dow FROM day.work_date)::int=ANY(b.fixed_days) THEN b.fixed_start ELSE NULL END,
 CASE WHEN extract(dow FROM day.work_date)::int=ANY(b.fixed_days) THEN b.fixed_end ELSE NULL END,
 NOT (extract(dow FROM day.work_date)::int=ANY(b.fixed_days)),$3,'fixed'
 FROM branches b CROSS JOIN LATERAL generate_series(GREATEST($1::date,b.fixed_effective_date),($2::date-interval '1 day')::date,interval '1 day') AS day(work_date)
 JOIN employee_directory d ON ` + effectiveBranchExpr("d", "day.work_date") + `=b.id AND d.employment_status='Active' AND d.deleted_at IS NULL
 JOIN users u ON u.id=d.linked_user_id AND u.status='Active'
 WHERE b.schedule_type='fixed' AND b.status='Active'
 ON CONFLICT(employee_id,work_date) DO UPDATE SET branch_id=EXCLUDED.branch_id,start_time=EXCLUDED.start_time,end_time=EXCLUDED.end_time,is_off=EXCLUDED.is_off,updated_at=now(),version=attendance_shifts.version+1
 WHERE attendance_shifts.source='fixed' AND attendance_shifts.work_date>=CURRENT_DATE AND (attendance_shifts.branch_id,attendance_shifts.start_time,attendance_shifts.end_time,attendance_shifts.is_off) IS DISTINCT FROM (EXCLUDED.branch_id,EXCLUDED.start_time,EXCLUDED.end_time,EXCLUDED.is_off)`, from, until, actorID)
	return err
}

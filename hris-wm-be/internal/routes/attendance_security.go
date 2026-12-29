package routes

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const dynamicQRStepSeconds = int64(30)

func signDynamicQR(branchID, secret string, slot int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(fmt.Sprintf("%s:%d", branchID, slot)))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:16])
}

func formatDynamicQR(branchID, secret string, now time.Time) (qrValue string, expiresIn int) {
	unix := now.Unix()
	slot := unix / dynamicQRStepSeconds
	expiresIn = int(dynamicQRStepSeconds - (unix % dynamicQRStepSeconds))
	qrValue = fmt.Sprintf("WMATT-D:%s:%d:%s", branchID, slot, signDynamicQR(branchID, secret, slot))
	return qrValue, expiresIn
}

func parseQRBranchID(qrValue string) (string, bool) {
	parts := strings.Split(strings.TrimSpace(qrValue), ":")
	if len(parts) == 3 && parts[0] == "WMATT" && parts[1] != "" {
		return parts[1], true
	}
	if len(parts) == 4 && parts[0] == "WMATT-D" && parts[1] != "" {
		return parts[1], true
	}
	return "", false
}

func verifyQRValue(qrValue, branchID, secret string, requireDynamic bool, now time.Time) (bool, string) {
	parts := strings.Split(strings.TrimSpace(qrValue), ":")
	if len(parts) == 3 && parts[0] == "WMATT" {
		if requireDynamic {
			return false, "Cabang ini mewajibkan scan QR Kiosk dinamis."
		}
		if parts[1] != branchID || parts[2] != secret {
			return false, "QR tidak valid atau telah diganti."
		}
		return true, ""
	}
	if len(parts) == 4 && parts[0] == "WMATT-D" {
		if parts[1] != branchID {
			return false, "QR tidak valid atau telah diganti."
		}
		slot, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			return false, "QR dinamis tidak valid."
		}
		currentSlot := now.Unix() / dynamicQRStepSeconds
		diff := currentSlot - slot
		if diff < -1 || diff > 1 {
			return false, "QR dinamis sudah kedaluwarsa. Scan ulang QR di layar kantor."
		}
		expected := signDynamicQR(branchID, secret, slot)
		if !hmac.Equal([]byte(parts[3]), []byte(expected)) {
			return false, "QR tidak valid atau telah diganti."
		}
		return true, ""
	}
	return false, "QR tidak valid."
}

func detectAttendanceAnomalies(
	lat, lon, accuracyM float64,
	clientIP string,
	now time.Time,
	prevLat, prevLon *float64,
	prevIP string,
	prevAt *time.Time,
) []string {
	flags := []string{}
	if accuracyM <= 1.0 {
		flags = append(flags, "SUSPICIOUS_ACCURACY")
	}
	if prevLat != nil && prevLon != nil {
		if *prevLat == lat && *prevLon == lon {
			flags = append(flags, "EXACT_REPEAT_COORDS")
		}
		if prevAt != nil {
			elapsed := now.Sub(*prevAt)
			dist := distanceMeters(*prevLat, *prevLon, lat, lon)
			if elapsed >= 0 && elapsed < 15*time.Minute && dist > 5000 {
				flags = append(flags, "IMPOSSIBLE_TRAVEL")
			} else if elapsed >= 0 && elapsed < 5*time.Minute && prevIP != "" && clientIP != "" && prevIP != clientIP && dist > 2000 {
				flags = append(flags, "IP_LOCATION_JUMP")
			}
		}
	}
	if math.IsNaN(lat) || math.IsNaN(lon) {
		flags = append(flags, "INVALID_COORDS")
	}
	return flags
}

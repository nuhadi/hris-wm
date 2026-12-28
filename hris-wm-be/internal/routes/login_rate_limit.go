package routes

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	loginIPLimit      = 15
	loginAccountLimit = 10
	loginWindow       = 15 * time.Minute
)

func hashRateKey(prefix, value string) string {
	sum := sha256.Sum256([]byte(prefix + ":" + value))
	return hex.EncodeToString(sum[:])
}

func loginClientHash(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	return hashRateKey("ip", host)
}

// resolveLoginClientIP uses the socket peer, trusting X-Real-IP only when
// the immediate peer is a loopback or private BFF/proxy address.
func resolveLoginClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer := net.ParseIP(strings.TrimSpace(host))
	if peer != nil && (peer.IsLoopback() || peer.IsPrivate()) {
		if forwarded := strings.TrimSpace(r.Header.Get("X-Real-IP")); forwarded != "" {
			if parsed := net.ParseIP(forwarded); parsed != nil {
				return parsed.String()
			}
		}
	}
	return host
}

func isLoginBucketBlocked(c *gin.Context, db *sql.DB, keyHash string, limit int) (blocked bool, retryAfter int, err error) {
	var attempts int
	var expires time.Time
	err = db.QueryRowContext(c, `SELECT attempts, window_expires_at
		FROM login_rate_limits
		WHERE client_hash=$1 AND window_expires_at > now()`, keyHash).Scan(&attempts, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return false, 0, nil
	}
	if err != nil {
		return false, 0, err
	}
	if attempts >= limit {
		seconds := int(time.Until(expires).Seconds()) + 1
		if seconds < 1 {
			seconds = 1
		}
		return true, seconds, nil
	}
	return false, 0, nil
}

func recordLoginFailure(c *gin.Context, db *sql.DB, keyHash string) {
	_, _ = db.ExecContext(c, `INSERT INTO login_rate_limits(client_hash,attempts,window_expires_at)
		VALUES($1,1,now()+interval '15 minutes')
		ON CONFLICT(client_hash) DO UPDATE SET
		attempts=CASE WHEN login_rate_limits.window_expires_at<=now() THEN 1 ELSE login_rate_limits.attempts+1 END,
		window_expires_at=CASE WHEN login_rate_limits.window_expires_at<=now() THEN now()+interval '15 minutes' ELSE login_rate_limits.window_expires_at END`, keyHash)
}

func clearLoginBucket(c *gin.Context, db *sql.DB, keyHash string) {
	_, _ = db.ExecContext(c, `DELETE FROM login_rate_limits WHERE client_hash=$1`, keyHash)
}

func limitLogin(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if db == nil {
			c.Next()
			return
		}
		raw, _ := io.ReadAll(io.LimitReader(c.Request.Body, 4096))
		c.Request.Body = io.NopCloser(bytes.NewReader(raw))

		ipHash := hashRateKey("ip", resolveLoginClientIP(c.Request))
		if blocked, seconds, err := isLoginBucketBlocked(c, db, ipHash, loginIPLimit); err != nil {
			fail(c, http.StatusServiceUnavailable, "Login sementara tidak tersedia.")
			c.Abort()
			return
		} else if blocked {
			c.Header("Retry-After", strconv.Itoa(seconds))
			fail(c, http.StatusTooManyRequests, "Terlalu banyak percobaan login. Coba lagi nanti.")
			c.Abort()
			return
		}

		var body struct {
			Email string `json:"email"`
		}
		var acctHash string
		if json.Unmarshal(raw, &body) == nil {
			if email := strings.ToLower(strings.TrimSpace(body.Email)); email != "" {
				acctHash = hashRateKey("acct", email)
				if blocked, seconds, err := isLoginBucketBlocked(c, db, acctHash, loginAccountLimit); err != nil {
					fail(c, http.StatusServiceUnavailable, "Login sementara tidak tersedia.")
					c.Abort()
					return
				} else if blocked {
					c.Header("Retry-After", strconv.Itoa(seconds))
					fail(c, http.StatusTooManyRequests, "Terlalu banyak percobaan login. Coba lagi nanti.")
					c.Abort()
					return
				}
			}
		}

		c.Next()

		status := c.Writer.Status()
		if status == http.StatusOK {
			if acctHash != "" {
				clearLoginBucket(c, db, acctHash)
			}
			return
		}
		if status >= 400 && status < 500 {
			recordLoginFailure(c, db, ipHash)
			if acctHash != "" {
				recordLoginFailure(c, db, acctHash)
			}
		}
	}
}

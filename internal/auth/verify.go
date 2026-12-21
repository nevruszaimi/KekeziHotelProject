package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"errors"
	"fmt"
	"html/template"
	"math"
	"math/big"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"KekeziHotelProject/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const verificationCookie = "kekezi_verify"

func (m *Manager) CodeDigest(id uint, code string) string {
	return m.sign(fmt.Sprintf("email-code:%d:%s", id, code))
}

func ValidCode(code string) bool {
	if len(code) != 6 {
		return false
	}
	for _, v := range code {
		if v < '0' || v > '9' {
			return false
		}
	}
	return true
}

// This cookie identifies the pending account only. It cannot authorize a session.
func (m *Manager) SetVerificationContext(w http.ResponseWriter, id uint) {
	c := &http.Cookie{Name: verificationCookie, Path: "/verify", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: os.Getenv("COOKIE_SECURE") == "true", MaxAge: -1}
	if id != 0 {
		c.MaxAge = 3600
		payload := fmt.Sprintf("%d.%d", id, time.Now().Add(time.Hour).Unix())
		c.Value = payload + "." + m.sign("email-context:"+payload)
	}
	http.SetCookie(w, c)
}

func (m *Manager) VerificationUser(r *http.Request) uint {
	c, err := r.Cookie(verificationCookie)
	if err != nil {
		return 0
	}
	p := strings.Split(c.Value, ".")
	if len(p) != 3 || !hmac.Equal([]byte(p[2]), []byte(m.sign("email-context:"+p[0]+"."+p[1]))) {
		return 0
	}
	expires, err := strconv.ParseInt(p[1], 10, 64)
	if err != nil || expires <= time.Now().Unix() {
		return 0
	}
	id, err := strconv.ParseUint(p[0], 10, strconv.IntSize)
	if err != nil {
		return 0
	}
	return uint(id)
}

var ErrRecent = errors.New("verification recently requested")

// Serialize code replacement with verification for the same account.
func (m *Manager) Issue(tx *gorm.DB, id, bookingID uint) (string, error) {
	var u models.User
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&u, id).Error; err != nil {
		return "", err
	}
	if u.VerifiedAt != nil || u.Role == models.RoleHost {
		return "", ErrRecent
	}
	v := models.Verification{UserID: id}
	err := tx.First(&v).Error
	if err == nil {
		if time.Since(v.UpdatedAt) < time.Minute {
			return "", ErrRecent
		}
		if bookingID != 0 && v.BookingID != 0 {
			var n int64
			if err := tx.Model(&models.Booking{}).Where("id=? AND status='verifying' AND expires_at>now()", v.BookingID).Count(&n).Error; err != nil {
				return "", err
			}
			if n != 0 {
				return "", ErrRecent
			}
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", err
	}
	if bookingID != 0 {
		v.BookingID = bookingID
	}
	var code string
	for {
		n, err := rand.Int(rand.Reader, big.NewInt(1000000))
		if err != nil {
			return "", err
		}
		code = fmt.Sprintf("%06d", n.Int64())
		digest := m.CodeDigest(id, code)
		if digest != v.Digest {
			v.Digest = digest
			break
		}
	}
	v.ExpiresAt = time.Now().Add(15 * time.Minute)
	v.UpdatedAt = time.Now()
	return code, tx.Save(&v).Error
}

type bucket struct {
	count int
	until time.Time
}

var limiter = struct {
	sync.Mutex
	clients map[string]bucket
}{clients: map[string]bucket{}}

func Allow(r *http.Request, action string, max int) bool {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return allowKey(action+":"+host, max)
}

func AllowCodeAttempt(id uint) bool { return allowKey(fmt.Sprintf("email-code:%d", id), 6) }

func allowKey(key string, max int) bool {
	limiter.Lock()
	defer limiter.Unlock()
	now := time.Now()
	if len(limiter.clients) > 4096 {
		for k, b := range limiter.clients {
			if now.After(b.until) {
				delete(limiter.clients, k)
			}
		}
		if len(limiter.clients) > 4096 {
			return false
		}
	}
	b := limiter.clients[key]
	if now.After(b.until) {
		b = bucket{until: now.Add(10 * time.Minute)}
	}
	b.count++
	limiter.clients[key] = b
	return b.count <= max
}

func (h *Handlers) Resend(w http.ResponseWriter, r *http.Request) {
	if !Allow(r, "resend", 6) {
		http.Error(w, "Too many attempts. Try again later.", 429)
		return
	}
	if !MailReady() {
		http.Error(w, "Email delivery unavailable. Please contact the hotel.", 503)
		return
	}
	var u models.User
	id := h.manager.VerificationUser(r)
	if id == 0 || h.manager.db.Where("role='customer' AND verified_at IS NULL").First(&u, id).Error != nil {
		http.Redirect(w, r, "/verify", 303)
		return
	}
	var code string
	err := h.manager.db.Transaction(func(tx *gorm.DB) error {
		var issueErr error
		code, issueErr = h.manager.Issue(tx, id, 0)
		return issueErr
	})
	if errors.Is(err, ErrRecent) {
		http.Redirect(w, r, "/verify?cooldown=1", 303)
		return
	}
	if err != nil || SendVerification(u.Email, code) != nil {
		http.Redirect(w, r, "/verify?failed=1", 303)
		return
	}
	http.Redirect(w, r, "/verify?sent=1", 303)
}

func (h *Handlers) VerificationPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id := h.manager.VerificationUser(r)
	data := struct {
		Active, Hold bool
		Wait         int
		Notice       string
	}{}
	if id != 0 {
		var v models.Verification
		err := h.manager.db.First(&v, id).Error
		data.Active = err == nil || errors.Is(err, gorm.ErrRecordNotFound)
		data.Hold = v.BookingID != 0
		data.Wait = max(0, int(math.Ceil(time.Until(v.UpdatedAt.Add(time.Minute)).Seconds())))
	}
	q := r.URL.Query()
	switch {
	case !data.Active:
		data.Notice = "Sign in to continue verification or request a new code."
	case q.Has("invalid"):
		data.Notice = "Invalid or expired code. Enter the latest code or request a new one."
	case q.Has("failed"):
		data.Notice = "We could not send your code. Please retry or contact the hotel."
	case q.Has("cooldown"):
		data.Notice = "Please wait before requesting another code."
	default:
		data.Notice = "We sent a six-digit code to your email. Check your inbox and spam folder."
	}
	page, err := template.ParseFiles("web/templates/verify.html")
	if err != nil {
		http.Error(w, "Verification page unavailable", 500)
		return
	}
	if err = page.Execute(w, data); err != nil {
		return
	}
}

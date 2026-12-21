package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"os"
	"strconv"
	"strings"
	"time"

	"KekeziHotelProject/internal/database"
	"KekeziHotelProject/internal/models"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const SessionCookieName = "kekezi_session"

type SessionData struct {
	UserID uint
	Email  string
	Role   models.UserRole
}

type Manager struct {
	db        *gorm.DB
	secret    []byte
	hostEmail string
}

func NewManager(db *gorm.DB) *Manager {
	secretStr := os.Getenv("SESSION_SECRET")
	if strings.TrimSpace(secretStr) == "" {
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err == nil {
			secretStr = hex.EncodeToString(buf)
		} else {
			panic("cannot generate session secret")
		}
	}

	hostEmail := strings.ToLower(strings.TrimSpace(os.Getenv("HOST_EMAIL")))
	if hostEmail == "" {
		hostEmail = database.DefaultHostEmail
	}

	return &Manager{
		db:        db,
		secret:    []byte(secretStr),
		hostEmail: hostEmail,
	}
}

func (m *Manager) Authenticate(email, password string) (*models.User, error) {
	normalized := strings.ToLower(strings.TrimSpace(email))
	if normalized == "" || password == "" {
		return nil, errors.New("email and password are required")
	}

	var user models.User
	if err := m.db.Where("LOWER(email) = ?", normalized).First(&user).Error; err != nil {
		return nil, errors.New("invalid email or password")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, errors.New("invalid email or password")
	}

	return &user, nil
}

var ErrRegistered = errors.New("sign in or check your verification email")

func (m *Manager) RegisterCustomer(fullName, email, phone, password string) (*models.User, error) {
	fullName = strings.TrimSpace(fullName)
	normalized := strings.ToLower(strings.TrimSpace(email))
	phone = strings.TrimSpace(phone)

	addr, parseErr := mail.ParseAddress(normalized)
	if parseErr != nil || addr.Address != normalized || strings.Contains(normalized, "|") || len(normalized) > 180 || len(fullName) > 120 || len(phone) > 40 || len(password) > 72 || fullName == "" || normalized == "" || len(password) < 8 {
		return nil, errors.New("name, valid email, and password (8+ chars) are required")
	}

	if disposableEmail(normalized) {
		return nil, errors.New("please use a permanent email address for verification")
	}
	if normalized == m.hostEmail {
		return nil, ErrRegistered
	}

	var existing models.User
	if err := m.db.Where("LOWER(email) = ?", normalized).First(&existing).Error; err == nil {
		return nil, ErrRegistered
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errors.New("account registration unavailable")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, errors.New("account registration unavailable")
	}

	user := models.User{
		FullName:     fullName,
		Email:        normalized,
		Phone:        phone,
		PasswordHash: string(hash),
		Role:         models.RoleCustomer,
	}

	if err := m.db.Create(&user).Error; err != nil {
		return nil, errors.New("account registration unavailable")
	}

	return &user, nil
}

func (m *Manager) SetSessionCookie(w http.ResponseWriter, user *models.User) {
	expires := time.Now().Add(7 * 24 * time.Hour).Unix()
	payload := fmt.Sprintf("%d|%s|%s|%d", user.ID, user.Email, user.Role, expires)
	sig := m.sign(payload)
	token := base64.RawURLEncoding.EncodeToString([]byte(payload + "." + sig))

	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true, Secure: os.Getenv("COOKIE_SECURE") == "true",
		SameSite: http.SameSiteLaxMode,
		MaxAge:   7 * 24 * 60 * 60,
	})
}

func (m *Manager) ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true, Secure: os.Getenv("COOKIE_SECURE") == "true",
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (m *Manager) ReadSession(r *http.Request) (*SessionData, bool) {
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil || cookie.Value == "" {
		return nil, false
	}

	rawBytes, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		return nil, false
	}

	raw := string(rawBytes)
	dotIdx := strings.LastIndex(raw, ".")
	if dotIdx <= 0 {
		return nil, false
	}

	payload := raw[:dotIdx]
	sig := raw[dotIdx+1:]
	if !hmac.Equal([]byte(m.sign(payload)), []byte(sig)) {
		return nil, false
	}

	parts := strings.Split(payload, "|")
	if len(parts) != 4 {
		return nil, false
	}

	uid, err := strconv.ParseUint(parts[0], 10, 64)
	if err != nil || uid == 0 {
		return nil, false
	}

	expUnix, err := strconv.ParseInt(parts[3], 10, 64)
	if err != nil || time.Now().Unix() > expUnix {
		return nil, false
	}

	role := models.UserRole(parts[2])
	if role == models.RoleHost {
		var current models.User
		if !strings.EqualFold(parts[1], m.hostEmail) || m.db.Select("role", "email").First(&current, uid).Error != nil || current.Role != models.RoleHost || !strings.EqualFold(current.Email, m.hostEmail) {
			return nil, false
		}
	}

	return &SessionData{
		UserID: uint(uid),
		Email:  parts[1],
		Role:   role,
	}, true
}

func (m *Manager) sign(payload string) string {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// RegisterIn participates in the caller's reservation transaction.
func (m *Manager) RegisterIn(tx *gorm.DB, name, email, phone, password string) (*models.User, error) {
	scoped := *m
	scoped.db = tx
	return scoped.RegisterCustomer(name, email, phone, password)
}

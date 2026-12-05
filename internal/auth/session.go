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
			secretStr = "kekezi-local-dev-secret-change-in-prod"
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

	if normalized == m.hostEmail && user.Role != models.RoleHost {
		user.Role = models.RoleHost
		_ = m.db.Model(&user).Update("role", models.RoleHost).Error
	}

	return &user, nil
}

func (m *Manager) RegisterCustomer(fullName, email, phone, password string) (*models.User, error) {
	fullName = strings.TrimSpace(fullName)
	normalized := strings.ToLower(strings.TrimSpace(email))
	phone = strings.TrimSpace(phone)

	if fullName == "" || normalized == "" || len(password) < 8 {
		return nil, errors.New("name, valid email, and password (8+ chars) are required")
	}

	if normalized == m.hostEmail {
		return nil, errors.New("this email is reserved for the hotel host")
	}

	var existing models.User
	if err := m.db.Where("LOWER(email) = ?", normalized).First(&existing).Error; err == nil {
		return nil, errors.New("an account with this email already exists")
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("lookup user: %w", err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	user := models.User{
		FullName:     fullName,
		Email:        normalized,
		Phone:        phone,
		PasswordHash: string(hash),
		Role:         models.RoleCustomer,
	}

	if err := m.db.Create(&user).Error; err != nil {
		return nil, fmt.Errorf("create user: %w", err)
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
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   7 * 24 * 60 * 60,
	})
}

func (m *Manager) ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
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
	if strings.ToLower(parts[1]) == m.hostEmail {
		role = models.RoleHost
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

func (m *Manager) CreateAccountFromBooking(w http.ResponseWriter, fullName, email, phone, password string) (*models.User, error) {
	name := strings.TrimSpace(fullName)
	if name == "" {
		cleanedEmail := strings.ToLower(strings.TrimSpace(email))
		if idx := strings.Index(cleanedEmail, "@"); idx > 0 {
			name = cleanedEmail[:idx]
		} else {
			name = "Guest"
		}
	}

	user, err := m.RegisterCustomer(name, email, phone, password)
	if err != nil {
		return nil, err
	}

	m.SetSessionCookie(w, user)
	return user, nil
}

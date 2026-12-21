package auth

import (
	"net/http"
	"regexp"
	"strings"

	"KekeziHotelProject/internal/models"
	"gorm.io/gorm"
)

type Signup struct {
	Name, Email, Phone, Password, Confirmation string
}

type SignupError struct {
	Status  int
	Message string
}

func (e *SignupError) Error() string { return e.Message }

var phoneFormat = regexp.MustCompile(`^\+?[0-9(][0-9() .-]*$`)

// RegisterAndVerify commits the account, optional booking hold and verification code together.
// Delivery happens after commit so the link can be used immediately or resent.
func (m *Manager) RegisterAndVerify(w http.ResponseWriter, r *http.Request, in Signup, hold func(*gorm.DB, *models.User) (uint, error)) (string, error) {
	if !Allow(r, "signup", 10) {
		return "", &SignupError{429, "Try again later"}
	}
	in.Phone = strings.TrimSpace(in.Phone)
	digits := 0
	for _, c := range in.Phone {
		if c >= '0' && c <= '9' {
			digits++
		}
	}
	if !phoneFormat.MatchString(in.Phone) || len(in.Phone) > 40 || digits < 3 || digits > 15 {
		return "", &SignupError{400, "Enter a valid phone number."}
	}
	if in.Password != in.Confirmation {
		return "", &SignupError{400, "Passwords must match."}
	}
	if !MailReady() {
		return "", &SignupError{503, "Email verification unavailable. Please contact the hotel."}
	}
	var recipient, code string
	var userID uint
	err := m.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		user, err := m.RegisterIn(tx, in.Name, in.Email, in.Phone, in.Password)
		if err == ErrRegistered {
			return err
		}
		if err != nil {
			return &SignupError{400, err.Error()}
		}
		recipient = user.Email
		var bookingID uint
		if hold != nil {
			bookingID, err = hold(tx, user)
			if err != nil {
				return err
			}
		}
		userID = user.ID
		code, err = m.Issue(tx, user.ID, bookingID)
		return err
	})
	if err != nil {
		return "", err
	}
	m.SetVerificationContext(w, userID)
	if SendVerification(recipient, code) != nil {
		return "/verify?failed=1", nil
	}
	if hold != nil {
		return "/verify?hold=1", nil
	}
	return "/verify?sent=1", nil
}

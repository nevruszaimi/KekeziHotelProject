package booking

import (
	"crypto/hmac"
	"net/http"
	"time"

	"KekeziHotelProject/internal/auth"
	"KekeziHotelProject/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) Verify(m *auth.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !auth.Allow(r, "verify", 15) {
			http.Error(w, "Try again later", 429)
			return
		}
		id := m.VerificationUser(r)
		code := r.PostFormValue("code")
		if id == 0 {
			http.Redirect(w, r, "/verify", 303)
			return
		}
		if !auth.AllowCodeAttempt(id) {
			http.Error(w, "Too many code attempts. Try again in 10 minutes.", 429)
			return
		}
		if !auth.ValidCode(code) {
			http.Redirect(w, r, "/verify?invalid=1", 303)
			return
		}
		digest := m.CodeDigest(id, code)
		var u models.User
		dest := "/rooms?verified=1"
		err := s.db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&u, id).Error; err != nil {
				return err
			}
			var v models.Verification
			if u.VerifiedAt != nil || u.Role != models.RoleCustomer {
				return ErrInvalid
			}
			if err := tx.First(&v, id).Error; err != nil {
				if err == gorm.ErrRecordNotFound {
					return ErrInvalid
				}
				return err
			}
			if !hmac.Equal([]byte(v.Digest), []byte(digest)) {
				return ErrInvalid
			}
			res := tx.Where("user_id=? AND digest=? AND expires_at>clock_timestamp()", u.ID, digest).Delete(&models.Verification{})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return ErrInvalid
			}
			if err := tx.Model(&u).Update("verified_at", time.Now()).Error; err != nil {
				return err
			}
			if v.BookingID == 0 {
				return nil
			}
			var ref models.Booking
			if err := tx.Where("user_id=?", u.ID).First(&ref, v.BookingID).Error; err != nil {
				return err
			}
			room, err := lockRoom(tx, ref.RoomID)
			if err != nil {
				return err
			}
			var b models.Booking
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&b, v.BookingID).Error; err != nil {
				return err
			}
			dest = "/ticket/" + b.TicketToken
			if b.Status != "verifying" {
				return nil
			}
			if b.ExpiresAt == nil || !time.Now().Before(*b.ExpiresAt) || !room.IsActive || room.Capacity < b.Guests || s.pastCheckIn(b.CheckIn, time.Now()) {
				return changeStatus(tx, b.ID, "expired", nil)
			}
			if err := checkStay(tx, b.RoomID, b.CheckIn, b.CheckOut, b.ID); err != nil {
				return err
			}
			expiry := time.Now().Add(24 * time.Hour)
			return changeStatus(tx, b.ID, "pending", &expiry)
		})
		if err == ErrInvalid {
			http.Redirect(w, r, "/verify?invalid=1", 303)
			return
		}
		if err != nil {
			code, msg := HTTPError(err)
			http.Error(w, msg, code)
			return
		}
		m.SetSessionCookie(w, &u)
		m.SetVerificationContext(w, 0)
		http.Redirect(w, r, dest, 303)
	}
}

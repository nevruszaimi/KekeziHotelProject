package booking

import (
	"context"
	"errors"
	"log"
	"time"

	"KekeziHotelProject/internal/auth"
	"KekeziHotelProject/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) StartReservationMail(ctx context.Context) {
	if !auth.MailReady() {
		return
	}
	for ctx.Err() == nil {
		sent, err := s.dispatchMail()
		if err != nil {
			log.Print("Reservation email queue unavailable")
		}
		if err != nil || !sent {
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}
}

// The claim locks only a queue row. SMTP cannot hold a room or booking lock.
func (s *Service) dispatchMail() (bool, error) {
	processed := false
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var job models.ReservationMail
		err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("next_attempt<=now() AND attempts<6").Order("event_id").First(&job).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		processed = true
		var row struct {
			BookingID         uint
			Status, Email     string
			CheckIn, CheckOut time.Time
		}
		err = tx.Table("booking_events AS e").Select("e.booking_id,e.status,u.email,b.check_in,b.check_out").
			Joins("JOIN bookings b ON b.id=e.booking_id JOIN users u ON u.id=b.user_id").
			Where("e.id=? AND u.role='customer' AND u.verified_at IS NOT NULL", job.EventID).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tx.Delete(&job).Error
		}
		if err != nil {
			return err
		}
		if job.Attempts > 0 {
			var newer int64
			if err := tx.Model(&models.BookingEvent{}).Where("booking_id=? AND id>?", row.BookingID, job.EventID).Count(&newer).Error; err != nil {
				return err
			}
			if newer > 0 {
				return tx.Delete(&job).Error
			}
		}
		err = auth.SendReservationUpdate(row.Email, job.EventID, row.BookingID, row.Status, row.CheckIn.Format(time.DateOnly), row.CheckOut.Format(time.DateOnly))
		if err == nil {
			return tx.Delete(&job).Error
		}
		job.Attempts++
		job.NextAttempt = time.Now().Add(time.Minute << uint(job.Attempts-1))
		if job.Attempts == 6 {
			log.Printf("Reservation email event %d exhausted retries", job.EventID)
			if err := notifyInventory(tx); err != nil {
				return err
			}
		}
		return tx.Save(&job).Error
	})
	return processed, err
}

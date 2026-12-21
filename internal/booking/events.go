package booking

import (
	"log"
	"time"

	"KekeziHotelProject/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// A booking, its history and one delivery per subscribed device commit together.
func recordEvent(tx *gorm.DB, id uint, status string) error {
	event := models.BookingEvent{BookingID: id, Status: status}
	if err := tx.Create(&event).Error; err != nil {
		return err
	}
	// PostgreSQL delivers this signal only after the enclosing transaction commits.
	// Route the invalidation to the owning customer and the host only.
	if err := tx.Exec("SELECT pg_notify('kekezi_inventory',user_id::text) FROM bookings WHERE id=?", id).Error; err != nil {
		return err
	}
	if status == "verifying" {
		return nil
	}
	if status == "expired" {
		var submitted int64
		if err := tx.Model(&models.BookingEvent{}).Where("booking_id=? AND status='pending'", id).Count(&submitted).Error; err != nil {
			return err
		}
		if submitted == 0 {
			return nil
		}
	}
	if err := tx.Create(&models.ReservationMail{EventID: event.ID, NextAttempt: time.Now()}).Error; err != nil {
		return err
	}
	jobs := tx.Exec("INSERT INTO push_deliveries (event_id,subscription_id,next_attempt,attempts) SELECT ?,id,now(),0 FROM push_subscriptions", event.ID)
	if jobs.Error == nil {
		log.Printf("push event=%d staged devices=%d (pending commit)", event.ID, jobs.RowsAffected)
	}
	return jobs.Error
}
func notifyInventory(tx *gorm.DB) error { return tx.Exec("NOTIFY kekezi_inventory").Error }

func changeStatus(tx *gorm.DB, id uint, status string, expiry *time.Time) error {
	if err := tx.Model(&models.Booking{}).Where("id=?", id).Updates(map[string]any{"status": status, "expires_at": expiry}).Error; err != nil {
		return err
	}
	return recordEvent(tx, id, status)
}

// Readers exclude elapsed holds immediately, even between worker passes.
func (s *Service) Expire() error {
	var due []models.Booking
	if err := s.db.Select("id", "room_id").Where("status IN ? AND expires_at<=now()", []string{"verifying", "pending"}).Order("id").Limit(200).Find(&due).Error; err != nil {
		return err
	}
	for _, b := range due {
		if err := s.db.Transaction(func(tx *gorm.DB) error {
			if _, err := lockRoom(tx, b.RoomID); err != nil {
				return err
			}
			var current models.Booking
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, b.ID).Error; err != nil {
				return err
			}
			if current.ExpiresAt == nil || time.Now().Before(*current.ExpiresAt) || current.Status != "pending" && current.Status != "verifying" {
				return nil
			}
			return changeStatus(tx, b.ID, "expired", nil)
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) History() (map[uint][]models.BookingEvent, []models.BookingEvent, error) {
	var all []models.BookingEvent
	if err := s.db.Order("id DESC").Find(&all).Error; err != nil {
		return nil, nil, err
	}
	history := map[uint][]models.BookingEvent{}
	for _, e := range all {
		history[e.BookingID] = append(history[e.BookingID], e)
	}
	return history, all[:min(len(all), 8)], nil
}

package booking

import (
	"errors"
	"time"
	_ "time/tzdata" // Keep Europe/Tirane available on hosts without zoneinfo.

	"KekeziHotelProject/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrCapacity    = errors.New("capacity cannot be reduced below an active or upcoming guest count")
	ErrConflict    = errors.New("selected dates overlap an existing reservation")
	ErrBlocked     = errors.New("selected dates overlap a blocked period")
	ErrChannel     = errors.New("channel blocks must be managed through synchronization")
	ErrTransition  = errors.New("invalid booking transition: only pending requests may be accepted or declined and only committed stays cancelled")
	ErrInvalid     = errors.New("invalid reservation")
	ErrUnavailable = errors.New("room unavailable")
)

func committedStatuses() []string { return []string{"accepted", "confirmed"} }
func holdingStatuses() []string   { return append(committedStatuses(), "pending", "verifying") }

// The caller supplies a calendar date. Compare with today in the hotel's timezone.
func (s *Service) pastCheckIn(date, now time.Time) bool {
	return date.Format(time.DateOnly) < now.In(s.location).Format(time.DateOnly)
}

// All active local inventory writers lock the room before checking or changing
// inventory. Keep the lock and all subsequent queries in the same transaction.
func lockRoom(tx *gorm.DB, id uint) (models.Room, error) {
	var room models.Room
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&room, id).Error
	return room, err
}

func roomBookings(db *gorm.DB, roomID uint, statuses []string) *gorm.DB {
	return db.Model(&models.Booking{}).Where("room_id = ? AND status IN ?", roomID, statuses).Where("status NOT IN ? OR expires_at IS NULL OR expires_at > CURRENT_TIMESTAMP", []string{"pending", "verifying"})
}

// LockRoomForEdit serializes capacity changes with stays and calendar writers.
func (s *Service) LockRoomForEdit(tx *gorm.DB, id uint, capacity int) error {
	room, err := lockRoom(tx, id)
	if err != nil {
		return err
	}
	if capacity >= room.Capacity {
		return nil
	}
	var n int64
	if err := roomBookings(tx, id, holdingStatuses()).Where("check_out > ? AND guests > ?", time.Now().In(s.location).Format(time.DateOnly), capacity).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return ErrCapacity
	}
	return nil
}

// Reservation intervals are [start, end). Zero means no booking to exclude.
func checkBookings(tx *gorm.DB, roomID uint, start, end time.Time, statuses []string, excludeID uint) error {
	q := roomBookings(tx, roomID, statuses).Where("check_in < ? AND check_out > ?", end, start)
	if excludeID != 0 {
		q = q.Where("id <> ?", excludeID)
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return ErrConflict
	}
	return nil
}

func checkStay(tx *gorm.DB, roomID uint, start, end time.Time, excludeID uint) error {
	return checkRange(tx, roomID, start, end, holdingStatuses(), excludeID)
}
func checkRange(tx *gorm.DB, roomID uint, start, end time.Time, statuses []string, excludeID uint) error {
	if !end.After(start) {
		return errors.New("check-out date must be after check-in date")
	}
	if err := checkBookings(tx, roomID, start, end, statuses, excludeID); err != nil {
		return err
	}
	// Blocks store the final occupied date. iCal conversion happens at the boundary.
	var n int64
	if err := tx.Model(&models.AvailabilityBlock{}).Where("room_id = ? AND start_date < ? AND end_date >= ?", roomID, end, start).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return ErrBlocked
	}
	return nil
}

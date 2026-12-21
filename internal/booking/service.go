package booking

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"KekeziHotelProject/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Service struct {
	db       *gorm.DB
	location *time.Location
}

func NewService(db *gorm.DB) *Service {
	loc, err := time.LoadLocation("Europe/Tirane")
	if err != nil {
		loc = time.UTC
	}
	return &Service{
		db:       db,
		location: loc,
	}
}

func (s *Service) ListRooms() ([]models.Room, error) {
	var rooms []models.Room
	err := s.db.
		Preload("Images", func(db *gorm.DB) *gorm.DB {
			return db.Omit("Data").Order("sort_order ASC, id ASC")
		}).
		Preload("Amenities", func(db *gorm.DB) *gorm.DB {
			return db.Order("id ASC")
		}).
		Preload("OccupancyRates", func(db *gorm.DB) *gorm.DB {
			return db.Order("guests ASC")
		}).
		Order("id ASC").
		Find(&rooms).Error
	if err != nil {
		return nil, err
	}
	return rooms, nil
}

func (s *Service) GetNightlyRateForGuests(roomID uint, guests int) (float64, error) {
	var room models.Room
	if err := s.db.First(&room, roomID).Error; err != nil {
		return 0, err
	}
	cents, err := rateCents(s.db, room, guests)
	return float64(cents) / 100, err
}

func (s *Service) AddManualBlock(roomID uint, startStr, endStr string) (*models.AvailabilityBlock, error) {
	start, err := s.ParseDate(startStr)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid block start date", ErrInvalid)
	}
	end, err := s.ParseDate(endStr)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid block end date", ErrInvalid)
	}
	if end.Before(start) {
		return nil, fmt.Errorf("%w: end date cannot precede start date", ErrInvalid)
	}

	block := models.AvailabilityBlock{
		RoomID:      roomID,
		StartDate:   start,
		EndDate:     end,
		Source:      "manual_host",
		ExternalUID: fmt.Sprintf("manual-%d-%s-%s-%d", roomID, start.Format("20060102"), end.Format("20060102"), time.Now().UnixNano()),
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if _, err := lockRoom(tx, roomID); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return gorm.ErrRecordNotFound
			}
			return err
		}
		// All live holds exclude host blocks.
		// Convert the inclusive final day to the next calendar date, even across DST.
		if err := checkRange(tx, roomID, start, end.AddDate(0, 0, 1), holdingStatuses(), 0); err != nil {
			return err
		}
		if err := tx.Create(&block).Error; err != nil {
			return err
		}
		return notifyInventory(tx)
	})
	if err != nil {
		return nil, err
	}
	return &block, nil
}

func (s *Service) DeleteBlock(blockID uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var block models.AvailabilityBlock
		err := tx.Select("room_id").First(&block, blockID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err = lockRoom(tx, block.RoomID); err != nil {
			return err
		}
		var current models.AvailabilityBlock
		if err := tx.First(&current, blockID).Error; err != nil {
			return err
		}
		if current.Source != "manual_host" {
			return ErrChannel
		}
		if err := tx.Where("room_id = ?", block.RoomID).Delete(&models.AvailabilityBlock{}, blockID).Error; err != nil {
			return err
		}
		return notifyInventory(tx)
	})
}

func (s *Service) ListAllBookings() ([]models.Booking, error) {
	var bookings []models.Booking
	err := s.db.Preload("User").Preload("Room").Order("created_at DESC").Find(&bookings).Error
	return bookings, err
}

func (s *Service) ListAllBlocks() ([]models.AvailabilityBlock, error) {
	var blocks []models.AvailabilityBlock
	err := s.db.Preload("Room").Order("start_date ASC").Find(&blocks).Error
	return blocks, err
}

func (s *Service) ParseDate(raw string) (time.Time, error) {
	parsed, err := time.ParseInLocation("2006-01-02", raw, s.location)
	if err != nil {
		return time.Time{}, err
	}
	return s.normalizeDate(parsed), nil
}

func (s *Service) normalizeDate(t time.Time) time.Time {
	inLoc := t.In(s.location)
	return time.Date(inLoc.Year(), inLoc.Month(), inLoc.Day(), 0, 0, 0, 0, s.location)
}

func (s *Service) UpdateBookingStatus(bookingID uint, nextStatus string) error {
	return s.updateBookingStatus(bookingID, nextStatus, 0)
}

// Only the host handler can choose a status. The customer path is owner-scoped
// before taking a room lock and rechecks ownership with the booking locked.
func (s *Service) CancelOwnBooking(bookingID, userID uint) error {
	if userID == 0 {
		return gorm.ErrRecordNotFound
	}
	return s.updateBookingStatus(bookingID, "cancelled", userID)
}

func (s *Service) CanCustomerCancel(b models.Booking) bool {
	return (b.Status == "accepted" || b.Status == "confirmed") && !s.pastCheckIn(b.CheckIn, time.Now())
}

func (s *Service) updateBookingStatus(bookingID uint, nextStatus string, owner uint) error {
	status := strings.ToLower(strings.TrimSpace(nextStatus))
	switch status {
	case "accepted", "declined", "cancelled":
	default:
		return ErrInvalid
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		// Resolve the parent without locking the child first. Re-read after waiting.
		var ref models.Booking
		query := tx.Select("room_id")
		if owner != 0 {
			query = query.Where("user_id=?", owner)
		}
		if err := query.First(&ref, bookingID).Error; err != nil {
			return err
		}
		room, err := lockRoom(tx, ref.RoomID)
		if err != nil {
			return err
		}
		var b models.Booking
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("room_id = ?", ref.RoomID).First(&b, bookingID).Error; err != nil {
			return err
		}
		if owner != 0 && b.UserID != owner {
			return gorm.ErrRecordNotFound
		}
		if b.Status == status {
			return nil
		}
		if owner != 0 && !s.CanCustomerCancel(b) {
			return ErrTransition
		}
		if b.ExpiresAt != nil && !time.Now().Before(*b.ExpiresAt) {
			return ErrTransition
		}
		if status == "cancelled" {
			if b.Status != "accepted" && b.Status != "confirmed" {
				return ErrTransition
			}
		} else if b.Status != "pending" {
			return ErrTransition
		}
		if status == "accepted" {
			if !room.IsActive || b.Guests > room.Capacity || s.pastCheckIn(b.CheckIn, time.Now()) {
				return ErrUnavailable
			}
			if err := checkStay(tx, b.RoomID, b.CheckIn, b.CheckOut, b.ID); err != nil {
				return err
			}
		}
		return changeStatus(tx, b.ID, status, nil)
	})
}

func (s *Service) ListBookingsByUserID(userID uint) ([]models.Booking, error) {
	var bookings []models.Booking
	if err := s.db.
		Where("user_id = ?", userID).
		Order("created_at DESC, id DESC").
		Find(&bookings).Error; err != nil {
		return nil, err
	}
	return bookings, nil
}

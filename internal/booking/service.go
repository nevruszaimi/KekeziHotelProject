package booking

import (
	"crypto/rand"
	"encoding/hex"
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
			return db.Order("sort_order ASC, id ASC")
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
	var occRate models.RoomOccupancyRate
	err := s.db.Where("room_id = ? AND guests = ?", roomID, guests).First(&occRate).Error
	if err == nil {
		return occRate.NightlyRate, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, err
	}

	var room models.Room
	if err := s.db.Select("nightly_rate").First(&room, roomID).Error; err != nil {
		return 0, err
	}
	return room.NightlyRate, nil
}

func (s *Service) IsRoomAvailable(roomID uint, checkIn, checkOut time.Time) (bool, error) {
	start := s.normalizeDate(checkIn)
	end := s.normalizeDate(checkOut)
	if !end.After(start) {
		return false, errors.New("check-out date must be after check-in date")
	}

	var bookingCount int64
	if err := s.db.Model(&models.Booking{}).
		Where("room_id = ? AND status IN ? AND check_in < ? AND check_out > ?", roomID, []string{"pending", "confirmed", "accepted"}, end, start).
		Count(&bookingCount).Error; err != nil {
		return false, err
	}
	if bookingCount > 0 {
		return false, nil
	}

	var blockCount int64
	if err := s.db.Model(&models.AvailabilityBlock{}).
		Where("room_id = ? AND start_date < ? AND end_date > ?", roomID, end, start).
		Count(&blockCount).Error; err != nil {
		return false, err
	}
	if blockCount > 0 {
		return false, nil
	}

	return true, nil
}

func (s *Service) CreateDirectBooking(userID, roomID uint, checkInStr, checkOutStr string, guests int) (*models.Booking, error) {
	checkIn, err := s.ParseDate(checkInStr)
	if err != nil {
		return nil, errors.New("invalid check-in date")
	}
	checkOut, err := s.ParseDate(checkOutStr)
	if err != nil {
		return nil, errors.New("invalid check-out date")
	}

	today := s.normalizeDate(time.Now().In(s.location))
	if checkIn.Before(today) {
		return nil, errors.New("check-in date cannot be in the past")
	}
	if !checkOut.After(checkIn) {
		return nil, errors.New("check-out date must be after check-in date")
	}

	token, err := generateTicketToken()
	if err != nil {
		return nil, errors.New("failed to generate ticket reference")
	}

	var created models.Booking
	txErr := s.db.Transaction(func(tx *gorm.DB) error {
		var room models.Room
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&room, roomID).Error; err != nil {
			return errors.New("selected room does not exist")
		}

		if guests < 1 || guests > room.Capacity {
			return fmt.Errorf("guest count must be between 1 and %d for %s", room.Capacity, room.Name)
		}

		txSvc := &Service{db: tx, location: s.location}
		available, err := txSvc.IsRoomAvailable(roomID, checkIn, checkOut)
		if err != nil {
			return err
		}
		if !available {
			return errors.New("selected dates are no longer available for this room")
		}

		created = models.Booking{
			UserID:      userID,
			RoomID:      roomID,
			TicketToken: token,
			CheckIn:     checkIn,
			CheckOut:    checkOut,
			Guests:      guests,
			Status:      "pending",
		}
		return tx.Create(&created).Error
	})
	if txErr != nil {
		return nil, txErr
	}

	return &created, nil
}

func (s *Service) AddManualBlock(roomID uint, startStr, endStr string) (*models.AvailabilityBlock, error) {
	var room models.Room
	if err := s.db.First(&room, roomID).Error; err != nil {
		return nil, errors.New("selected room does not exist")
	}

	start, err := s.ParseDate(startStr)
	if err != nil {
		return nil, errors.New("invalid block start date")
	}
	end, err := s.ParseDate(endStr)
	if err != nil {
		return nil, errors.New("invalid block end date")
	}
	if !end.After(start) {
		return nil, errors.New("end date must be after start date")
	}

	block := models.AvailabilityBlock{
		RoomID:      roomID,
		StartDate:   start,
		EndDate:     end,
		Source:      "manual_host",
		ExternalUID: fmt.Sprintf("manual-%d-%s-%s-%d", roomID, start.Format("20060102"), end.Format("20060102"), time.Now().UnixNano()),
	}
	if err := s.db.Create(&block).Error; err != nil {
		return nil, err
	}
	return &block, nil
}

func (s *Service) DeleteBlock(blockID uint) error {
	return s.db.Delete(&models.AvailabilityBlock{}, blockID).Error
}

func (s *Service) GetBookingByID(bookingID uint) (*models.Booking, error) {
	var b models.Booking
	err := s.db.
		Preload("User").
		Preload("Room").
		Preload("Messages", func(db *gorm.DB) *gorm.DB {
			return db.Order("created_at ASC, id ASC")
		}).
		First(&b, bookingID).Error
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (s *Service) GetBookingByToken(token string) (*models.Booking, error) {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return nil, errors.New("missing ticket token")
	}

	var b models.Booking
	err := s.db.
		Preload("User").
		Preload("Room").
		Preload("Messages", func(db *gorm.DB) *gorm.DB {
			return db.Order("created_at ASC, id ASC")
		}).
		Where("ticket_token = ?", trimmed).
		First(&b).Error
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (s *Service) DecideBooking(bookingID uint, accept bool, hostNote string) (*models.Booking, error) {
	targetStatus := "rejected"
	if accept {
		targetStatus = "accepted"
	}
	cleanNote := strings.TrimSpace(hostNote)

	var updated models.Booking
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var b models.Booking
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Preload("Room").
			First(&b, bookingID).Error; err != nil {
			return errors.New("booking ticket not found")
		}

		if accept {
			txSvc := &Service{db: tx, location: s.location}
			var conflictCount int64
			if err := tx.Model(&models.Booking{}).
				Where("id <> ? AND room_id = ? AND status IN ? AND check_in < ? AND check_out > ?",
					b.ID, b.RoomID, []string{"accepted", "confirmed"}, b.CheckOut, b.CheckIn).
				Count(&conflictCount).Error; err != nil {
				return err
			}
			if conflictCount > 0 {
				return errors.New("another accepted booking already covers these dates")
			}

			var blockCount int64
			if err := tx.Model(&models.AvailabilityBlock{}).
				Where("room_id = ? AND start_date < ? AND end_date > ?",
					b.RoomID, b.CheckOut, b.CheckIn).
				Count(&blockCount).Error; err != nil {
				return err
			}
			if blockCount > 0 {
				return errors.New("an availability block overlaps these dates")
			}
			_ = txSvc
		}

		b.Status = targetStatus
		b.HostNote = cleanNote
		if err := tx.Save(&b).Error; err != nil {
			return err
		}

		updated = b
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &updated, nil
}

func (s *Service) AddTicketMessage(bookingID, senderUserID uint, senderRole models.UserRole, body string) (*models.TicketMessage, error) {
	cleanBody := strings.TrimSpace(body)
	if cleanBody == "" {
		return nil, errors.New("message cannot be empty")
	}

	var b models.Booking
	if err := s.db.First(&b, bookingID).Error; err != nil {
		return nil, errors.New("booking ticket not found")
	}

	roleStr := string(senderRole)
	if roleStr == "" {
		roleStr = string(models.RoleCustomer)
	}

	msg := models.TicketMessage{
		BookingID:    bookingID,
		SenderUserID: senderUserID,
		SenderRole:   roleStr,
		Body:         cleanBody,
	}
	if err := s.db.Create(&msg).Error; err != nil {
		return nil, err
	}
	return &msg, nil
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
	status := strings.ToLower(strings.TrimSpace(nextStatus))
	switch status {
	case "accepted", "declined", "cancelled", "pending":
	default:
		return errors.New("invalid booking status")
	}

	res := s.db.Model(&models.Booking{}).
		Where("id = ?", bookingID).
		Update("status", status)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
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

func generateTicketToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

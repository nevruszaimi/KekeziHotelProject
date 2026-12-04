package service

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"gorm.io/gorm"

	"KekeziHotelProject/internal/models"
)

var (
	ErrInvalidDateRange = errors.New("check-out date must be after check-in date")
	ErrGuestCapacity    = errors.New("guest count exceeds room capacity")
	ErrDatesUnavailable = errors.New("one or more selected dates are already occupied")
)

func NormalizeDate(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func generateTicketToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func CreateBookingTicket(
	db *gorm.DB,
	roomID uint,
	userID uint,
	guestName string,
	guests int,
	checkIn time.Time,
	checkOut time.Time,
	initialMessage string,
) (*models.Booking, error) {
	start := NormalizeDate(checkIn)
	end := NormalizeDate(checkOut)
	if !end.After(start) {
		return nil, ErrInvalidDateRange
	}

	token, err := generateTicketToken()
	if err != nil {
		return nil, err
	}

	var created models.Booking

	err = db.Transaction(func(tx *gorm.DB) error {
		var room models.Room
		if err := tx.First(&room, roomID).Error; err != nil {
			return err
		}
		if guests < 1 || guests > room.Capacity {
			return ErrGuestCapacity
		}

		var overlapCount int64
		if err := tx.Model(&models.AvailabilityBlock{}).
			Where("room_id = ? AND start_date < ? AND end_date > ?", room.ID, end, start).
			Count(&overlapCount).Error; err != nil {
			return err
		}
		if overlapCount > 0 {
			return ErrDatesUnavailable
		}

		var bookingOverlap int64
		if err := tx.Model(&models.Booking{}).
			Where("room_id = ? AND status = ? AND check_in < ? AND check_out > ?", room.ID, "accepted", end, start).
			Count(&bookingOverlap).Error; err != nil {
			return err
		}
		if bookingOverlap > 0 {
			return ErrDatesUnavailable
		}

		created = models.Booking{
			UserID:      userID,
			RoomID:      room.ID,
			TicketToken: token,
			CheckIn:     start,
			CheckOut:    end,
			Guests:      guests,
			Status:      "pending",
		}
		if err := tx.Create(&created).Error; err != nil {
			return err
		}

		body := initialMessage
		if body == "" {
			body = "Booking request submitted for " + room.Name + "."
		}
		_ = guestName

		msg := models.TicketMessage{
			BookingID:    created.ID,
			SenderUserID: userID,
			SenderRole:   string(models.RoleCustomer),
			Body:         body,
		}
		return tx.Create(&msg).Error
	})

	if err != nil {
		return nil, err
	}
	return &created, nil
}

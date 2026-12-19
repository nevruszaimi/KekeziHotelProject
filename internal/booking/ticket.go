package booking

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"KekeziHotelProject/internal/catalog"
	"KekeziHotelProject/internal/models"
)

type CreateTicketInput struct {
	UserID     uint
	RoomID     uint
	CheckIn    time.Time
	CheckOut   time.Time
	Guests     int
	GuestName  string
	GuestEmail string
	GuestPhone string
	Notes      string
}

func newReservationTicketToken() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "KEK-" + strings.ToUpper(hex.EncodeToString(buf)), nil
}

func resolveBookingUserID(tx *gorm.DB, requestedID uint) (uint, error) {
	if requestedID != 0 {
		var u models.User
		if err := tx.First(&u, requestedID).Error; err == nil {
			return u.ID, nil
		}
	}

	var existing models.User
	if err := tx.Order("id ASC").First(&existing).Error; err == nil {
		return existing.ID, nil
	}

	return 0, errors.New("no user record exists to satisfy bookings user foreign key")
}

func (s *Service) CreateTicket(in CreateTicketInput) (*models.Booking, string, error) {
	if in.RoomID == 0 {
		return nil, "", errors.New("room is required")
	}
	if !in.CheckOut.After(in.CheckIn) {
		return nil, "", errors.New("check-out date must be after check-in date")
	}
	if in.Guests < 1 {
		return nil, "", errors.New("at least 1 guest is required")
	}
	if strings.TrimSpace(in.GuestName) == "" {
		return nil, "", errors.New("guest name is required")
	}

	var created models.Booking
	token, err := newReservationTicketToken()
	if err != nil {
		return nil, "", fmt.Errorf("generate ticket token: %w", err)
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		var room models.Room
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&room, in.RoomID).Error; err != nil {
			return err
		}
		if in.Guests > room.Capacity {
			return fmt.Errorf("room allows at most %d guests", room.Capacity)
		}

		userID, err := resolveBookingUserID(tx, in.UserID)
		if err != nil {
			return err
		}

		var conflictingBookings int64
		if err := tx.Model(&models.Booking{}).
			Where("room_id = ? AND status IN ? AND check_in < ? AND check_out > ?",
				in.RoomID,
				[]string{"pending", "accepted", "confirmed"},
				in.CheckOut,
				in.CheckIn,
			).
			Count(&conflictingBookings).Error; err != nil {
			return err
		}
		if conflictingBookings > 0 {
			return errors.New("selected dates overlap an existing reservation")
		}

		var conflictingBlocks int64
		if err := tx.Model(&models.AvailabilityBlock{}).
			Where("room_id = ? AND start_date < ? AND end_date >= ?",
				in.RoomID,
				in.CheckOut,
				in.CheckIn,
			).
			Count(&conflictingBlocks).Error; err != nil {
			return err
		}
		if conflictingBlocks > 0 {
			return errors.New("selected dates overlap a blocked period")
		}

		created = models.Booking{
			UserID:      userID,
			RoomID:      in.RoomID,
			TicketToken: token,
			CheckIn:     in.CheckIn,
			CheckOut:    in.CheckOut,
			Guests:      in.Guests,
			Status:      "pending",
		}

		return tx.Create(&created).Error
	})
	if err != nil {
		return nil, "", err
	}

	return &created, token, nil
}

func (s *Service) GetBookingByTicketToken(token string) (*models.Booking, *models.Room, error) {
	cleaned := strings.TrimSpace(token)
	if cleaned == "" {
		return nil, nil, errors.New("ticket token is required")
	}

	var b models.Booking
	err := s.db.
		Preload("User").
		Preload("Room").
		Where("ticket_token = ?", token).
		First(&b).Error
	if err != nil {
		return nil, nil, err
	}

	var rm models.Room
	if err := s.db.First(&rm, b.RoomID).Error; err != nil {
		for _, fallback := range catalog.DefaultRooms() {
			if fallback.ID == b.RoomID {
				rm = fallback
				break
			}
		}
	}

	return &b, &rm, nil
}

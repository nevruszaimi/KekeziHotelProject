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

type CreateTicketInput struct {
	ExpectedTotalCents *int64
	UserID             uint
	RoomID             uint
	CheckIn            time.Time
	CheckOut           time.Time
	Guests             int
	GuestName          string
	GuestEmail         string
	GuestPhone         string
	Notes              string
}

func newReservationTicketToken() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "KEK-" + strings.ToUpper(hex.EncodeToString(buf)), nil
}

func resolveBookingUserID(tx *gorm.DB, requestedID uint) (uint, error) {
	if requestedID == 0 {
		return 0, errors.New("booking user is required")
	}
	var user models.User
	if err := tx.Select("id").Clauses(clause.Locking{Strength: "KEY SHARE"}).First(&user, requestedID).Error; err != nil {
		return 0, err
	}
	return user.ID, nil
}

func (s *Service) CreateTicket(in CreateTicketInput) (*models.Booking, string, error) {
	return s.create(in, false)
}
func (s *Service) create(in CreateTicketInput, verifying bool) (*models.Booking, string, error) {
	if in.RoomID == 0 {
		return nil, "", errors.New("room is required")
	}
	// Booking inputs represent civil dates, including callers outside HTTP.
	in.CheckIn = time.Date(in.CheckIn.Year(), in.CheckIn.Month(), in.CheckIn.Day(), 0, 0, 0, 0, time.UTC)
	in.CheckOut = time.Date(in.CheckOut.Year(), in.CheckOut.Month(), in.CheckOut.Day(), 0, 0, 0, 0, time.UTC)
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
		room, err := lockRoom(tx, in.RoomID)
		if err != nil {
			return err
		}
		if s.pastCheckIn(in.CheckIn, time.Now()) {
			return fmt.Errorf("%w: check-in date cannot be in the past", ErrInvalid)
		}
		if !room.IsActive {
			return ErrUnavailable
		}
		if in.Guests > room.Capacity {
			return fmt.Errorf("%w: room allows at most %d guests", ErrInvalid, room.Capacity)
		}

		userID, err := resolveBookingUserID(tx, in.UserID)
		if err != nil {
			return err
		}

		if err := checkStay(tx, in.RoomID, in.CheckIn, in.CheckOut, 0); err != nil {
			return err
		}

		price, err := s.quote(tx, room, in.CheckIn, in.CheckOut, in.Guests)
		if err != nil {
			return err
		}
		if in.ExpectedTotalCents != nil && *in.ExpectedTotalCents != price.TotalCents {
			return ErrPriceChanged
		}
		created = models.Booking{
			NightlyCents: &price.NightlyCents, TotalCents: &price.TotalCents,
			UserID:      userID,
			GuestName:   in.GuestName,
			GuestEmail:  in.GuestEmail,
			GuestPhone:  in.GuestPhone,
			GuestNotes:  strings.TrimSpace(in.Notes),
			RoomID:      in.RoomID,
			TicketToken: token,
			CheckIn:     in.CheckIn,
			CheckOut:    in.CheckOut,
			Guests:      in.Guests,
			Status:      "pending",
		}

		expiry := time.Now().Add(24 * time.Hour)
		if verifying {
			created.Status = "verifying"
			expiry = time.Now().Add(15 * time.Minute)
		}
		created.ExpiresAt = &expiry
		if err := tx.Create(&created).Error; err != nil {
			return err
		}
		return recordEvent(tx, created.ID, created.Status)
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
		Where("ticket_token = ?", cleaned).
		First(&b).Error
	if err != nil {
		return nil, nil, err
	}

	return &b, &b.Room, nil
}

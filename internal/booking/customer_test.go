//go:build integration

package booking

import (
	"errors"
	"testing"
	"time"

	"KekeziHotelProject/internal/models"
	"gorm.io/gorm"
)

func TestOwnerCancellation(t *testing.T) {
	db := isolatedDB(t)
	s := NewService(db)
	in := fixture(t, db)
	stay, _, err := s.CreateTicket(in)
	check(t, err)
	if !errors.Is(s.CancelOwnBooking(stay.ID, in.UserID), ErrTransition) {
		t.Fatal("pending cancellation allowed")
	}
	check(t, db.Model(stay).Update("status", "confirmed").Error)
	for _, id := range []uint{0, in.UserID + 1} {
		if !errors.Is(s.CancelOwnBooking(stay.ID, id), gorm.ErrRecordNotFound) {
			t.Fatal("wrong owner could change stay")
		}
	}
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- s.CancelOwnBooking(stay.ID, in.UserID) }()
	}
	check(t, <-results)
	check(t, <-results)
	var count int64
	check(t, db.Model(&models.BookingEvent{}).Where("booking_id=? AND status='cancelled'", stay.ID).Count(&count).Error)
	if count != 1 {
		t.Fatal("duplicate cancellation event")
	}
	_, _, err = s.CreateTicket(in)
	check(t, err)
	if s.CanCustomerCancel(models.Booking{Status: "accepted", CheckIn: time.Now().AddDate(0, 0, -2)}) {
		t.Fatal("past cancellation allowed")
	}
}

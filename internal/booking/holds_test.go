//go:build integration

package booking

import (
	"KekeziHotelProject/internal/auth"
	"KekeziHotelProject/internal/models"
	"gorm.io/gorm"
	"testing"
	"time"
)

func TestHoldExpiry(t *testing.T) {
	db := isolatedDB(t)
	s := NewService(db)
	for _, temporary := range []bool{false, true} {
		in := fixture(t, db)
		b, _, err := s.create(in, temporary)
		check(t, err)
		if len(calendar(t, s, in).Unavailable) != 1 {
			t.Fatal("missing hold")
		}
		_, err = s.AddManualBlock(in.RoomID, in.CheckIn.Format(time.DateOnly), in.CheckOut.Format(time.DateOnly))
		requireConflict(t, err, "existing reservation")
		check(t, db.Model(b).Update("expires_at", time.Now().Add(-time.Minute)).Error)
		if len(calendar(t, s, in).Unavailable) != 0 {
			t.Fatal("elapsed hold still visible")
		}
		if s.UpdateBookingStatus(b.ID, "accepted") == nil {
			t.Fatal("expired accepted")
		}
		check(t, s.Expire())
		check(t, s.Expire())
		var events []models.BookingEvent
		check(t, db.Where("booking_id=?", b.ID).Order("id").Find(&events).Error)
		if len(events) != 2 || events[1].Status != "expired" {
			t.Fatal(events)
		}
		_, _, err = s.CreateTicket(in)
		check(t, err)
	}
}

func TestDecisionAndCapacity(t *testing.T) {
	db := isolatedDB(t)
	s := NewService(db)
	in := fixture(t, db)
	b, _, e := s.CreateTicket(in)
	check(t, e)
	if e = db.Transaction(func(tx *gorm.DB) error { return s.LockRoomForEdit(tx, in.RoomID, 1) }); e != ErrCapacity {
		t.Fatal(e)
	}
	actions := make(chan error, 2)
	for _, status := range []string{"accepted", "declined"} {
		go func() { actions <- s.UpdateBookingStatus(b.ID, status) }()
	}
	first, second := <-actions, <-actions
	if !(first == nil && second == ErrTransition || second == nil && first == ErrTransition) {
		t.Fatal(first, second)
	}
	var count int64
	check(t, db.Model(&models.BookingEvent{}).Where("booking_id=?", b.ID).Count(&count).Error)
	if count != 2 {
		t.Fatal(count)
	}
}

func TestResendCooldownAndRotation(t *testing.T) {
	db := isolatedDB(t)
	s := NewService(db)
	in := fixture(t, db)
	b, _, err := s.create(in, true)
	check(t, err)
	manager := auth.NewManager(db)
	issue := func(id uint) (token string, e error) {
		e = db.Transaction(func(tx *gorm.DB) error { var err error; token, err = manager.Issue(tx, in.UserID, id); return err })
		return
	}
	first, err := issue(b.ID)
	check(t, err)
	if _, err = issue(0); err != auth.ErrRecent {
		t.Fatal(err)
	}
	check(t, db.Model(&models.Verification{}).Where("user_id=?", in.UserID).UpdateColumn("updated_at", time.Now().Add(-2*time.Minute)).Error)
	next, err := issue(0)
	check(t, err)
	var record models.Verification
	check(t, db.First(&record, in.UserID).Error)
	if first == next || record.Digest != manager.CodeDigest(in.UserID, next) || record.BookingID != b.ID {
		t.Fatal("rotation failed")
	}
	var fresh models.Booking
	check(t, db.First(&fresh, b.ID).Error)
	if fresh.ExpiresAt.Sub(*b.ExpiresAt).Abs() > time.Millisecond {
		t.Fatal("hold extended")
	}
}

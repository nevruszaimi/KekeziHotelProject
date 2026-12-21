//go:build integration

package booking

import (
	"strings"
	"testing"
	"time"

	"KekeziHotelProject/internal/models"
	"gorm.io/gorm"
)

func TestInventoryCorrections(t *testing.T) {
	db := isolatedDB(t)
	s := NewService(db)
	t.Run("missing_owner_must_not_be_substituted", func(t *testing.T) {
		in := fixture(t, db)
		in.UserID += 10000
		if _, _, err := s.CreateTicket(in); err == nil {
			t.Error("booked for an unrelated account")
		}
		countBookings(t, db, in.RoomID, 0)
	})
	t.Run("reject_past_stay", func(t *testing.T) {
		in := fixture(t, db)
		in.CheckIn = time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
		in.CheckOut = in.CheckIn.AddDate(0, 0, 1)
		if _, _, err := s.CreateTicket(in); err == nil {
			t.Error("accepted a past stay")
		}
		countBookings(t, db, in.RoomID, 0)
	})
	t.Run("acceptance_rechecks_blocks", func(t *testing.T) {
		in := fixture(t, db)
		b, _, err := s.CreateTicket(in)
		check(t, err)
		// Simulate a pre-existing inconsistent block. Host writes now reject pending holds.
		err = db.Create(&models.AvailabilityBlock{RoomID: in.RoomID, StartDate: in.CheckIn, EndDate: in.CheckOut, Source: "manual_host"}).Error
		check(t, err)
		if err = s.UpdateBookingStatus(b.ID, "accepted"); err == nil {
			t.Error("accepted over a new block")
		}
		check(t, db.First(b, b.ID).Error)
		if b.Status != "pending" {
			t.Errorf("status became %s", b.Status)
		}
	})

	t.Run("declined_cannot_be_accepted", func(t *testing.T) {
		in := fixture(t, db)
		b, _, err := s.CreateTicket(in)
		check(t, err)
		check(t, s.UpdateBookingStatus(b.ID, "declined"))
		requireConflict(t, s.UpdateBookingStatus(b.ID, "accepted"), "only pending")
		check(t, db.First(b, b.ID).Error)
		if b.Status != "declined" {
			t.Fatal(b.Status)
		}
	})
	t.Run("zero_owner", func(t *testing.T) {
		in := fixture(t, db)
		in.UserID = 0
		if _, _, err := s.CreateTicket(in); err == nil {
			t.Fatal("accepted zero user")
		}
		countBookings(t, db, in.RoomID, 0)
	})
	for _, status := range []string{"pending", "accepted", "confirmed"} {
		t.Run("acceptance_conflict_"+status, func(t *testing.T) {
			in := fixture(t, db)
			b, _, err := s.CreateTicket(in)
			check(t, err)
			other := models.Booking{RoomID: in.RoomID, UserID: in.UserID, CheckIn: in.CheckIn, CheckOut: in.CheckOut, Status: status, TicketToken: "conflict-" + status, Guests: 1}
			check(t, db.Create(&other).Error)
			requireConflict(t, s.UpdateBookingStatus(b.ID, "accepted"), "existing reservation")
			check(t, db.First(b, b.ID).Error)
			if b.Status != "pending" {
				t.Fatal(b.Status)
			}
		})
	}
	t.Run("inclusive_block_end", func(t *testing.T) {
		in := fixture(t, db)
		_, err := s.AddManualBlock(in.RoomID, in.CheckIn.AddDate(0, 0, -2).Format(time.DateOnly), in.CheckIn.Format(time.DateOnly))
		check(t, err)
		_, _, err = s.CreateTicket(in)
		requireConflict(t, err, "blocked period")
		in.CheckIn = in.CheckIn.AddDate(0, 0, 1)
		_, _, err = s.CreateTicket(in)
		check(t, err)
	})
}

func requireConflict(t *testing.T, err error, reason string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), reason) {
		t.Fatalf("want %q, got %v", reason, err)
	}
}

// Run the first write inside a still-open outer transaction. A second
// connection must wait on that exact backend before seeing the committed data.
func afterCommit(t *testing.T, db *gorm.DB, first, second func(*Service) error) error {
	t.Helper()
	tx := db.Begin()
	check(t, tx.Error)
	defer tx.Rollback()
	var pid int
	check(t, tx.Raw("SELECT pg_backend_pid()").Scan(&pid).Error)
	check(t, first(NewService(tx)))
	done := make(chan error, 1)
	go func() { done <- second(NewService(db)) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var blocked bool
		check(t, db.Raw("SELECT EXISTS (SELECT FROM pg_stat_activity WHERE datname=current_database() AND ? = ANY(pg_blocking_pids(pid)) AND query LIKE '%rooms%FOR UPDATE%')", pid).Scan(&blocked).Error)
		if blocked {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("writer bypassed room lock: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("no waiter on room lock")
		}
		time.Sleep(20 * time.Millisecond)
	}
	check(t, tx.Commit().Error)
	return <-done
}

func TestCalendarWriters(t *testing.T) {
	db := isolatedDB(t)
	for _, op := range []string{"import_then_stay", "stay_then_import", "import_then_manual", "manual_then_import", "cancel_then_import", "import_then_accept"} {
		t.Run(op, func(t *testing.T) {
			in := fixture(t, db)
			var record *models.Booking
			create := func(s *Service) error {
				b, _, err := s.CreateTicket(in)
				if err == nil {
					record = b
				}
				return err
			}
			manual := func(s *Service) error {
				_, err := s.AddManualBlock(in.RoomID, in.CheckIn.Format(time.DateOnly), in.CheckOut.Format(time.DateOnly))
				return err
			}
			apply := func(s *Service) error {
				return s.db.Transaction(func(tx *gorm.DB) error {
					key := "bc:" + t.Name()
					return ApplyCalendar(tx, in.RoomID, "bc:", map[string]models.AvailabilityBlock{key: {RoomID: in.RoomID, Source: "booking_com", ExternalUID: key, StartDate: in.CheckIn, EndDate: in.CheckOut.AddDate(0, 0, -1)}}, nil, func([]models.AvailabilityBlock) bool { return false })
				})
			}
			var expected int64 = 1
			switch op {
			case "import_then_stay":
				requireConflict(t, afterCommit(t, db, apply, create), "blocked period")
			case "stay_then_import":
				requireConflict(t, afterCommit(t, db, create, apply), "existing reservation")
				expected = 0
			case "import_then_manual":
				requireConflict(t, afterCommit(t, db, apply, manual), "blocked period")
			case "manual_then_import":
				requireConflict(t, afterCommit(t, db, manual, apply), "blocked period")
				expected = 0
			case "cancel_then_import":
				s := NewService(db)
				check(t, create(s))
				check(t, s.UpdateBookingStatus(record.ID, "accepted"))
				check(t, afterCommit(t, db, func(s *Service) error { return s.UpdateBookingStatus(record.ID, "cancelled") }, apply))
			case "import_then_accept":
				// An existing pending hold rejects the import before host acceptance.
				s := NewService(db)
				check(t, create(s))
				requireConflict(t, apply(s), "existing reservation")
				check(t, s.UpdateBookingStatus(record.ID, "accepted"))
				expected = 0
			}
			var count int64
			check(t, db.Model(&models.AvailabilityBlock{}).Where("room_id=? AND source='booking_com'", in.RoomID).Count(&count).Error)
			if count != expected {
				t.Fatal(count)
			}
		})
	}
}

func TestInventoryWriters(t *testing.T) {
	db := isolatedDB(t)
	for _, order := range []string{"block_then_create", "create_then_block", "block_then_accept", "accept_then_block", "accept_then_create", "delete_then_accept"} {
		t.Run(order, func(t *testing.T) {
			in := fixture(t, db)
			s := NewService(db)
			var b *models.Booking
			var block *models.AvailabilityBlock
			create := func(s *Service) error {
				record, _, err := s.CreateTicket(in)
				if err == nil {
					b = record
				}
				return err
			}
			add := func(s *Service) error {
				var err error
				block, err = s.AddManualBlock(in.RoomID, in.CheckIn.Format(time.DateOnly), in.CheckOut.Format(time.DateOnly))
				return err
			}
			accept := func(s *Service) error { return s.UpdateBookingStatus(b.ID, "accepted") }
			if strings.Contains(order, "accept") {
				check(t, create(s))
			}
			wantStatus := "pending"
			var wantBlocks int64 = 1
			switch order {
			case "block_then_create":
				requireConflict(t, afterCommit(t, db, add, create), "blocked period")
				countBookings(t, db, in.RoomID, 0)
			case "create_then_block":
				requireConflict(t, afterCommit(t, db, create, add), "existing reservation")
				wantBlocks = 0
			case "block_then_accept":
				requireConflict(t, add(s), "existing reservation")
				check(t, accept(s))
				wantStatus, wantBlocks = "accepted", 0
			case "accept_then_block":
				requireConflict(t, afterCommit(t, db, accept, add), "existing reservation")
				wantStatus, wantBlocks = "accepted", 0
			case "accept_then_create":
				requireConflict(t, afterCommit(t, db, accept, create), "existing reservation")
				wantStatus, wantBlocks = "accepted", 0
			case "delete_then_accept":
				block = &models.AvailabilityBlock{RoomID: in.RoomID, StartDate: in.CheckIn, EndDate: in.CheckOut, Source: "manual_host"}
				check(t, db.Create(block).Error)
				check(t, afterCommit(t, db, func(s *Service) error { return s.DeleteBlock(block.ID) }, accept))
				wantStatus, wantBlocks = "accepted", 0
			}
			if b != nil {
				countBookings(t, db, in.RoomID, 1)
				check(t, db.First(b, b.ID).Error)
				if b.Status != wantStatus {
					t.Fatalf("got %s want %s", b.Status, wantStatus)
				}
			}
			var blocks int64
			check(t, db.Model(&models.AvailabilityBlock{}).Where("room_id = ?", in.RoomID).Count(&blocks).Error)
			if blocks != wantBlocks {
				t.Fatalf("got %d blocks want %d", blocks, wantBlocks)
			}
		})
	}
}

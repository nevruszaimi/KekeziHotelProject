//go:build integration

package booking

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"KekeziHotelProject/internal/models"
	"gorm.io/gorm"
)

func calendar(t *testing.T, s *Service, in CreateTicketInput) AvailabilityResponse {
	t.Helper()
	var room models.Room
	check(t, s.db.First(&room, in.RoomID).Error)
	r := httptest.NewRequest(http.MethodGet, "/api/rooms/"+room.Slug+"/availability", nil)
	r.SetPathValue("slug", room.Slug)
	w := httptest.NewRecorder()
	s.HandleRoomAvailability(w, r)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var a AvailabilityResponse
	check(t, json.Unmarshal(w.Body.Bytes(), &a))
	if a.Slug != room.Slug || a.Capacity != 2 || a.NightlyRate != 75 || a.Unavailable == nil {
		t.Fatalf("calendar: %+v", a)
	}
	return a
}

func countBookings(t *testing.T, db *gorm.DB, id uint, want int64) {
	t.Helper()
	var n int64
	check(t, db.Model(&models.Booking{}).Where("room_id = ?", id).Count(&n).Error)
	if n != want {
		t.Fatalf("got %d bookings, want %d", n, want)
	}
}

func TestInventory(t *testing.T) {
	db := isolatedDB(t)
	s := NewService(db)
	for _, status := range []string{"pending", "accepted", "confirmed", "declined", "cancelled"} {
		t.Run(status, func(t *testing.T) {
			in := fixture(t, db)
			b, _, err := s.CreateTicket(in)
			check(t, err)
			check(t, db.Model(b).Update("status", status).Error)
			holds := status == "accepted" || status == "confirmed" || status == "pending"
			if status != "pending" {
				ranges := calendar(t, s, in).Unavailable
				if holds {
					if len(ranges) != 1 || ranges[0] != (UnavailableRange{in.CheckIn.Format(time.DateOnly), in.CheckOut.Format(time.DateOnly), "reserved"}) {
						t.Fatalf("ranges %+v", ranges)
					}
				} else if len(ranges) != 0 {
					t.Fatal(ranges)
				}
			}
			_, _, err = s.CreateTicket(in)
			if holds {
				if err == nil || !strings.Contains(err.Error(), "overlap an existing reservation") {
					t.Fatalf("expected conflict, got %v", err)
				}
				countBookings(t, db, in.RoomID, 1)
			} else {
				check(t, err)
				countBookings(t, db, in.RoomID, 2)
			}
		})
	}
	for _, tc := range []struct {
		name       string
		start, end int
		conflict   bool
	}{
		{"checkout_at_arrival", -2, 0, false}, {"checkin_at_departure", 3, 5, false},
		{"partial_left", -1, 1, true}, {"partial_right", 2, 4, true}, {"contained", 1, 2, true}, {"surrounding", -1, 4, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := fixture(t, db)
			_, _, err := s.CreateTicket(in)
			check(t, err)
			in.CheckOut = in.CheckIn.AddDate(0, 0, tc.end)
			in.CheckIn = in.CheckIn.AddDate(0, 0, tc.start)
			_, _, err = s.CreateTicket(in)
			if tc.conflict {
				if err == nil || !strings.Contains(err.Error(), "overlap an existing reservation") {
					t.Fatalf("expected overlap, got %v", err)
				}
				countBookings(t, db, in.RoomID, 1)
			} else {
				check(t, err)
			}
		})
	}
	t.Run("manual_block", func(t *testing.T) {
		in := fixture(t, db)
		start, end := in.CheckIn.Format(time.DateOnly), in.CheckOut.Format(time.DateOnly)
		block, err := s.AddManualBlock(in.RoomID, start, end)
		check(t, err)
		ranges := calendar(t, s, in).Unavailable
		if len(ranges) != 1 || ranges[0] != (UnavailableRange{start, end, "blocked"}) {
			t.Fatal(ranges)
		}
		_, _, err = s.CreateTicket(in)
		if err == nil || !strings.Contains(err.Error(), "blocked period") {
			t.Fatalf("expected block, got %v", err)
		}
		countBookings(t, db, in.RoomID, 0)
		check(t, s.DeleteBlock(block.ID))
		_, _, err = s.CreateTicket(in)
		check(t, err)
	})
	t.Run("room_lock", func(t *testing.T) {
		in := fixture(t, db)
		tx := db.Begin()
		check(t, tx.Error)
		defer tx.Rollback()
		var pid int
		check(t, tx.Raw("SELECT pg_backend_pid() FROM rooms WHERE id = ? FOR UPDATE", in.RoomID).Scan(&pid).Error)
		results := make(chan error, 2)
		for range 2 {
			go func() { _, _, err := s.CreateTicket(in); results <- err }()
		}
		// Observe PostgreSQL's actual lock queue before releasing either writer.
		deadline := time.Now().Add(5 * time.Second)
		for {
			var waiting int
			check(t, db.Raw("SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE '%FOR UPDATE%' AND cardinality(pg_blocking_pids(pid))>0").Scan(&waiting).Error)
			if waiting == 2 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("expected two writers waiting behind session %d, got %d", pid, waiting)
			}
			time.Sleep(20 * time.Millisecond)
		}
		check(t, tx.Commit().Error)
		successes := 0
		for range 2 {
			if err := <-results; err == nil {
				successes++
			} else if !strings.Contains(err.Error(), "overlap an existing reservation") {
				t.Fatal(err)
			}
		}
		if successes != 1 {
			t.Fatalf("%d successes", successes)
		}
		countBookings(t, db, in.RoomID, 1)
	})
}

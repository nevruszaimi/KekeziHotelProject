//go:build integration

package booking

import (
	"KekeziHotelProject/internal/catalog"
	"KekeziHotelProject/internal/models"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRoomPrices(t *testing.T) {
	db := isolatedDB(t)
	s := NewService(db)
	f := fixture(t, db)
	rates := map[string][]int64{
		"standard-double-room":   {6000, 6000},
		"economy-twin-room":      {5500, 5500},
		"superior-triple-room-1": {6000, 6000, 7000},
		"superior-triple-room-2": {6000, 6000, 7000},
		"triple-room-city-view":  {6000, 6000, 7000},
		"family-suite":           {7500, 7500, 7500, 10500, 12500},
	}
	for _, room := range catalog.DefaultRooms() {
		room.Amenities = nil
		room.Images = nil
		check(t, db.Create(&room).Error)
		expected := rates[room.Slug]
		if len(expected) != room.Capacity {
			t.Fatal(room.Slug)
		}
		delete(rates, room.Slug)
		for i, nightly := range expected {
			for _, n := range []int64{1, 3} {
				q, e := s.quote(db, room, f.CheckIn, f.CheckIn.AddDate(0, 0, int(n)), i+1)
				check(t, e)
				if q.NightlyCents != nightly || q.TotalCents != nightly*n || q.Nights != n {
					t.Fatal(room.Slug, i+1, q)
				}
			}
		}
		for _, g := range []int{-1, 0, room.Capacity + 1} {
			if _, e := s.quote(db, room, f.CheckIn, f.CheckOut, g); !errors.Is(e, ErrInvalid) {
				t.Fatal(g, e)
			}
		}
	}
	if len(rates) > 0 {
		t.Fatal("missing room", rates)
	}
	var room models.Room
	check(t, db.First(&room, f.RoomID).Error)
	room.Capacity = 11
	if _, e := s.quote(db, room, f.CheckIn, f.CheckOut, 1); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	room.Capacity = 3
	if _, e := s.quote(db, room, f.CheckIn, f.CheckOut, 3); !errors.Is(e, ErrNoRate) {
		t.Fatal(e)
	}
}

func TestPriceRevalidation(t *testing.T) {
	db := isolatedDB(t)
	s := NewService(db)
	f := fixture(t, db)
	var room models.Room
	check(t, db.First(&room, f.RoomID).Error)
	quote := func(start, end string, n, want int) Quote {
		req := httptest.NewRequest("GET", fmt.Sprintf("/?check_in=%s&check_out=%s&guests=%d", start, end, n), nil)
		req.SetPathValue("slug", room.Slug)
		w := httptest.NewRecorder()
		s.HandleQuote(w, req)
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
		var q Quote
		check(t, json.Unmarshal(w.Body.Bytes(), &q))
		return q
	}
	start, end := f.CheckIn.Format(time.DateOnly), f.CheckOut.Format(time.DateOnly)
	quote(start, start, 1, 400)
	quote(end, start, 1, 400)
	quote("2000-01-01", end, 1, 400)
	quote("bad", end, 1, 400)
	quote(start, end, 0, 400)
	quote(start, end, 3, 400)
	old := quote(start, end, 2, 200)
	f.ExpectedTotalCents = &old.TotalCents
	rate := db.Model(&models.RoomOccupancyRate{}).Where("room_id=? AND guests=2", f.RoomID)
	check(t, rate.Update("nightly_rate", 60.55).Error)
	if _, _, e := s.CreateTicket(f); !errors.Is(e, ErrPriceChanged) {
		t.Fatal(e)
	}
	countBookings(t, db, f.RoomID, 0)
	fresh := quote(start, end, 2, 200)
	f.ExpectedTotalCents = &fresh.TotalCents
	b, _, err := s.CreateTicket(f)
	check(t, err)
	quote(start, end, 2, 409)
	check(t, rate.Update("nightly_rate", 95).Error)
	var saved models.Booking
	check(t, db.First(&saved, b.ID).Error)
	if *saved.NightlyCents != 6055 || *saved.TotalCents != 18165 || *saved.TotalCents != fresh.TotalCents || saved.StayPrice() != "€60.55 per night · €181.65 total" {
		t.Fatal(saved.StayPrice())
	}
}

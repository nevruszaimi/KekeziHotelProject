package booking

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"KekeziHotelProject/internal/models"
	"gorm.io/gorm"
)

type Quote struct {
	NightlyCents int64 `json:"nightly_cents"`
	Nights       int64 `json:"nights"`
	TotalCents   int64 `json:"total_cents"`
}

var ErrPriceChanged = errors.New("The price changed. Review the updated total before submitting again.")
var ErrNoRate = errors.New("No rate is available for this guest count. Please contact the hotel.")

func rateCents(db *gorm.DB, room models.Room, guests int) (int64, error) {
	if room.Capacity < 1 || room.Capacity > 10 || guests < 1 || guests > room.Capacity {
		return 0, fmt.Errorf("%w: unsupported guest count or capacity", ErrInvalid)
	}
	var rate models.RoomOccupancyRate
	err := db.Where("room_id=? AND guests=?", room.ID, guests).First(&rate).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, ErrNoRate
	}
	if err != nil {
		return 0, err
	}
	if math.IsNaN(rate.NightlyRate) || rate.NightlyRate <= 0 || rate.NightlyRate >= 1e8 {
		return 0, ErrNoRate
	}
	return int64(math.Round(rate.NightlyRate * 100)), nil
}

// Both inputs are UTC midnights representing hotel calendar dates.
func (s *Service) quote(tx *gorm.DB, room models.Room, in, out time.Time, guests int) (Quote, error) {
	if !room.IsActive {
		return Quote{}, ErrUnavailable
	}
	if !out.After(in) || s.pastCheckIn(in, time.Now()) || out.Year() > 9999 {
		return Quote{}, ErrInvalid
	}
	nightly, e := rateCents(tx, room, guests)
	if e != nil {
		return Quote{}, e
	}
	nights := (out.Unix() - in.Unix()) / 86400
	if nights < 1 || nightly > 9007199254740991/nights {
		return Quote{}, ErrInvalid
	}
	return Quote{nightly, nights, nightly * nights}, nil
}

func (s *Service) HandleQuote(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	in, a := time.Parse(time.DateOnly, q.Get("check_in"))
	out, b := time.Parse(time.DateOnly, q.Get("check_out"))
	guests, c := strconv.Atoi(q.Get("guests"))
	if a != nil || b != nil || c != nil {
		writeJSON(w, 400, map[string]string{"error": "Choose valid dates and a guest count."})
		return
	}
	var result Quote
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var room models.Room
		if e := tx.Where("slug=? AND is_active", r.PathValue("slug")).First(&room).Error; e != nil {
			return e
		}
		var e error
		result, e = s.quote(tx, room, in, out, guests)
		if e != nil {
			return e
		}
		return checkStay(tx, room.ID, in, out, 0)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		code, msg := HTTPError(err)
		writeJSON(w, code, map[string]string{"error": msg})
		return
	}
	writeJSON(w, 200, result)
}

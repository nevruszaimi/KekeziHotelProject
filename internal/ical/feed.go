package ical

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"KekeziHotelProject/internal/booking"
	"KekeziHotelProject/internal/models"
	"gorm.io/gorm"
)

var tokenFormat = regexp.MustCompile("^[A-Za-z0-9_-]{32,128}$")

func Configure(raw, legacy string) ([]RoomFeed, error) {
	bad := errors.New("invalid calendar configuration: require unique room IDs, listings, private tokens and HTTPS feeds")
	var feeds []RoomFeed
	if raw != "" {
		decoder := json.NewDecoder(strings.NewReader(raw))
		decoder.DisallowUnknownFields()
		if legacy != "" || decoder.Decode(&feeds) != nil || decoder.Decode(new(any)) != io.EOF {
			return nil, bad
		}
	} else if legacy != "" {
		for _, entry := range strings.Split(legacy, ",") {
			k, v, _ := strings.Cut(strings.TrimSpace(entry), "=")
			id, err := strconv.ParseUint(k, 10, 31)
			if err != nil {
				return nil, bad
			}
			feeds = append(feeds, RoomFeed{RoomID: uint(id), Listing: k, ICSURL: strings.TrimSpace(v)})
		}
	}
	ids := map[uint]bool{}
	used := map[string]bool{}
	for _, f := range feeds {
		if f.RoomID == 0 || f.RoomID > 2147483647 || ids[f.RoomID] || strings.TrimSpace(f.Listing) == "" || used[f.Listing] || f.Token == "" && f.ICSURL == "" {
			return nil, bad
		}
		ids[f.RoomID] = true
		used[f.Listing] = true
		if f.Token != "" {
			if !tokenFormat.MatchString(f.Token) || used[f.Token] {
				return nil, bad
			}
			used[f.Token] = true
		}
		if f.ICSURL != "" {
			u, err := url.Parse(f.ICSURL)
			if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || used[f.ICSURL] {
				return nil, bad
			}
			used[f.ICSURL] = true
		}
	}
	return feeds, nil
}

func eventID(f RoomFeed, kind string, id uint, start, end time.Time) string {
	h := hmac.New(sha256.New, []byte(f.Token))
	fmt.Fprint(h, f.RoomID, "/", kind, "/", id, "/", start.Format(time.DateOnly), "/", end.Format(time.DateOnly))
	return fmt.Sprintf("%x@kekezi.invalid", h.Sum(nil)[:20])
}

type slot struct {
	uid               string
	start, end, stamp time.Time
}

func slots(db *gorm.DB, f RoomFeed) ([]slot, error) {
	stays, err := booking.ExportStays(db, f.RoomID)
	if err != nil {
		return nil, err
	}
	var blocks []models.AvailabilityBlock
	if err = db.Where("room_id = ? AND source = ?", f.RoomID, "manual_host").Find(&blocks).Error; err != nil {
		return nil, err
	}
	var out []slot
	for _, b := range stays {
		out = append(out, slot{eventID(f, "stay", b.ID, b.CheckIn, b.CheckOut), b.CheckIn, b.CheckOut, b.UpdatedAt})
	}
	for _, b := range blocks {
		end := b.EndDate.AddDate(0, 0, 1)
		out = append(out, slot{eventID(f, "block", b.ID, b.StartDate, end), b.StartDate, end, b.UpdatedAt})
	}
	return out, nil
}

func (s *Syncer) Export(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("Referrer-Policy", "no-referrer")
	for _, f := range s.feeds {
		if f.Token == "" || subtle.ConstantTimeCompare([]byte(f.Token), []byte(r.PathValue("token"))) != 1 {
			continue
		}
		var out []slot
		err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if err := tx.Exec("SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY").Error; err != nil {
				return err
			}
			var room models.Room
			if err := tx.First(&room, f.RoomID).Error; err != nil {
				return err
			}
			var err error
			out, err = slots(tx, f)
			return err
		})
		if err != nil {
			http.Error(w, "calendar unavailable", 503)
			return
		}
		w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
		fmt.Fprint(w, "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Kekezi//Inventory//EN\r\n")
		for _, r := range out {
			fmt.Fprintf(w, "BEGIN:VEVENT\r\nUID:%s\r\nDTSTAMP:%s\r\nDTSTART;VALUE=DATE:%s\r\nDTEND;VALUE=DATE:%s\r\nSUMMARY:Unavailable\r\nEND:VEVENT\r\n", r.uid, r.stamp.UTC().Format("20060102T150405Z"), r.start.Format("20060102"), r.end.Format("20060102"))
		}
		fmt.Fprint(w, "END:VCALENDAR\r\n")
		return
	}
	http.NotFound(w, r)
}

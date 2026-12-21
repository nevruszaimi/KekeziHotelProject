package ical

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"KekeziHotelProject/internal/booking"
	"KekeziHotelProject/internal/models"
	"gorm.io/gorm"
)

type RoomFeed struct {
	RoomID                 uint
	Listing, ICSURL, Token string
}
type Status struct {
	RoomID                                uint
	Listing, LastSuccess, Problem, Review string
	Missing                               []string
	Import, Export                        bool
}
type Syncer struct {
	db     *gorm.DB
	client *http.Client
	feeds  []RoomFeed
	mu     sync.Mutex
	status map[uint]Status
}

func NewSyncer(db *gorm.DB, feeds []RoomFeed) *Syncer {
	s := &Syncer{db: db, feeds: feeds, status: map[uint]Status{}, client: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	for _, f := range feeds {
		s.status[f.RoomID] = Status{RoomID: f.RoomID, Listing: f.Listing, Import: f.ICSURL != "", Export: f.Token != ""}
	}
	return s
}

func (s *Syncer) Status() []Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Status
	for _, f := range s.feeds {
		out = append(out, s.status[f.RoomID])
	}
	return out
}

func (s *Syncer) Start(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for {
		for _, f := range s.feeds {
			if f.ICSURL != "" {
				s.Sync(ctx, f.RoomID, "")
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func digest(v string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(v))) }

func (s *Syncer) Sync(ctx context.Context, id uint, approval string) error {
	for _, f := range s.feeds {
		if f.RoomID != id || f.ICSURL == "" {
			continue
		}
		s.mu.Lock()
		st := s.status[id]
		s.mu.Unlock()
		st.Problem = ""
		st.Review = ""
		st.Missing = nil
		err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			// Serialize fetches across processes without blocking direct bookings during HTTP.
			var acquired bool
			if err := tx.Raw("SELECT pg_try_advisory_xact_lock(82745, ?)", id).Scan(&acquired).Error; err != nil {
				return err
			}
			if !acquired {
				return busy
			}
			req, err := http.NewRequestWithContext(ctx, "GET", f.ICSURL, nil)
			if err != nil {
				return invalid
			}
			resp, err := s.client.Do(req)
			if err != nil {
				st.Problem = "feed unreachable"
				return invalid
			}
			defer resp.Body.Close()
			if resp.StatusCode != 200 || resp.Header.Get("Content-Range") != "" {
				st.Problem = fmt.Sprintf("feed HTTP %d or partial response", resp.StatusCode)
				return invalid
			}
			const limit = 4 << 20
			raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
			if err != nil || len(raw) > limit {
				return invalid
			}
			events, err := parse(string(raw))
			if err != nil {
				return err
			}
			prefix := fmt.Sprintf("bc:%d:%s:", id, digest(f.Listing))
			incoming := map[string]models.AvailabilityBlock{}
			cancelled := map[string]bool{}
			var echoes map[string]slot
			for uid, e := range events {
				if strings.HasSuffix(uid, "@kekezi.invalid") {
					if echoes == nil {
						rows, err := slots(tx, f)
						if err != nil {
							return err
						}
						echoes = map[string]slot{}
						for _, r := range rows {
							echoes[r.uid] = r
						}
					}
					// Never turn delayed echoes of cancelled direct stays into external reservations.
					if row, ok := echoes[uid]; ok && !e.cancelled && (!row.start.Equal(e.start) || !row.end.Equal(e.end)) {
						return invalid
					}
					continue
				}
				key := prefix + digest(uid)
				if e.cancelled {
					cancelled[key] = true
					continue
				}
				incoming[key] = models.AvailabilityBlock{RoomID: id, Source: "booking_com", ExternalUID: key, StartDate: e.start, EndDate: e.end.AddDate(0, 0, -1)}
			}
			return booking.ApplyCalendar(tx, id, prefix, incoming, cancelled, func(rows []models.AvailabilityBlock) bool {
				var review strings.Builder
				for _, row := range rows {
					span := row.StartDate.Format(time.DateOnly) + " through " + row.EndDate.Format(time.DateOnly)
					fmt.Fprintln(&review, row.ID, row.ExternalUID, span)
					st.Missing = append(st.Missing, span)
				}
				key := digest(review.String())
				if key == approval {
					st.Missing = nil
					return true
				}
				st.Review = key
				return false
			})
		})
		if errors.Is(err, busy) {
			return err
		}
		if err == nil {
			st.LastSuccess = time.Now().UTC().Format(time.RFC3339)
		} else if st.Problem == "" {
			switch {
			case st.Review != "":
				st.Problem = "Missing events. Verify these dates on Booking.com before releasing them."
			case errors.Is(err, invalid), errors.Is(err, booking.ErrConflict), errors.Is(err, booking.ErrBlocked):
				st.Problem = err.Error()
			default:
				st.Problem = "Database or synchronization failure"
			}
		}
		s.mu.Lock()
		s.status[id] = st
		s.mu.Unlock()
		if err != nil {
			return errors.New(st.Problem)
		}
		return nil
	}
	return errors.New("import disabled")
}

var busy = errors.New("synchronization already running")

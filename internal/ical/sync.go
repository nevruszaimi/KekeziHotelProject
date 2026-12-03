package ical

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"KekeziHotelProject/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type RoomFeed struct {
	RoomID uint
	ICSURL string
}

type Syncer struct {
	db       *gorm.DB
	client   *http.Client
	feeds    []RoomFeed
	interval time.Duration
	location *time.Location
}

func NewSyncer(db *gorm.DB, feeds []RoomFeed, interval time.Duration) *Syncer {
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	loc, err := time.LoadLocation("Europe/Tirane")
	if err != nil {
		loc = time.UTC
	}
	return &Syncer{
		db: db,
		client: &http.Client{
			Timeout: 15 * time.Second,
		},
		feeds:    feeds,
		interval: interval,
		location: loc,
	}
}

func (s *Syncer) Start(ctx context.Context, onError func(error)) {
	s.SyncAll(ctx, onError)

	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.SyncAll(ctx, onError)
		}
	}
}

func (s *Syncer) SyncAll(ctx context.Context, onError func(error)) {
	for _, feed := range s.feeds {
		if strings.TrimSpace(feed.ICSURL) == "" || feed.RoomID == 0 {
			continue
		}
		if err := s.SyncRoomFeed(ctx, feed); err != nil && onError != nil {
			onError(err)
		}
	}
}

func (s *Syncer) SyncRoomFeed(ctx context.Context, feed RoomFeed) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feed.ICSURL, nil)
	if err != nil {
		return fmt.Errorf("build ical request for room %d: %w", feed.RoomID, err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("fetch ical for room %d: %w", feed.RoomID, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("ical status %d for room %d", resp.StatusCode, feed.RoomID)
	}

	blocks, err := s.parseBlocks(resp.Body, feed.RoomID)
	if err != nil {
		return fmt.Errorf("parse ical for room %d: %w", feed.RoomID, err)
	}

	for _, blk := range blocks {
		if err := s.db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "external_uid"}},
			DoUpdates: clause.AssignmentColumns([]string{"start_date", "end_date", "updated_at"}),
		}).Create(&blk).Error; err != nil {
			return fmt.Errorf("upsert block for room %d: %w", feed.RoomID, err)
		}
	}

	return nil
}

func (s *Syncer) parseBlocks(r io.Reader, roomID uint) ([]models.AvailabilityBlock, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var lines []string

	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			if len(lines) > 0 {
				lines[len(lines)-1] += strings.TrimLeft(line, " \t")
			}
			continue
		}
		lines = append(lines, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	var blocks []models.AvailabilityBlock
	inEvent := false
	var uid string
	var dtStart, dtEnd time.Time
	var hasStart, hasEnd bool

	for _, rawLine := range lines {
		switch {
		case rawLine == "BEGIN:VEVENT":
			inEvent = true
			uid = ""
			dtStart = time.Time{}
			dtEnd = time.Time{}
			hasStart = false
			hasEnd = false
		case rawLine == "END:VEVENT":
			if inEvent && hasStart && hasEnd && dtEnd.After(dtStart) {
				if strings.TrimSpace(uid) == "" {
					uid = fmt.Sprintf("booking-%d-%s-%s", roomID, dtStart.Format("20060102"), dtEnd.Format("20060102"))
				}
				blocks = append(blocks, models.AvailabilityBlock{
					RoomID:      roomID,
					StartDate:   dtStart,
					EndDate:     dtEnd,
					Source:      "booking_com",
					ExternalUID: uid,
				})
			}
			inEvent = false
		case inEvent:
			colonIdx := strings.IndexByte(rawLine, ':')
			if colonIdx <= 0 {
				continue
			}
			propSpec := rawLine[:colonIdx]
			val := strings.TrimSpace(rawLine[colonIdx+1:])
			propName := propSpec
			if semiIdx := strings.IndexByte(propSpec, ';'); semiIdx > 0 {
				propName = propSpec[:semiIdx]
			}
			propName = strings.ToUpper(strings.TrimSpace(propName))

			switch propName {
			case "UID":
				uid = val
			case "DTSTART":
				if parsed, ok := s.parseICSDate(val); ok {
					dtStart = parsed
					hasStart = true
				}
			case "DTEND":
				if parsed, ok := s.parseICSDate(val); ok {
					dtEnd = parsed
					hasEnd = true
				}
			}
		}
	}

	return blocks, nil
}

func (s *Syncer) parseICSDate(raw string) (time.Time, bool) {
	cleaned := strings.TrimSpace(raw)
	if len(cleaned) == 8 {
		t, err := time.ParseInLocation("20060102", cleaned, s.location)
		if err != nil {
			return time.Time{}, false
		}
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, s.location), true
	}

	layouts := []string{
		"20060102T150405Z",
		"20060102T150405",
	}
	for _, layout := range layouts {
		if strings.HasSuffix(layout, "Z") {
			if t, err := time.Parse(layout, cleaned); err == nil {
				inLoc := t.In(s.location)
				return time.Date(inLoc.Year(), inLoc.Month(), inLoc.Day(), 0, 0, 0, 0, s.location), true
			}
		} else {
			if t, err := time.ParseInLocation(layout, cleaned, s.location); err == nil {
				return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, s.location), true
			}
		}
	}

	return time.Time{}, false
}

package booking

import (
	"testing"
	"time"
)

func TestHotelMidnight(t *testing.T) {
	s := NewService(nil)
	for _, tc := range []struct {
		month   time.Month
		hourUTC int
	}{{time.January, 23}, {time.July, 22}} {
		t.Run(tc.month.String(), func(t *testing.T) {
			checkIn := time.Date(2027, tc.month, 10, 0, 0, 0, 0, time.UTC)
			midnight := checkIn.Add(time.Duration(tc.hourUTC) * time.Hour)
			if s.pastCheckIn(checkIn, midnight.Add(-time.Second)) {
				t.Error("today rejected before local midnight")
			}
			if !s.pastCheckIn(checkIn, midnight) {
				t.Error("yesterday allowed at local midnight")
			}
			if s.pastCheckIn(checkIn.AddDate(0, 0, 1), midnight) {
				t.Error("new hotel day rejected")
			}
		})
	}
}

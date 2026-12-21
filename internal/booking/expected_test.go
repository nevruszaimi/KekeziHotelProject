//go:build integration

package booking

import (
	"testing"
	"time"
)

func TestExpectedCorrections(t *testing.T) {
	db := isolatedDB(t)
	s := NewService(db)
	t.Run("calendar_matches_pending_hold", func(t *testing.T) {
		in := fixture(t, db)
		_, _, err := s.CreateTicket(in)
		check(t, err)
		ranges := calendar(t, s, in).Unavailable
		if len(ranges) != 1 || ranges[0].StartDate != in.CheckIn.Format(time.DateOnly) || ranges[0].EndDate != in.CheckOut.Format(time.DateOnly) {
			t.Errorf("pending stay blocks creation but calendar shows %+v", ranges)
		}
	})
}

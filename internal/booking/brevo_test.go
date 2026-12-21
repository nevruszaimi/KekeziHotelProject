//go:build integration

package booking

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"KekeziHotelProject/internal/models"
)

type brevoStub func(*http.Request) (*http.Response, error)

func (f brevoStub) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestBrevoReservationRetry(t *testing.T) {
	db := isolatedDB(t)
	s := NewService(db)
	in := fixture(t, db)
	check(t, db.Model(&models.User{}).Where("id=?", in.UserID).Updates(map[string]any{"role": "customer", "verified_at": time.Now()}).Error)
	var owner models.User
	check(t, db.First(&owner, in.UserID).Error)
	in.GuestEmail = "unverified@example.test"
	b, _, err := s.CreateTicket(in)
	check(t, err)
	for k, v := range map[string]string{"BREVO_API_KEY": "mock-only", "SMTP_FROM": "sender@example.test", "SMTP_FROM_NAME": "", "SMTP_ADDR": "", "PUBLIC_URL": "https://hotel.example"} {
		t.Setenv(k, v)
	}
	var keys []string
	previous := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = previous })
	http.DefaultTransport = brevoStub(func(r *http.Request) (*http.Response, error) {
		var payload struct {
			Headers map[string]string
			To      []struct{ Email string }
		}
		if json.NewDecoder(r.Body).Decode(&payload) != nil || len(payload.To) != 1 || payload.To[0].Email != owner.Email {
			t.Fatal("unexpected envelope")
		}
		keys = append(keys, payload.Headers["idempotencyKey"])
		status := 503
		if len(keys) == 2 {
			status = 201
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})
	dispatch := func(want bool) {
		t.Helper()
		ok, e := s.dispatchMail()
		check(t, e)
		if ok != want {
			t.Fatal("unexpected queue claim")
		}
	}
	// Use the database clock for eligibility so host/container clock skew
	// cannot affect which queued event is ready.
	due := func(attempts int) {
		result := db.Exec("UPDATE reservation_mails SET next_attempt=now()-interval '1 minute' WHERE attempts=?", attempts)
		check(t, result.Error)
		if result.RowsAffected != 1 {
			t.Fatal("expected one queued email")
		}
	}
	due(0)
	dispatch(true)
	var job models.ReservationMail
	check(t, db.First(&job).Error)
	if job.Attempts != 1 || !job.NextAttempt.After(time.Now()) {
		t.Fatal("missing retry delay")
	}
	dispatch(false)
	due(1)
	dispatch(true)
	dispatch(false)
	if len(keys) != 2 || keys[0] == "" || keys[0] != keys[1] {
		t.Fatal("retry identity changed")
	}
	check(t, s.UpdateBookingStatus(b.ID, "accepted"))
	due(0)
	dispatch(true)
	check(t, s.UpdateBookingStatus(b.ID, "cancelled"))
	due(1)
	dispatch(true) // discard the obsolete acceptance retry
	if len(keys) != 3 {
		t.Fatal("obsolete retry was sent")
	}
}

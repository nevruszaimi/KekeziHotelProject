//go:build integration

package booking

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"KekeziHotelProject/internal/auth"
	"KekeziHotelProject/internal/models"
)

func TestReservationHTTP(t *testing.T) {
	db := isolatedDB(t)
	s := NewService(db)
	t.Setenv("HOST_EMAIL", "host@example.test")
	t.Setenv("SESSION_SECRET", "isolated-test-secret")
	handle := s.HandleCreateReservationWithAuth(auth.NewManager(db))
	in := fixture(t, db)
	var room models.Room
	check(t, db.First(&room, in.RoomID).Error)
	payload := CreateReservationRequest{Slug: room.Slug, CheckIn: in.CheckIn.Format(time.DateOnly), CheckOut: in.CheckOut.Format(time.DateOnly), Guests: 2, GuestEmail: "guest@example.test", GuestName: "Guest"}
	post := func(want int, session string) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(payload)
		check(t, err)
		r := httptest.NewRequest("POST", "/api/reservations", bytes.NewReader(body))
		if session != "" {
			r.Header.Set("Cookie", session)
		}
		w := httptest.NewRecorder()
		handle(w, r)
		if w.Code != want {
			t.Fatalf("got %d want %d: %s", w.Code, want, w.Body)
		}
		return w
	}
	challenge := func(code int, flag string) {
		t.Helper()
		var data map[string]any
		check(t, json.Unmarshal(post(code, "").Body.Bytes(), &data))
		if data[flag] != true || data["account_exists"] != nil {
			t.Fatal(data)
		}
	}
	challenge(422, "needs_account_setup")
	payload.Password = "wrong-password"
	challenge(401, "requires_password")
	payload.Password = "test-password"
	payload.ConfirmPassword = payload.Password
	t.Setenv("BREVO_API_KEY", "")
	t.Setenv("SMTP_ADDR", "")
	payload.GuestPhone = "invalid"
	post(400, "")
	payload.GuestPhone = "+355 69 000 0000"
	if !bytes.Contains(post(503, "").Body.Bytes(), []byte("Email verification unavailable.")) {
		t.Fatal("wrong SMTP configuration error")
	}
	payload.GuestPhone = ""
	// The unverified signup flow runs against a local SMTP receiver in smoke.mjs.
	guest, err := auth.NewManager(db).RegisterCustomer(payload.GuestName, payload.GuestEmail, "+355 69 000 0000", payload.Password)
	check(t, err)
	check(t, db.Model(guest).Update("verified_at", time.Now()).Error)
	w := post(201, "")
	var response struct {
		ID     uint
		Token  string `json:"ticket_token"`
		URL    string `json:"ticket_url"`
		Status string
	}
	check(t, json.Unmarshal(w.Body.Bytes(), &response))
	if response.ID == 0 || response.Token == "" || response.URL != "/ticket/"+response.Token || response.Status != "pending" {
		t.Fatal(response)
	}
	b, rm, err := s.GetBookingByTicketToken(response.Token)
	check(t, err)
	if b.GuestPhone != guest.Phone {
		t.Fatal("missing account phone")
	}
	if b.ID != response.ID || b.User.Email != payload.GuestEmail || rm.ID != room.ID || b.Guests != 2 || b.CheckIn.Format(time.DateOnly) != payload.CheckIn || b.CheckOut.Format(time.DateOnly) != payload.CheckOut {
		t.Fatal("ticket does not match reservation")
	}
	cookie := w.Result().Cookies()
	if len(cookie) == 0 || cookie[0].Name != auth.SessionCookieName {
		t.Fatal("missing session")
	}
	session := cookie[0].Name + "=" + cookie[0].Value
	payload.Password, payload.ConfirmPassword = "", ""
	challenge(422, "needs_account_setup")
	payload.Password = "wrong-password"
	challenge(401, "requires_password")
	payload.Password = "test-password"
	post(409, "")
	payload.Password = ""
	post(409, session)
	payload.Guests = 3
	post(400, session)
	payload.Guests = 2
	payload.CheckOut = payload.CheckIn
	post(400, session)
	payload.CheckIn = "invalid"
	post(400, session)
	countBookings(t, db, in.RoomID, 1)
	payload.CheckIn = in.CheckOut.Format(time.DateOnly)
	payload.CheckOut = in.CheckOut.AddDate(0, 0, 1).Format(time.DateOnly)
	post(201, session)
	countBookings(t, db, in.RoomID, 2)
}

func TestHostActions(t *testing.T) {
	db := isolatedDB(t)
	s := NewService(db)
	for _, status := range []string{"accepted", "declined", "cancelled"} {
		t.Run(status, func(t *testing.T) {
			in := fixture(t, db)
			b, _, err := s.CreateTicket(in)
			check(t, err)
			if status == "cancelled" {
				check(t, s.UpdateBookingStatus(b.ID, "accepted"))
			}
			check(t, s.UpdateBookingStatus(b.ID, status))
			check(t, db.First(b, b.ID).Error)
			if b.Status != status {
				t.Fatal(b.Status)
			}
		})
	}
}

//go:build integration

package booking_test

import (
	"KekeziHotelProject/internal/booking"
	"KekeziHotelProject/internal/ical"
	"KekeziHotelProject/internal/models"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func TestCalendarRoundTrip(t *testing.T) {
	db := booking.CalendarDatabase(t)
	in := booking.CalendarFixture(t, db)
	in.Notes = "private"
	s := booking.NewService(db)
	var raw string
	var response atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, response.Load()) }))
	defer server.Close()
	f := ical.RoomFeed{RoomID: in.RoomID, Listing: "unit", ICSURL: server.URL, Token: strings.Repeat("x", 40)}
	syncer := ical.NewSyncer(db, []ical.RoomFeed{f})
	run := func(review string) error {
		response.Store(raw)
		return syncer.Sync(context.Background(), in.RoomID, review)
	}
	wrap := func(events string) string { return "BEGIN:VCALENDAR\nVERSION:2.0\n" + events + "END:VCALENDAR\n" }
	event := "BEGIN:VEVENT\nUID:first\nDTSTART;VALUE=DATE:" + in.CheckIn.Format("20060102") + "\nDTEND;VALUE=DATE:" + in.CheckOut.Format("20060102") + "\nEND:VEVENT\n"
	raw = wrap(event + event)
	check(t, run(""))
	check(t, run(""))
	count := func(n int64) {
		t.Helper()
		var got int64
		check(t, db.Model(&models.AvailabilityBlock{}).Where("room_id=?", in.RoomID).Count(&got).Error)
		if got != n {
			t.Fatalf("%d blocks want %d", got, n)
		}
	}
	count(1)
	if syncer.Status()[0].LastSuccess == "" {
		t.Fatal("no success")
	}
	var block models.AvailabilityBlock
	check(t, db.First(&block).Error)
	if block.EndDate.Format(time.DateOnly) != in.CheckOut.AddDate(0, 0, -1).Format(time.DateOnly) {
		t.Fatal(block)
	}
	if s.DeleteBlock(block.ID) == nil {
		t.Fatal("host deleted external block")
	}
	_, _, err := s.CreateTicket(in)
	if err != booking.ErrBlocked {
		t.Fatal(err)
	}
	for _, broken := range []string{"", raw[:len(raw)-15], wrap(strings.Replace(event, "UID:first", "UID:", 1)), wrap("")} {
		raw = broken
		if run("") == nil {
			t.Fatal("partial data accepted")
		}
		count(1)
	}
	review := syncer.Status()[0].Review
	if review == "" {
		t.Fatal("missing deletion review")
	}
	if run("obsolete") == nil {
		t.Fatal("removed without matching review")
	}
	count(1)
	check(t, run(review))
	count(0)
	raw = wrap(event)
	check(t, run(""))
	// Reimport creates a new row. A date change must update that row in place.
	block = models.AvailabilityBlock{}
	check(t, db.Where("room_id = ?", in.RoomID).First(&block).Error)
	moved := strings.Replace(event, in.CheckOut.Format("20060102"), in.CheckOut.AddDate(0, 0, 1).Format("20060102"), 1)
	raw = wrap(moved)
	check(t, run(""))
	count(1)
	var updated models.AvailabilityBlock
	check(t, db.First(&updated, block.ID).Error)
	if !updated.EndDate.Equal(in.CheckOut) {
		t.Fatal("event not updated")
	}
	raw = wrap("BEGIN:VEVENT\nUID:first\nSTATUS:CANCELLED\nEND:VEVENT\n")
	check(t, run(""))
	count(0)
	b, _, err := s.CreateTicket(in)
	check(t, err)
	if b.GuestNotes != "private" {
		t.Fatal("notes lost")
	}
	raw = wrap(event)
	if run("") == nil {
		t.Fatal("conflict missed")
	}
	count(0)
	export := func(token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/", nil)
		r.SetPathValue("token", token)
		w := httptest.NewRecorder()
		syncer.Export(w, r)
		return w
	}
	if export("bad").Code != 404 {
		t.Fatal("public calendar")
	}
	w := export(f.Token)
	text := w.Body.String()
	if w.Code != 200 || strings.Count(text, "BEGIN:VEVENT") != 1 || strings.Contains(text, "private") || strings.Contains(text, b.TicketToken) || strings.Contains(text, f.Token) {
		t.Fatal("export incorrect")
	}
	raw = text
	check(t, run(""))
	count(0)
	check(t, s.UpdateBookingStatus(b.ID, "accepted"))
	check(t, s.UpdateBookingStatus(b.ID, "cancelled"))
	if strings.Contains(export(f.Token).Body.String(), "BEGIN:VEVENT") {
		t.Fatal("cancelled stay exported")
	}
	_, err = s.AddManualBlock(in.RoomID, in.CheckIn.Format(time.DateOnly), in.CheckIn.Format(time.DateOnly))
	check(t, err)
	raw = wrap(event)
	if run("") == nil {
		t.Fatal("manual conflict missed")
	}
	count(1)
}

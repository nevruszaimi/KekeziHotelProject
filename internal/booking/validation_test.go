package booking

import (
	"testing"
	"time"
)

func TestCreateTicketValidation(t *testing.T) {
	start := time.Date(2099, 7, 10, 0, 0, 0, 0, time.UTC)
	for name, change := range map[string]func(*CreateTicketInput){
		"missing_room":   func(in *CreateTicketInput) { in.RoomID = 0 },
		"zero_guests":    func(in *CreateTicketInput) { in.Guests = 0 },
		"blank_name":     func(in *CreateTicketInput) { in.GuestName = " " },
		"same_day":       func(in *CreateTicketInput) { in.CheckOut = start },
		"reversed_dates": func(in *CreateTicketInput) { in.CheckOut = start.AddDate(0, 0, -1) },
	} {
		t.Run(name, func(t *testing.T) {
			in := CreateTicketInput{RoomID: 1, UserID: 1, Guests: 1, GuestName: "Test", CheckIn: start, CheckOut: start.AddDate(0, 0, 1)}
			change(&in)
			// Invalid input should be rejected before opening a transaction.
			b, token, err := NewService(nil).CreateTicket(in)
			if err == nil || b != nil || token != "" {
				t.Fatalf("unexpected result: %v %q %v", b, token, err)
			}
		})
	}
}

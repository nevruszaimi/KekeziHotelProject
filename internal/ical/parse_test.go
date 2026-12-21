package ical

import (
	"strings"
	"testing"
	"time"
)

func TestCalendarParsing(t *testing.T) {
	raw := "BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VEVENT\nUID:ab\n c\nDTSTART:20270710T223000Z\nDTEND;TZID=Europe/Tirane:20270712T100000\nEND:VEVENT\nEND:VCALENDAR"
	events, err := parse(raw)
	if err != nil || events["abc"].start.Format(time.DateOnly) != "2027-07-11" || events["abc"].end.Format(time.DateOnly) != "2027-07-12" {
		t.Fatal(events, err)
	}
	for _, line := range []string{"RRULE:FREQ=WEEKLY", "DTEND:20270714", "BEGIN:VALARM"} {
		if _, err := parse(strings.Replace(raw, "UID:ab", line+"\nUID:ab", 1)); err == nil {
			t.Error(line)
		}
	}
	for _, v := range []string{
		"[{}]",
		`[{"RoomID":1,"Listing":"A","Token":"short"}]`,
		`[{"RoomID":1,"Listing":"A","ICSURL":"invalid"}]`,
		`[{"RoomID":1,"Listing":"A","token":"ABCDEFGHIJKLMNOPQRSTUVWXYZ123456"},{"RoomID":1,"Listing":"B","Token":"123456ABCDEFGHIJKLMNOPQRSTUVWXYZ"}]`,
	} {
		if _, err := Configure(v, ""); err == nil {
			t.Error("invalid config accepted")
		}
	}
	if f, err := Configure("", ""); err != nil || len(f) != 0 {
		t.Fatal("must default off")
	}
	if _, err := Configure("[{}]", ""); err == nil {
		t.Fatal("invalid mapping")
	}
}

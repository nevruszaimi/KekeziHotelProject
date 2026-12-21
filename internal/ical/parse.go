package ical

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

type event struct {
	start, end time.Time
	cancelled  bool
}

var invalid = errors.New("invalid, incomplete or unsupported calendar; previous inventory retained")

// Convert the source's exclusive DTEND to the hotel's exclusive checkout date.
// A timed checkout on a later calendar day releases that night.
func date(key, value string, hotel *time.Location) (time.Time, error) {
	loc := hotel
	for _, p := range strings.Split(key, ";")[1:] {
		if strings.HasPrefix(p, "TZID=") {
			var err error
			loc, err = time.LoadLocation(strings.Trim(strings.TrimPrefix(p, "TZID="), "\""))
			if err != nil {
				return time.Time{}, invalid
			}
		} else if p != "VALUE=DATE" && p != "VALUE=DATE-TIME" {
			return time.Time{}, invalid
		}
	}
	layout := "20060102T150405"
	if strings.Contains(key, "VALUE=DATE-TIME") && len(value) == 8 || strings.HasSuffix(key, "VALUE=DATE") && len(value) != 8 {
		return time.Time{}, invalid
	}
	if len(value) == 8 {
		layout = "20060102"
		loc = hotel
	} else if strings.HasSuffix(value, "Z") {
		layout += "Z"
		loc = time.UTC
	}
	d, err := time.ParseInLocation(layout, value, loc)
	if err != nil {
		return time.Time{}, invalid
	}
	d = d.In(hotel)
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC), nil
}

func parse(raw string) (map[string]event, error) {
	loc, err := time.LoadLocation("Europe/Tirane")
	if err != nil {
		return nil, invalid
	}
	lines := strings.Split(strings.NewReplacer("\n ", "", "\n\t", "").Replace(strings.ReplaceAll(strings.TrimSpace(raw), "\r\n", "\n")), "\n")
	if len(lines) < 3 || lines[0] != "BEGIN:VCALENDAR" || lines[len(lines)-1] != "END:VCALENDAR" {
		return nil, invalid
	}
	out := map[string]event{}
	var fields map[string]string
	var e event
	version := false
	var zone, period string
	for _, line := range lines[1 : len(lines)-1] {
		if line == "" {
			continue
		}
		key, v, ok := strings.Cut(line, ":")
		if !ok {
			return nil, invalid
		}
		k, _, _ := strings.Cut(key, ";")
		k = strings.ToUpper(k)
		if zone != "" {
			switch {
			case line == "END:VTIMEZONE" && period == "":
				zone = ""
			case (line == "BEGIN:STANDARD" || line == "BEGIN:DAYLIGHT") && period == "":
				period = v
			case k == "END" && v == period && period != "":
				period = ""
			case k == "BEGIN" || k == "END":
				return nil, invalid
			}
			continue
		}
		switch {
		case line == "BEGIN:VTIMEZONE" && fields == nil:
			zone = "VTIMEZONE"
		case line == "BEGIN:VEVENT" && fields == nil:
			fields = map[string]string{}
			e = event{}
		case line == "END:VEVENT" && fields != nil:
			uid := strings.TrimSpace(fields["UID"])
			if uid == "" || (!e.cancelled && (e.start.IsZero() || !e.end.After(e.start) || (len(fields["DTSTART"]) == 8) != (len(fields["DTEND"]) == 8))) {
				return nil, invalid
			}
			if prev, ok := out[uid]; ok && prev != e {
				return nil, invalid
			}
			out[uid] = e
			fields = nil
		case k == "BEGIN" || k == "END" || k == "RRULE" || k == "EXDATE" || k == "RDATE" || k == "RECURRENCE-ID":
			return nil, invalid
		case fields == nil:
			if line == "VERSION:2.0" {
				version = true
			}
			if k == "METHOD" && v != "PUBLISH" {
				return nil, invalid
			}
			if k == "UID" || k == "DTSTART" || k == "DTEND" {
				return nil, invalid
			}
		default:
			if k != "UID" && k != "STATUS" && k != "DTSTART" && k != "DTEND" {
				continue
			}
			if _, exists := fields[k]; exists {
				return nil, invalid
			}
			fields[k] = v
			switch k {
			case "STATUS":
				e.cancelled = strings.EqualFold(v, "CANCELLED")
			case "DTSTART":
				e.start, err = date(key, v, loc)
			case "DTEND":
				e.end, err = date(key, v, loc)
			}
			if err != nil {
				return nil, invalid
			}
		}
	}
	if zone != "" || fields != nil || !version {
		return nil, invalid
	}
	if len(out) > 5000 {
		return nil, fmt.Errorf("calendar exceeds 5000 events")
	}
	return out, nil
}

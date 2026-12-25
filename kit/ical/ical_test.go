package ical

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

var berlin, _ = time.LoadLocation("Europe/Berlin")

func day(s string) time.Time { t, _ := time.ParseInLocation(time.DateOnly, s, berlin); return t }

// cal is a calendar with these events, each a list of lines.
func cal(more string, events ...string) []byte {
	s := "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:-//x//y\nX-WR-CALNAME:Ida privat\n" + more
	for i, e := range events {
		if !strings.Contains(e, "UID:") {
			e = fmt.Sprintf("UID:e%d\n", i) + e
		}
		s += "BEGIN:VEVENT\nDTSTAMP:20261201T080000Z\n" + strings.TrimSpace(e) + "\nEND:VEVENT\n"
	}
	return []byte(strings.ReplaceAll(s+"END:VCALENDAR\n", "\n", "\r\n"))
}

// on is what is on in these days, one line each: when, and how it shows.
func on(t *testing.T, data []byte, from, to string) string {
	t.Helper()
	f, err := Read(t.Context(), data, day(from), day(to), berlin)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range f.Events {
		s := e.Start.In(berlin).Format("0102 15:04") + "-" + e.End.In(berlin).Format("0102 15:04")
		if e.Day {
			s = e.Start.In(berlin).Format("0102") + "-" + e.End.In(berlin).Format("0102")
		}
		out = append(out, strings.TrimSpace(s+" "+e.Shown))
	}
	return strings.Join(out, ", ")
}

func TestRead(t *testing.T) {
	const windows = "BEGIN:VTIMEZONE\nTZID:Customized Time Zone\nBEGIN:STANDARD\nDTSTART:16010101T030000\nTZOFFSETFROM:+0200\nTZOFFSETTO:+0100\nEND:STANDARD\nBEGIN:DAYLIGHT\nDTSTART:16010101T020000\nTZOFFSETFROM:+0100\nTZOFFSETTO:+0200\nEND:DAYLIGHT\nEND:VTIMEZONE\n"
	for _, x := range []struct{ name, more, event, from, to, want string }{
		{"one meeting", "", "DTSTART:20261210T130000Z\nDTEND:20261210T140000Z\nTRANSP:OPAQUE", "2026-12-10", "2026-12-11", "1210 14:00-1210 15:00 busy"},
		{"not in these days", "", "DTSTART:20261210T130000Z\nDTEND:20261210T140000Z", "2026-12-11", "2026-12-12", ""},
		{"began before", "", "DTSTART:20261209T220000Z\nDTEND:20261210T070000Z", "2026-12-10", "2026-12-11", "1209 23:00-1210 08:00"},
		{"every week, over the change of the clocks", "", "DTSTART;TZID=Europe/Berlin:20260914T090000\nDTEND;TZID=Europe/Berlin:20260914T100000\nRRULE:FREQ=WEEKLY;BYDAY=MO", "2026-10-19", "2026-11-03", "1019 09:00-1019 10:00, 1026 09:00-1026 10:00, 1102 09:00-1102 10:00"},
		{"until a day, that day too", "", "DTSTART;TZID=Europe/Berlin:20261201T090000\nDURATION:PT30M\nRRULE:FREQ=DAILY;UNTIL=20261203", "2026-12-02", "2026-12-10", "1202 09:00-1202 09:30, 1203 09:00-1203 09:30"},
		{"three times, one of them called off", "", "DTSTART;TZID=Europe/Berlin:20261201T090000\nDTEND;TZID=Europe/Berlin:20261201T100000\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE;TZID=Europe/Berlin:20261202T090000", "2026-12-01", "2026-12-10", "1201 09:00-1201 10:00, 1203 09:00-1203 10:00"},
		{"the last Friday of the month", "", "DTSTART;TZID=Europe/Berlin:20260130T160000\nDTEND;TZID=Europe/Berlin:20260130T170000\nRRULE:FREQ=MONTHLY;BYDAY=-1FR", "2026-12-01", "2027-02-01", "1225 16:00-1225 17:00, 0129 16:00-0129 17:00"},
		{"a further time", "", "DTSTART:20261201T080000Z\nDTEND:20261201T090000Z\nRDATE:20261205T080000Z", "2026-12-02", "2026-12-10", "1205 09:00-1205 10:00"},
		{"days", "", "DTSTART;VALUE=DATE:20261221\nDTEND;VALUE=DATE:20261224\nTRANSP:TRANSPARENT", "2026-12-23", "2026-12-24", "1221-1224 free"},
		{"a day alone", "", "DTSTART;VALUE=DATE:20261221", "2026-12-21", "2026-12-22", "1221-1222"},
		{"every year", "", "DTSTART;VALUE=DATE:19880524\nDTEND;VALUE=DATE:19880525\nRRULE:FREQ=YEARLY", "2027-05-01", "2027-06-01", "0524-0525"},
		{"Outlook's name of the zone", "", "DTSTART;TZID=W. Europe Standard Time:20261210T140000\nDTEND;TZID=W. Europe Standard Time:20261210T150000\nX-MICROSOFT-CDO-BUSYSTATUS:TENTATIVE", "2026-12-10", "2026-12-11", "1210 14:00-1210 15:00 busy"},
		{"Outlook, marked as free", "", "DTSTART:20261210T130000Z\nDTEND:20261210T140000Z\nTRANSP:OPAQUE\nX-MICROSOFT-CDO-BUSYSTATUS:FREE", "2026-12-10", "2026-12-11", "1210 14:00-1210 15:00 free"},
		{"a zone it explains itself", windows, "DTSTART;TZID=Customized Time Zone:20260710T140000\nDTEND;TZID=Customized Time Zone:20260710T150000", "2026-07-10", "2026-07-11", "0710 14:00-0710 15:00"},
		{"a zone behind a path", "", "DTSTART;TZID=/citadel.org/20210210_1/America/New_York:20261210T080000\nDTEND;TZID=/citadel.org/20210210_1/America/New_York:20261210T090000", "2026-12-10", "2026-12-11", "1210 14:00-1210 15:00"},
		{"no zone at all", "", "DTSTART:20261210T140000\nDTEND:20261210T150000", "2026-12-10", "2026-12-11", "1210 14:00-1210 15:00"},
		{"called off", "", "DTSTART:20261210T130000Z\nDTEND:20261210T140000Z\nSTATUS:CANCELLED", "2026-12-10", "2026-12-11", ""},
	} {
		if got := on(t, cal(x.more, x.event), x.from, x.to); got != x.want {
			t.Errorf("%s: %q, not %q", x.name, got, x.want)
		}
	}
}

// One time of a weekly meeting moved, another was called off: each takes the place of the one it was.
func TestOneOfMany(t *testing.T) {
	week := "UID:jour\nDTSTART;TZID=Europe/Berlin:20261201T090000\nDTEND;TZID=Europe/Berlin:20261201T100000\nRRULE:FREQ=WEEKLY\nSUMMARY:Jour fixe"
	moved := "UID:jour\nRECURRENCE-ID;TZID=Europe/Berlin:20261208T090000\nDTSTART;TZID=Europe/Berlin:20261209T110000\nDTEND;TZID=Europe/Berlin:20261209T120000\nSUMMARY:Jour fixe"
	off := "UID:jour\nRECURRENCE-ID:20261215T080000Z\nDTSTART:20261215T080000Z\nDTEND:20261215T090000Z\nSTATUS:CANCELLED"
	if got := on(t, cal("", week, moved, off), "2026-12-01", "2026-12-24"); got != "1201 09:00-1201 10:00, 1209 11:00-1209 12:00, 1222 09:00-1222 10:00" {
		t.Error(got)
	}
}

func TestWhoIsThere(t *testing.T) {
	f, err := Read(t.Context(), cal("", "DTSTART:20261210T130000Z\nDTEND:20261210T140000Z\nSUMMARY:Verkostung\\, zweiter Teil\nLOCATION:Hafenstr. 12\nORGANIZER;CN=\"Ida Brandt\":mailto:ida@morgenrot.example\nATTENDEE;CN=Mara;PARTSTAT=DECLINED:MAILTO:Mara@Astra.example"), day("2026-12-10"), day("2026-12-11"), berlin)
	if err != nil || len(f.Events) != 1 {
		t.Fatal(f, err)
	}
	e := f.Events[0]
	if f.Name != "Ida privat" || e.Title != "Verkostung, zweiter Teil" || e.Place != "Hafenstr. 12" || e.Organizer != (Who{"Ida Brandt", "ida@morgenrot.example", ""}) || len(e.Guests) != 1 || e.Guests[0] != (Who{"Mara", "mara@astra.example", "DECLINED"}) {
		t.Errorf("%q %+v", f.Name, e)
	}
}

// What is no calendar says so, and what was made to keep us busy does not.
func TestHostile(t *testing.T) {
	for _, s := range []string{"", "<html><body>Sign in</body></html>", "BEGIN:VCARD\r\nEND:VCARD"} {
		if _, err := Read(t.Context(), []byte(s), day("2026-12-01"), day("2026-12-31"), berlin); !errors.Is(err, ErrNone) {
			t.Errorf("%q: %v", s, err)
		}
	}
	began := time.Now()
	long := []string{"DTSTART:19000101T000000Z\nDTEND:19000101T000001Z\nRRULE:FREQ=SECONDLY", "DTSTART:19000101T000000Z\nDURATION:PT1M\nRRULE:FREQ=DAILY", "DTSTART:20260101T000000Z\nRRULE:FREQ=DAILY;INTERVAL=-1", "DTSTART:x\nRRULE:FREQ=DAILY", "RRULE:FREQ=DAILY"}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	f, err := Read(ctx, cal("", long...), day("2026-12-01"), day("2026-12-31"), berlin)
	if d := time.Since(began); err != nil || len(f.Events) != 30 || d > 5*time.Second {
		t.Errorf("%d events in %v, %v", len(f.Events), d, err)
	}
}

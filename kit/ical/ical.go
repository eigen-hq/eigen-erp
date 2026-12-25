// Package ical reads calendars (iCalendar, RFC 5545): an invitation in a mail, or a whole calendar somebody
// keeps elsewhere, with everything that repeats laid out day by day.
package ical

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	ics "github.com/arran4/golang-ical"
	"github.com/teambition/rrule-go"
)

// ErrNone says that this is no calendar.
var ErrNone = errors.New("no calendar")

// Who is somebody at a meeting. Answer is what they said to the invitation: ACCEPTED, DECLINED, TENTATIVE.
type Who struct{ Name, Address, Answer string }

// Event is one meeting on one day. A meeting that repeats is there once for each time.
type Event struct {
	// UID is the same for all times of a meeting that repeats; Repeats tells them apart.
	UID          string
	Start, End   time.Time
	Repeats      bool
	Title, Place string
	About        string
	Organizer    Who
	Guests       []Who
	// Day: it has no hours, only days. End is then the midnight after the last one.
	Day bool
	// Shown is how the person appears to others meanwhile: Free, Busy, or nothing where the calendar does not say.
	Shown string
}

// How somebody appears while a meeting is on.
const (
	Free = "free"
	Busy = "busy"
)

// Feed is a calendar as it is right now.
type Feed struct {
	Name   string
	Events []Event
}

const (
	most     = 50_000 // meetings of one calendar: whoever has more made it to keep us busy
	mostOnce = 2_000  // times one meeting is laid out
	mostWho  = 200
)

// Read lays out what is on between from and to. zone is where a time without a zone is meant.
func Read(ctx context.Context, data []byte, from, to time.Time, zone *time.Location) (Feed, error) {
	if !bytes.Contains(data[:min(len(data), 4096)], []byte("BEGIN:VCALENDAR")) {
		return Feed{}, ErrNone
	}
	c, err := ics.ParseCalendar(bytes.NewReader(data))
	if err != nil {
		return Feed{}, errors.Join(ErrNone, err)
	}
	var f Feed
	for _, p := range c.CalendarProperties {
		if f.Name == "" && (strings.EqualFold(p.IANAToken, "X-WR-CALNAME") || strings.EqualFold(p.IANAToken, "NAME")) {
			f.Name = strings.TrimSpace(ics.FromText(p.Value))
		}
	}
	zones := Zones(c, zone)
	all := c.Events()
	all = all[:min(len(all), most)]
	// What one time of a meeting became stands on its own beside the meeting: it takes that time's place.
	moved := map[string][]time.Time{}
	for _, e := range all {
		if at, ok := when(e, ics.ComponentPropertyRecurrenceId, zones); ok {
			moved[e.Id()] = append(moved[e.Id()], at.time)
		}
	}
	for _, e := range all {
		if err := ctx.Err(); err != nil {
			return f, err
		}
		if says(e, ics.ComponentPropertyStatus) == "CANCELLED" {
			continue
		}
		start, ok := when(e, ics.ComponentPropertyDtStart, zones)
		if !ok {
			continue
		}
		long := length(e, start, zones)
		_, one := when(e, ics.ComponentPropertyRecurrenceId, zones)
		var times []time.Time
		if one {
			times = []time.Time{start.time}
		} else {
			times = lay(e, start, from.Add(-long.about()), to, zones)
			times = slices.DeleteFunc(times, func(t time.Time) bool {
				return slices.ContainsFunc(moved[e.Id()], func(m time.Time) bool { return m.Equal(t) })
			})
		}
		repeats := one || e.HasProperty(ics.ComponentPropertyRrule) || e.HasProperty(ics.ComponentPropertyRdate)
		var x *Event
		for _, t := range times {
			end := long.after(t)
			if !t.Before(to) || !end.After(from) && !(t.Equal(end) && !t.Before(from)) {
				continue
			}
			if x == nil { // most of a calendar is long past: only what is on is taken apart
				x = read(e)
				x.Day, x.Repeats = start.day, repeats
			}
			y := *x
			y.Start, y.End = t, end
			f.Events = append(f.Events, y)
		}
	}
	slices.SortStableFunc(f.Events, func(a, b Event) int { return a.Start.Compare(b.Start) })
	return f, nil
}

func says(e *ics.VEvent, p ics.ComponentProperty) string {
	if x := e.GetProperty(p); x != nil {
		return strings.ToUpper(strings.TrimSpace(x.Value))
	}
	return ""
}

func read(e *ics.VEvent) *Event {
	text := func(p ics.ComponentProperty) string {
		if x := e.GetProperty(p); x != nil {
			return strings.TrimSpace(ics.FromText(x.Value))
		}
		return ""
	}
	x := &Event{UID: e.Id(), Title: text(ics.ComponentPropertySummary), Place: text(ics.ComponentPropertyLocation), About: text(ics.ComponentPropertyDescription)}
	if p := e.GetProperty(ics.ComponentPropertyOrganizer); p != nil {
		x.Organizer = whoIs(p.Value, p.ICalParameters)
	}
	all := e.Attendees()
	for _, a := range all[:min(len(all), mostWho)] {
		x.Guests = append(x.Guests, whoIs(a.Email(), a.ICalParameters))
	}
	switch outlook := says(e, "X-MICROSOFT-CDO-BUSYSTATUS"); {
	case outlook == "FREE" || outlook == "" && says(e, ics.ComponentPropertyTransp) == "TRANSPARENT":
		x.Shown = Free
	case outlook != "" || says(e, ics.ComponentPropertyTransp) == "OPAQUE":
		x.Shown = Busy
	}
	return x
}

func whoIs(address string, more map[string][]string) Who {
	w := Who{Address: strings.TrimPrefix(strings.ToLower(strings.TrimSpace(address)), "mailto:")}
	if n := more["CN"]; len(n) > 0 {
		w.Name = strings.Trim(n[0], `"`)
	}
	if a := more["PARTSTAT"]; len(a) > 0 {
		w.Answer = strings.ToUpper(a[0])
	}
	return w
}

// at is a time, or a day as the midnight it begins with.
type at struct {
	time time.Time
	day  bool
}

func when(e *ics.VEvent, p ics.ComponentProperty, zones []any) (at, bool) {
	x := e.GetProperty(p)
	if x == nil {
		return at{}, false
	}
	v, err := ics.ParseTemporalValue(&x.BaseProperty, zones...)
	if err != nil {
		return at{}, false
	}
	t, err := v.ResolveTime(zones...)
	_, day := v.(ics.CivilDate)
	return at{t, day}, err == nil && !t.IsZero()
}

// span is how long a meeting is. Days are counted as days, so that one with a change of the clocks in it ends at midnight.
type span struct {
	days int
	rest time.Duration
}

func (s span) after(t time.Time) time.Time { return t.AddDate(0, 0, s.days).Add(s.rest) }
func (s span) about() time.Duration        { return time.Duration(s.days+1)*24*time.Hour + s.rest }

func length(e *ics.VEvent, start at, zones []any) span {
	if end, ok := when(e, ics.ComponentPropertyDtEnd, zones); ok && end.time.After(start.time) {
		if start.day {
			return span{days: int(end.time.Sub(start.time).Hours()/24 + .5)}
		}
		return span{rest: end.time.Sub(start.time)}
	}
	if p := e.GetProperty(ics.ComponentPropertyDuration); p != nil {
		if d, err := ics.ParseDuration(p.Value); err == nil {
			if t := d.AddTo(start.time); t.After(start.time) {
				return span{rest: t.Sub(start.time)}
			}
		}
	}
	if start.day {
		return span{days: 1}
	}
	return span{}
}

var onlyDay = regexp.MustCompile(`(?i)UNTIL=\d{8}(;|$)`)

// lay lays out the times of a meeting that touch what is asked for.
func lay(e *ics.VEvent, start at, from, to time.Time, zones []any) []time.Time {
	out := []time.Time{start.time}
	if p := e.GetProperty(ics.ComponentPropertyRrule); p != nil {
		if o, err := rrule.StrToROptionInLocation(p.Value, start.time.Location()); err == nil && o.Freq <= rrule.DAILY && o.Interval >= 0 {
			// Nothing is on every second. What says so would only keep us counting.
			o.Dtstart = start.time
			if o.Until.IsZero() || o.Until.After(to) {
				o.Until = to
			} else if onlyDay.MatchString(p.Value) { // the last day counts, whatever hour of it is meant
				o.Until = o.Until.Add(24*time.Hour - time.Second)
			}
			if r, err := rrule.NewRRule(*o); err == nil {
				out = out[:0]
				next := r.Iterator()
				for t, ok := next(); ok && len(out) < mostOnce; t, ok = next() {
					if !t.Before(from) {
						out = append(out, t)
					}
				}
			}
		}
	}
	more, _ := e.GetRDatesWithOptions(zones...)
	for _, t := range more[:min(len(more), mostOnce)] {
		if !slices.ContainsFunc(out, t.Equal) {
			out = append(out, t)
		}
	}
	if not, err := e.GetExDatesWithOptions(zones...); err == nil && len(not) > 0 {
		out = slices.DeleteFunc(out, func(t time.Time) bool { return slices.ContainsFunc(not, t.Equal) })
	}
	return out
}

// Zones is how the names of time zones in a calendar are read. Outlook writes "W. Europe Standard Time" where
// everybody else writes Europe/Berlin, and others make up names and say what they mean further down. other is
// for a time without a zone, and for a name nobody can tell; nil: UTC.
func Zones(c *ics.Calendar, other *time.Location) []any {
	if other == nil {
		other = time.UTC
	}
	known := map[string]*time.Location{}
	return []any{ics.WithFallbackLocation(other), func(name string) *time.Location {
		if z := known[name]; z != nil {
			return z
		}
		z := zoneOf(c, name)
		if z == nil {
			z = other
		}
		known[name] = z
		return z
	}}
}

func zoneOf(c *ics.Calendar, name string) *time.Location {
	plain := strings.Trim(strings.TrimSpace(name), `"`)
	if z := ics.WindowsTimezoneToIANA(plain); z != nil {
		return z
	}
	for s := strings.TrimPrefix(plain, "/"); s != "" && s != "Local"; { // /citadel.org/20210210_1/Europe/Berlin
		if z, err := time.LoadLocation(s); err == nil {
			return z
		}
		_, rest, ok := strings.Cut(s, "/")
		if !ok {
			break
		}
		s = rest
	}
	for _, t := range c.Timezones() {
		if p := t.GetProperty(ics.ComponentProperty(ics.PropertyTzid)); p == nil || strings.Trim(p.Value, `"`) != plain {
			continue
		}
		winter, summer, turns := 0, 0, false
		for _, x := range t.SubComponents() {
			switch x := x.(type) {
			case *ics.Standard:
				winter = offset(x.GetProperty(ics.ComponentProperty(ics.PropertyTzoffsetto)))
			case *ics.Daylight:
				summer, turns = offset(x.GetProperty(ics.ComponentProperty(ics.PropertyTzoffsetto))), true
			}
		}
		if !turns {
			return time.FixedZone(plain, winter)
		}
		// A place whose clocks say the same in January and in July turns them on the same days too.
		for _, place := range []string{"Europe/Berlin", "Europe/London", "Europe/Helsinki", "America/New_York", "America/Chicago", "America/Denver", "America/Los_Angeles", "Australia/Sydney", "Pacific/Auckland"} {
			z, err := time.LoadLocation(place)
			if err != nil {
				continue
			}
			_, jan := time.Date(2026, 1, 15, 12, 0, 0, 0, z).Zone()
			_, jul := time.Date(2026, 7, 15, 12, 0, 0, 0, z).Zone()
			if min(jan, jul) == winter && max(jan, jul) == summer {
				return z
			}
		}
		return time.FixedZone(plain, winter)
	}
	return nil
}

// offset reads +0100 as seconds.
func offset(p *ics.IANAProperty) int {
	if p == nil || len(p.Value) < 5 {
		return 0
	}
	h, _ := strconv.Atoi(p.Value[1:3])
	m, _ := strconv.Atoi(p.Value[3:5])
	if p.Value[0] == '-' {
		return -(h*3600 + m*60)
	}
	return h*3600 + m*60
}

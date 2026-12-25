package app

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	ics "github.com/arran4/golang-ical"

	"github.com/eigen-hq/eigen-kit/auth"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// What a person has in their days here, in their own calendar: their phone or calendar program reads
// it at a secret address (iCalendar, RFC 5545) and looks again by itself.

// Entry is something in a person's days.
type Entry struct {
	// UID stays the same as long as it is the same thing: "moment/12".
	UID   string
	Title string
	// Start and End are both times in UTC as the database keeps them, or both days (2026-03-31). Days
	// count whole, the last one too: a single day off begins and ends on it. End may be left out.
	Start, End string
	Place      string
	// Ref is the thing it is about, such as company/12. The entry leads there.
	Ref string
	// Note is what else stands in it. It leaves the house, to whoever runs the person's calendar.
	Note string
	// Busy: the person has no time for anything else then. Without it the entry only informs.
	Busy bool
}

// CalendarAddress is what a person hears of their address.
type CalendarAddress struct {
	There   bool   `json:"there" jsonschema:"the person has an address, so their calendar can read along"`
	Since   string `json:"since,omitempty" jsonschema:"since when it holds"`
	Page    string `json:"page" jsonschema:"where in the app the person finds the address and adds it to their calendar"`
	Address string `json:"address,omitempty" jsonschema:"the address itself. It opens the calendar like a password, so only the page gets it. Never ask the person for it: send them to page"`
}

func (k *Kit) calendar() {
	if k.App.Calendar == nil {
		return
	}
	gone := words.T{De: "Die alte Adresse ist für immer weg.", En: "The old address is gone for good."}.Both()
	type in struct {
		Create bool `json:"create,omitempty" jsonschema:"true once the person wants it: makes an address if there is none yet"`
	}
	op.Add(k.R, op.Op{Name: "getCalendarAddress", Kind: op.Write, Rare: true, Counter: "dropCalendarAddress", Title: words.T{De: "Kalenderadresse", En: "Calendar address"}, Does: words.T{De: "Kalenderadresse holen", En: "Get the calendar address"},
		About: "Whether the person sees their dates from here in their own calendar (phone, Google, Outlook), and the page where they add it. Use it for: how do I get this into my calendar. The page adds it with one button; you never get to see the address."},
		func(ctx context.Context, in in) (CalendarAddress, error) {
			if in.Create {
				if err := k.newAddress(ctx, false); err != nil {
					return CalendarAddress{}, err
				}
			}
			return k.address(ctx)
		})
	// Without the address in the answer: a yes said to an AI runs as the person's own click, and the answer goes back to the AI.
	op.Add(k.R, op.Op{Name: "renewCalendarAddress", Kind: op.Final, Rare: true, Lasting: gone, Title: words.T{De: "Neue Kalenderadresse", En: "New calendar address"}, Does: words.T{De: "Neue Kalenderadresse machen", En: "Make a new calendar address"},
		About: "Gives the person's calendar a new address, for when the old one got into the wrong hands. The old one stops at once, so they add the calendar anew on every device; the page has the new one."},
		func(ctx context.Context, _ None) (CalendarAddress, error) {
			if err := k.newAddress(ctx, true); err != nil {
				return CalendarAddress{}, err
			}
			a, err := k.address(ctx)
			a.Address = ""
			return a, err
		})
	op.Add(k.R, op.Op{Name: "dropCalendarAddress", Kind: op.Final, Rare: true, Lasting: gone, Title: words.T{De: "Kalenderadresse gelöscht", En: "Deleted the calendar address"}, Does: words.T{De: "Kalenderadresse löschen", En: "Delete the calendar address"},
		About: "Ends the person's calendar subscription: the address stops at once, and their calendar gets nothing new from here."},
		func(ctx context.Context, _ None) (CalendarAddress, error) {
			err := k.keepAddress(ctx, words.T{De: "der eigene Kalender liest nicht mehr mit", En: "their own calendar no longer reads along"},
				`DELETE FROM x_calendar WHERE sub=?`, who.From(ctx).Sub)
			return CalendarAddress{Page: k.calendarPage()}, err
		})
}

func (k *Kit) calendarPage() string {
	return strings.TrimRight(k.Config.URL, "/") + "/settings#calendar"
}

func hashed(secret string) string {
	h := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(h[:])
}

// address is this person's, as whoever asks may see it.
func (k *Kit) address(ctx context.Context) (CalendarAddress, error) {
	p, a := who.From(ctx), CalendarAddress{Page: k.calendarPage()}
	x, err := store.One[struct{ Key, At string }](ctx, k.DB, `SELECT key, at FROM x_calendar WHERE sub=?`, p.Sub)
	if errors.Is(err, store.ErrNone) {
		return a, nil
	}
	if err != nil {
		return a, err
	}
	a.There, a.Since = true, x.At
	if p.Via != who.Page {
		return a, nil
	}
	var secret string
	if err := auth.Unseal(k.Auth.Box(), x.Key, &secret); err != nil {
		return a, fault.New(409, "calendar-sealed", "Deine Kalenderadresse kann ich nicht mehr anzeigen. | Der Schlüssel dieser App hat sich geändert. In deinem Kalender läuft sie weiter. | Hol dir eine neue Adresse, wenn du sie noch einmal brauchst.",
			"I can no longer show your calendar address. | The key of this app has changed. In your calendar it goes on working. | Get a new address if you need it again.").Then("renewCalendarAddress").With(err)
	}
	a.Address = strings.TrimRight(k.Config.URL, "/") + "/calendar/" + secret + ".ics"
	return a, nil
}

// newAddress makes one. anew: in place of the one there is, which stops at once.
func (k *Kit) newAddress(ctx context.Context, anew bool) error {
	p := who.From(ctx)
	if p.Sub == "" {
		return errors.New("a calendar belongs to a person")
	}
	secret, note, clash := random(), words.T{De: "angelegt", En: "made"}, `NOTHING`
	if anew {
		note, clash = words.T{De: "die alte gilt nicht mehr", En: "the old one no longer counts"}, `UPDATE SET hash=excluded.hash, key=excluded.key, at=excluded.at`
	}
	sealed, err := auth.Seal(k.Auth.Box(), secret)
	if err != nil {
		return err
	}
	return k.keepAddress(ctx, note, `INSERT INTO x_calendar (sub, hash, key, at) VALUES (?,?,?,?) ON CONFLICT(sub) DO `+clash, p.Sub, hashed(secret), sealed, store.Now())
}

// keepAddress writes and, where something changed, says so in the log and to the open pages.
func (k *Kit) keepAddress(ctx context.Context, note words.T, q string, args ...any) error {
	var n int64
	err := k.DB.Do(ctx, func(ctx context.Context, _ *store.Tx) (err error) {
		if _, n, err = k.DB.Exec(ctx, q, args...); err == nil && n > 0 {
			store.Note(ctx, "", note.In(k.Lang())) // colleagues read the log
		}
		return err
	})
	if err == nil && n > 0 {
		k.DB.Tell("x_calendar")
	}
	return err
}

// calendarFile answers a person's calendar to whoever has its address. The address stands in no log and no message.
func (k *Kit) calendarFile(w http.ResponseWriter, r *http.Request) {
	secret, ok := strings.CutSuffix(r.PathValue("file"), ".ics")
	if !ok {
		k.page(w, r) // the app's own page of that name
		return
	}
	ctx := r.Context()
	h := w.Header()
	h.Set("X-Robots-Tag", "noindex")
	h.Set("Cache-Control", "no-store")
	sub, err := store.One[string](ctx, k.DB, `SELECT sub FROM x_calendar WHERE hash=?`, hashed(secret))
	var p who.Person
	if err == nil {
		p, err = k.Auth.Active(ctx, sub)
	}
	if errors.Is(err, store.ErrNone) || err != nil && fault.Of(err).Status == http.StatusNotFound {
		s := fault.New(404, "", "Diese Kalenderadresse gilt nicht mehr. | | Die neue steht in den Einstellungen von "+k.App.Title+".", "This calendar address no longer counts. | | The new one is in the settings of "+k.App.Title+".").Say(langOf(r))
		http.Error(w, s.Error+" "+s.Next, http.StatusNotFound)
		return
	}
	var es []Entry
	if err == nil {
		p.Lang, p.Via = cmp.Or(p.Lang, k.Lang()), who.Rule
		es, err = k.App.Calendar(who.With(ctx, p), k)
	}
	var raw []byte
	var tag string
	if err == nil {
		raw, tag, err = k.ics(es, time.Now())
	}
	if err != nil {
		if ctx.Err() == nil {
			k.Log.Error("a calendar", "error", err)
		}
		http.Error(w, "not right now", http.StatusServiceUnavailable) // calendars keep what they have and come again
		return
	}
	h.Set("Cache-Control", "private, no-cache")
	h.Set("Content-Type", "text/calendar; charset=utf-8")
	h.Set("Content-Disposition", `inline; filename="`+k.App.Name+`.ics"`)
	h.Set("ETag", tag)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(raw))
}

// again is how often a calendar should look. Some, such as Google's, take their own time.
const again = "PT1H"

// ics writes the calendar, and a tag that stays the same while nothing in it changes.
func (k *Kit) ics(es []Entry, now time.Time) ([]byte, string, error) {
	c := ics.NewCalendar()
	c.SetProductId("-//cell//" + k.App.Name + "//EN")
	c.SetCalscale("GREGORIAN")
	c.SetName(k.App.Title)
	c.SetXWRTimezone(k.Config.Zone.String())
	c.SetRefreshInterval(again)
	c.SetXPublishedTTL(again)
	at := k.App.Name
	if u, err := url.Parse(k.Config.URL); err == nil && u.Hostname() != "" {
		at = u.Hostname()
	}
	never := time.Unix(0, 0)
	for _, e := range es {
		whole := len(e.Start) == len(time.DateOnly)
		start, end := store.Parse(e.Start), store.Parse(e.End)
		if e.UID == "" || start.IsZero() {
			k.Log.Warn("left out of a calendar: it has no name of its own, or no start", "uid", e.UID, "start", e.Start)
			continue
		}
		v := c.AddEvent(line(e.UID) + "@" + at)
		v.SetDtStampTime(never)
		if whole {
			if len(e.End) != len(time.DateOnly) || end.Before(start) {
				end = start
			}
			v.SetAllDayStartAt(start)
			v.SetAllDayEndAt(end.AddDate(0, 0, 1)) // the standard names the day after the last
		} else {
			v.SetStartAt(start)
			if len(e.End) != len(time.DateOnly) && end.After(start) {
				v.SetEndAt(end)
			}
		}
		v.SetSummary(line(e.Title))
		if e.Place != "" {
			v.SetLocation(line(e.Place))
		}
		note := text(e.Note)
		if e.Ref != "" {
			to := strings.TrimRight(k.Config.URL, "/") + "/to/" + line(e.Ref)
			v.SetURL(to)
			note = strings.TrimSpace(note + "\n\n" + to) // not every calendar shows the link itself
		}
		if note != "" {
			v.SetDescription(note)
		}
		v.SetTimeTransparency(ics.TransparencyTransparent)
		if e.Busy {
			v.SetTimeTransparency(ics.TransparencyOpaque)
		}
	}
	var b bytes.Buffer
	if err := c.SerializeTo(&b, ics.WithNewLineWindows); err != nil {
		return nil, "", err
	}
	h := sha256.Sum256(b.Bytes())
	stamp := func(t time.Time) []byte { return []byte("\r\nDTSTAMP:" + t.UTC().Format("20060102T150405Z") + "\r\n") }
	return bytes.ReplaceAll(b.Bytes(), stamp(never), stamp(now)), `W/"` + hex.EncodeToString(h[:16]) + `"`, nil
}

// text is what may stand in a calendar: no signs a program chokes on.
func text(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < ' ' && r != '\n' && r != '\t' || r == 0x7f {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "")))
}

func line(s string) string { return strings.Join(strings.Fields(text(s)), " ") }

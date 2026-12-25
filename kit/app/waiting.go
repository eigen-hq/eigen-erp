package app

import (
	"cmp"
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-kit/agent"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// What waits for a person here, for the one place where the platform shows them what waits in all
// their apps. Each entry is a JSCalendar Task (RFC 8984).

// Waiting is something that waits for the person and is no card, such as a day to confirm.
type Waiting struct {
	// Ref is the thing it is about, such as day/2026-01-07; the app opens there. It stays the same as
	// long as the matter does: a person is told of it once.
	Ref   string
	Title string
	Why   string
	// Urgent: the person hears of it at once and not only in the morning.
	Urgent bool
	// Due is a day or a time in UTC, only where there really is one.
	Due string
	// At is since when it waits.
	At string
	// Actions are up to three buttons, the first is what we recommend. Only where title and reason are enough to decide.
	Actions []Action
}

// Action is a button: a tool of this app and what it is called with, as the person.
type Action struct {
	Title     string         `json:"title"`
	Tool      string         `json:"tool"`
	Arguments map[string]any `json:"arguments"`
}

// Short is how a card looks away from the app.
type Short struct {
	// Yes and No are the words on its buttons, where its title and reason are enough to decide.
	// Without a Yes one opens the app, such as to read a letter before it goes.
	Yes, No words.T
	Urgent  bool
	Due     string
}

type task struct {
	Type        string          `json:"@type"`
	UID         string          `json:"uid" jsonschema:"the same as long as it is the same matter"`
	Title       string          `json:"title"`
	Description string          `json:"description,omitempty" jsonschema:"why, and what happens without it"`
	Progress    string          `json:"progress"`
	Priority    int             `json:"priority" jsonschema:"1 is urgent, 9 can wait longest"`
	Due         string          `json:"due,omitempty"`
	TimeZone    string          `json:"timeZone,omitempty"`
	Updated     string          `json:"updated"`
	Links       map[string]link `json:"links"`
	Proposal    int64           `json:"cell.internal:proposal,omitempty" jsonschema:"the number of the card, for getProposal, acceptProposal and declineProposal"`
	Actions     []Action        `json:"cell.internal:actions,omitempty" jsonschema:"buttons: a tool of this app and what to call it with once the person pressed it; the first is what we recommend"`
}

type link struct {
	Type string `json:"@type"`
	Href string `json:"href"`
}

const mostWaiting = 50

// listWaiting is the tool cell.yaml names as mcp.waiting.
const listWaiting = "listWaiting"

func (k *Kit) waiting() {
	type list struct {
		Tasks []task `json:"tasks"`
	}
	op.Add(k.R, op.Op{Name: listWaiting, Kind: op.Read, Rare: true, Title: words.T{De: "Was auf mich wartet", En: "What waits for me"},
		About: "Everything in this app that waits for this person to decide or do, most important first. Use it for: what is waiting for me, what do I have to do here."},
		func(ctx context.Context, _ None) (list, error) {
			me := who.From(ctx)
			cards, err := k.Desk.Open(ctx, me.Sub)
			if err != nil {
				return list{}, err
			}
			var urgent, rest []task
			add := func(t task, now bool) {
				if now {
					t.Priority = 1
					urgent = append(urgent, t)
					return
				}
				t.Priority = min(9, 3+len(rest)/5) // in the app's order
				rest = append(rest, t)
			}
			for _, p := range cards {
				var s Short
				if k.App.Short != nil {
					s = k.App.Short(ctx, p)
				}
				if p.Kind == Report {
					s.Yes = words.T{De: "Gelesen", En: "Got it"}
				}
				t := k.task(ref("proposal", cmp.Or(p.First, p.ID)), ref("proposal", p.ID), p.Title, about(p, me.Lang), s.Due, p.At)
				t.Proposal = p.ID
				if !s.Yes.Empty() {
					t.Actions = append(t.Actions, Action{s.Yes.In(me.Lang), "acceptProposal", map[string]any{"id": p.ID, "title": p.Title}})
					if !s.No.Empty() {
						t.Actions = append(t.Actions, Action{s.No.In(me.Lang), "declineProposal", map[string]any{"id": p.ID}})
					}
				}
				add(t, s.Urgent)
			}
			if k.App.Waiting != nil {
				more, err := k.App.Waiting(ctx, k)
				if err != nil {
					return list{}, err
				}
				for _, w := range more {
					t := k.task(w.Ref, w.Ref, w.Title, w.Why, w.Due, w.At)
					t.Actions = w.Actions[:min(3, len(w.Actions))]
					add(t, w.Urgent)
				}
			}
			all := append(urgent, rest...)
			return list{all[:min(mostWaiting, len(all))]}, nil
		})
}

// Report is the kind of a card with what a standing order found.
const Report = agent.Report

func ref(what string, id int64) string { return what + "/" + strconv.FormatInt(id, 10) }

func about(p desk.Proposal, lang string) string {
	if p.Without == "" {
		return plain(p.Why)
	}
	return plain(p.Why + "\n\n" + words.T{De: "Wenn nicht: ", En: "If not: "}.In(lang) + p.Without)
}

// plain is a text without its marks: what they lead to is only here.
func plain(s string) string {
	return strings.TrimSpace(strings.NewReplacer("**", "", "`", "").Replace(marked.ReplaceAllString(s, "$1")))
}

var marked = regexp.MustCompile(`\[([^\[\]]+)\]\([^()\s]+\)`)

func (k *Kit) task(uid, to, title, why, due, at string) task {
	t := task{Type: "Task", UID: uid, Title: title, Description: why, Progress: "needs-action", Updated: at,
		Links: map[string]link{"open": {"Link", strings.TrimRight(k.Config.URL, "/") + "/to/" + to}}}
	if due != "" { // the standard keeps a time without its zone, and the zone beside it
		if len(due) == len("2006-01-02") {
			t.Due = due + "T00:00:00"
		} else {
			t.Due, t.TimeZone = strings.TrimSuffix(due[:min(19, len(due))], "Z"), "Etc/UTC"
		}
	}
	return t
}

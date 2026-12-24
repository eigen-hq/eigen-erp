package books

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/cell"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/jobs"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// Bills come by mail: an address such as invoices@ on the cell's own mail server, which the app reads by
// itself. The mailbox belongs to the cell and stays there; an admin lets the app in from here.

// Inbox is where bills come in by mail.
type Inbox struct {
	Addresses []string `json:"addresses" jsonschema:"what is sent there is read by itself"`
	// Can, Domain and Name are for the admin who sets one up.
	Can    bool   `json:"can" jsonschema:"this person can set up an address with openInbox"`
	Domain string `json:"domain,omitempty" jsonschema:"what stands behind the @"`
	Name   string `json:"name,omitempty" jsonschema:"a good name for one: an address the company has already, else the usual one"`
}

// billName fits addresses that companies keep for bills.
var billName = regexp.MustCompile(`(?i)^(rechnung|buchhaltung|beleg|invoice|bill|accounting|finance|finanz)`)

func (b *Books) inboxOps() {
	jobs.Handle(b.Jobs, "mailbox", 1, 3, func(ctx context.Context, _ struct{}) error { return b.collect(ctx) })
	op.Add(b.R, op.Op{Name: "getInbox", Kind: op.Read, Title: text("Adresse für Rechnungen ansehen", "See the address for bills"),
		About: "The mail addresses suppliers send their bills to, such as invoices@: what arrives there is read by itself. Says too whether one can be set up."},
		func(ctx context.Context, _ app.None) (Inbox, error) { return b.inbox(ctx) })
	op.Add(b.R, op.Op{Name: "openInbox", Kind: op.Write, Admin: true, Counter: "closeInbox", Title: text("Rechnungen per Mail angenommen", "Took in bills by mail"),
		About: "Sets up a mail address for bills on the company's own mail server, such as invoices@, or takes one that is there, and reads what suppliers send to it from then on. People who read it go on doing so."},
		func(ctx context.Context, in struct {
			Name string `json:"name" jsonschema:"what stands before the @, such as invoices"`
		}) (Inbox, error) {
			name, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(in.Name)), "@")
			if name == "" {
				return Inbox{}, fault.Bad("Wie soll die Adresse heißen? | Vor dem @ fehlt noch etwas. | Üblich ist zum Beispiel rechnungen.", "What should the address be called? | There is nothing before the @ yet. | Many use invoices, for example.")
			}
			if err := b.letIn(ctx, name); err != nil {
				return Inbox{}, err
			}
			return b.inbox(ctx)
		})
	op.Add(b.R, op.Op{Name: "closeInbox", Kind: op.Write, Admin: true, Counter: "openInbox", Title: text("Rechnungen per Mail abbestellt", "Stopped taking bills by mail"),
		About: "Stops reading an address for bills. The mailbox and the mail in it stay, and so does every bill that came from it."},
		func(ctx context.Context, in struct {
			Address string `json:"address"`
		}) (Inbox, error) {
			store.Note(ctx, "", in.Address)
			if b.Demo {
				b.pretend = slices.DeleteFunc(b.pretend, func(a string) bool { return a == in.Address })
				return b.inbox(ctx)
			}
			name, _, _ := strings.Cut(in.Address, "@")
			if err := b.Cell.Call(ctx, http.MethodDelete, "/v0/shared-mailboxes/"+name+"/apps/"+b.inCell(), nil, nil); err != nil {
				return Inbox{}, noMailserver(err)
			}
			return b.inbox(ctx)
		})
}

// inCell is the name this app has in the cell: the one of its login there.
func (b *Books) inCell() string {
	if b.Cell.ClientID != "" {
		return b.Cell.ClientID
	}
	return b.App.Name
}

// cellBoxes is the part of the platform's answer we use.
type cellBoxes struct {
	Domain string `json:"domain"`
	Host   string `json:"host"`
	Shared []struct {
		Name    string `json:"name"`
		Address string `json:"address"`
		Apps    []struct {
			Name string `json:"name"`
		} `json:"apps"`
	} `json:"shared"`
}

func (b *Books) inbox(ctx context.Context) (Inbox, error) {
	out := Inbox{Addresses: []string{}, Name: text("rechnungen", "invoices").In(b.Lang())}
	if b.Demo {
		out.Addresses = append(out.Addresses, b.pretend...)
		out.Can, out.Domain = who.From(ctx).Admin, "tischlerei-sommer.example"
		return out, nil
	}
	if l, err := b.Cell.Shared(ctx); err == nil {
		out.Addresses = append(out.Addresses, l...)
	} else if !errors.Is(err, cell.ErrOff) {
		return out, err
	}
	if !who.From(ctx).Admin || b.Cell.API == "" {
		return out, nil
	}
	var c cellBoxes
	if err := b.Cell.Call(ctx, http.MethodGet, "/v0/mailboxes", nil, &c); err != nil || c.Host == "" {
		return out, nil //nolint:nilerr // no mail server in this cell: then there is nothing to set up
	}
	out.Can, out.Domain = true, c.Domain
	// The platform knows it first, right after someone let the app in.
	for _, x := range c.Shared {
		for _, a := range x.Apps {
			if a.Name == b.inCell() && !slices.Contains(out.Addresses, x.Address) {
				out.Addresses = append(out.Addresses, x.Address)
			}
		}
	}
	for _, x := range c.Shared {
		if billName.MatchString(x.Name) && !slices.Contains(out.Addresses, x.Address) {
			out.Name = x.Name
			break
		}
	}
	return out, nil
}

func (b *Books) letIn(ctx context.Context, name string) error {
	if b.Demo {
		in, _ := b.inbox(ctx)
		store.Note(ctx, "", name+"@"+in.Domain)
		if a := name + "@" + in.Domain; !slices.Contains(b.pretend, a) {
			b.pretend = append(b.pretend, a)
		}
		return nil
	}
	var c cellBoxes
	if err := b.Cell.Call(ctx, http.MethodGet, "/v0/mailboxes", nil, &c); err != nil {
		return noMailserver(err)
	}
	store.Note(ctx, "", name+"@"+c.Domain)
	there := false
	for _, x := range c.Shared {
		there = there || x.Name == name
	}
	if !there {
		if err := b.Cell.Call(ctx, http.MethodPost, "/v0/shared-mailboxes", map[string]any{"name": name, "description": text("Rechnungen", "Invoices").In(b.Lang())}, nil); err != nil {
			return err
		}
	}
	if err := b.Cell.Call(ctx, http.MethodPut, "/v0/shared-mailboxes/"+name+"/apps/"+b.inCell(), map[string]any{"sends": false}, nil); err != nil {
		return err
	}
	return b.Jobs.Add(ctx, "mailbox", "all", struct{}{}, time.Now())
}

func noMailserver(err error) error {
	if !errors.Is(err, cell.ErrOff) {
		return err
	}
	return fault.New(409, "no-mailserver",
		"Dafür fehlt hier noch der Mailserver. | Eine Adresse für Rechnungen liegt auf dem eigenen Mailserver, und der ist nicht eingeschaltet. | Schalte Mail in der Plattform ein, dann geht es sofort.",
		"The mail server is missing for this. | An address for bills lives on your own mail server, and that is not switched on. | Switch mail on in the platform, and it works right away.")
}

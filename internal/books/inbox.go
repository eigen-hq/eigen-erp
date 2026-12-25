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
	"github.com/eigen-hq/eigen-kit/words"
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
	// Answers is the other half: what customers write back.
	Answers Answers `json:"answers"`

	all []string // every mailbox the app may read, for whatever
}

// billName fits addresses that companies keep for bills.
var billName = regexp.MustCompile(`(?i)^(rechnung|buchhaltung|beleg|invoice|bill|accounting|finance|finanz)`)

func (b *Books) inboxOps() {
	jobs.Handle(b.Jobs, "mailbox", 1, 3, func(ctx context.Context, _ struct{}) error { return b.collect(ctx) })
	op.Add(b.R, op.Op{Name: "getInbox", Kind: op.Read, Rare: true, Title: text("Adresse für Rechnungen ansehen", "See the address for bills"),
		About: "The mail addresses suppliers send their bills to, such as invoices@: what arrives there is read by itself. Says too whether one can be set up."},
		func(ctx context.Context, _ app.None) (Inbox, error) { return b.inbox(ctx) })
	op.Add(b.R, op.Op{Name: "openInbox", Kind: op.Write, Rare: true, Admin: true, Counter: "closeInbox", Title: text("Rechnungen per Mail angenommen", "Took in bills by mail"), Does: text("Rechnungen per Mail annehmen", "Take in bills by mail"),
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
	op.Add(b.R, op.Op{Name: "closeInbox", Kind: op.Write, Rare: true, Admin: true, Counter: "openInbox", Title: text("Rechnungen per Mail abbestellt", "Stopped taking bills by mail"), Does: text("Rechnungen per Mail abbestellen", "Stop taking bills by mail"),
		About: "Stops reading an address for bills. The mailbox and the mail in it stay, and so does every bill that came from it."},
		func(ctx context.Context, in struct {
			Address string `json:"address"`
		}) (Inbox, error) {
			store.Note(ctx, "", in.Address)
			x, err := b.box(ctx, in.Address)
			if err != nil {
				return Inbox{}, err
			}
			if x.Writes { // customers answer to it as well: that goes on
				if err := b.setBox(ctx, in.Address, box{Writes: true}); err != nil {
					return Inbox{}, err
				}
				return b.inbox(ctx)
			}
			if err := b.letOut(ctx, in.Address); err != nil {
				return Inbox{}, err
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
		out.all = slices.Clone(b.pretend)
		out.Can, out.Domain = who.From(ctx).Admin, "tischlerei-sommer.example"
		return out, b.roles(ctx, &out)
	}
	if l, err := b.Cell.Shared(ctx); err == nil {
		out.all = l
	} else if !errors.Is(err, cell.ErrOff) {
		return out, err
	}
	b.reachable(ctx, &out)
	return out, b.roles(ctx, &out)
}

// roles says what each mailbox is for.
func (b *Books) roles(ctx context.Context, in *Inbox) error {
	c, err := b.company(ctx)
	if err != nil {
		return err
	}
	in.Answers.Address = strings.ToLower(strings.TrimSpace(c.Seller.Email))
	_, domain, _ := strings.Cut(in.Answers.Address, "@")
	in.Answers.Can = in.Can && domain != "" && strings.EqualFold(domain, in.Domain)
	for _, a := range in.all {
		x, err := b.box(ctx, a)
		if err != nil {
			return err
		}
		if x.Bills {
			in.Addresses = append(in.Addresses, a)
		}
		in.Answers.Read = in.Answers.Read || x.Writes && a == in.Answers.Address
	}
	return nil
}

// reachable adds what an admin may set up, and what the platform knows about our mailboxes.
func (b *Books) reachable(ctx context.Context, out *Inbox) {
	if !who.From(ctx).Admin || b.Cell.API == "" {
		return
	}
	var c cellBoxes
	if err := b.Cell.Call(ctx, http.MethodGet, "/v0/mailboxes", nil, &c); err != nil || c.Host == "" {
		return // no mail server in this cell: then there is nothing to set up
	}
	out.Can, out.Domain = true, c.Domain
	// The platform knows it first, right after someone let the app in.
	for _, x := range c.Shared {
		for _, a := range x.Apps {
			if a.Name == b.inCell() && !slices.Contains(out.all, x.Address) {
				out.all = append(out.all, x.Address)
			}
		}
	}
	for _, x := range c.Shared {
		if billName.MatchString(x.Name) && !slices.Contains(out.all, x.Address) {
			out.Name = x.Name
			break
		}
	}
}

// letIn opens a mailbox for bills. Whatever else it is for goes on.
func (b *Books) letIn(ctx context.Context, name string) error {
	in, err := b.inbox(ctx)
	if err != nil {
		return err
	}
	if in.Domain == "" {
		if err := b.Cell.Call(ctx, http.MethodGet, "/v0/mailboxes", nil, &cellBoxes{}); err != nil {
			return noMailserver(err)
		}
		return noMailserver(cell.ErrOff)
	}
	address := name + "@" + in.Domain
	x := box{Bills: true}
	if slices.Contains(in.all, address) {
		if x, err = b.box(ctx, address); err != nil {
			return err
		}
		x.Bills = true
	}
	store.Note(ctx, "", address)
	return b.letInto(ctx, address, text("Rechnungen", "Invoices"), x)
}

// letInto opens one of the cell's shared mailboxes for the app, and makes it where there is none yet.
func (b *Books) letInto(ctx context.Context, address string, about words.T, x box) error {
	if b.Demo {
		if !slices.Contains(b.pretend, address) {
			b.pretend = append(b.pretend, address)
		}
		return b.setBox(ctx, address, x)
	}
	name, _, _ := strings.Cut(address, "@")
	var c cellBoxes
	if err := b.Cell.Call(ctx, http.MethodGet, "/v0/mailboxes", nil, &c); err != nil {
		return noMailserver(err)
	}
	there := false
	for _, x := range c.Shared {
		there = there || x.Name == name
	}
	if !there {
		if err := b.Cell.Call(ctx, http.MethodPost, "/v0/shared-mailboxes", map[string]any{"name": name, "description": about.In(b.Lang())}, nil); err != nil {
			return err
		}
	}
	if err := b.Cell.Call(ctx, http.MethodPut, "/v0/shared-mailboxes/"+name+"/apps/"+b.inCell(), map[string]any{"sends": x.Writes}, nil); err != nil {
		return err
	}
	if err := b.setBox(ctx, address, x); err != nil {
		return err
	}
	return b.Jobs.Add(ctx, "mailbox", "all", struct{}{}, time.Now())
}

// letOut gives a mailbox back. The mail in it stays.
func (b *Books) letOut(ctx context.Context, address string) error {
	if b.Demo {
		b.pretend = slices.DeleteFunc(b.pretend, func(a string) bool { return a == address })
		return nil
	}
	name, _, _ := strings.Cut(address, "@")
	if err := b.Cell.Call(ctx, http.MethodDelete, "/v0/shared-mailboxes/"+name+"/apps/"+b.inCell(), nil, nil); err != nil {
		return noMailserver(err)
	}
	return nil
}

func noMailserver(err error) error {
	if !errors.Is(err, cell.ErrOff) {
		return err
	}
	return fault.New(409, "no-mailserver",
		"Dafür fehlt hier noch der Mailserver. | Eine Adresse für Rechnungen liegt auf dem eigenen Mailserver, und der ist nicht eingeschaltet. | Schalte Mail in der Plattform ein, dann geht es sofort.",
		"The mail server is missing for this. | An address for bills lives on your own mail server, and that is not switched on. | Switch mail on in the platform, and it works right away.")
}

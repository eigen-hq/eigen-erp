package books

import (
	"cmp"
	"context"
	"regexp"
	"strings"

	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/who"
)

// goodbye is how a mail in this language ends. The company says it once, in its own language: a mail in the
// other one gets a closing line of that one, with the same name below it.
func (b *Books) goodbye(c Company, lang string) string {
	if c.Greeting != "" {
		if own := mail.Tongue(c.Greeting); own != "" && own != lang {
			return mail.Signature(c.Greeting, mail.ByeFor(lang, c.Greeting))
		}
		return c.Greeting
	}
	name := c.Seller.Name
	if c.Seller.Contact != "" {
		name = c.Seller.Contact + "\n" + name
	}
	return text("Freundliche Grüße\n", "Kind regards\n").In(lang) + name
}

// parting takes the goodbye off a text that an AI wrote.
func (b *Books) parting(ctx context.Context, c Company, s string) (body, bye string) {
	return mail.Goodbye(s, strings.Join([]string{c.Greeting, c.Seller.Name, c.Seller.Contact, who.From(ctx).Name}, "\n"))
}

// signed gives a mail that an AI wrote exactly one goodbye: the company's, in the language of the mail. Some
// models write one, some forget it, and some write the name of whoever asks them.
func (b *Books) signed(ctx context.Context, s string) string {
	c, err := b.company(ctx)
	if s = strings.TrimSpace(s); s == "" || err != nil {
		return s
	}
	body, bye := b.parting(ctx, c, s)
	if ps := strings.Split(s, "\n\n"); bye == "" {
		for i := len(ps) - 1; i > 0 && i > len(ps)-3; i-- {
			if _, bye := b.parting(ctx, c, strings.Join(ps[:i], "\n\n")); bye != "" {
				return s // something stands below it, such as a PS
			}
		}
	}
	return body + "\n\n" + b.goodbye(c, cmp.Or(mail.Tongue(body), "de"))
}

// ownWords is what every operation that mails an AI's own words does with them first.
func (b *Books) ownWords() op.Option[sendIn] {
	return op.Right(func(ctx context.Context, in sendIn) sendIn { in.Text = b.signed(ctx, in.Text); return in })
}

var hello = regexp.MustCompile(`(?i)^(?:guten (?:tag|morgen|abend)|hallo|hi|hello|dear|good (?:morning|afternoon|evening)|sehr geehrte[rs]?|liebe[rs]?|moin|grüß gott)\b[^\n.?]{0,80}\n+`)

// bare is an answer an AI wrote without the greeting and the goodbye that come by themselves.
func (b *Books) bare(ctx context.Context, s string) string {
	c, err := b.company(ctx)
	if err != nil {
		return s
	}
	s, _ = b.parting(ctx, c, strings.TrimSpace(s))
	return strings.TrimSpace(hello.ReplaceAllString(s, ""))
}

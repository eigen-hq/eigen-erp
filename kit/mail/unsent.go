package mail

import (
	"errors"
	"regexp"

	"github.com/emersion/go-smtp"

	"github.com/eigen-hq/eigen-kit/fault"
)

var (
	// foreign is how mail servers say that whoever signs in may not send from this address. Stalwart answers
	// "501 5.5.4 You are not allowed to send from this address", Postfix "553 5.7.1 Sender address rejected: not
	// owned by user", Exchange 5.7.60; a server that takes us for a stranger says that it does not relay.
	foreign = regexp.MustCompile(`(?i)not allowed to send|sender address rejected|send as|not owned by|relay(ing)? (access )?(denied|not permitted)|unable to relay`)
	large   = regexp.MustCompile(`(?i)size (limit|exceeds)|too (big|large)`)
)

// unsent says why a mail server did not take a mail.
func (b *Box) unsent(err error) *fault.Fault {
	var e *smtp.SMTPError
	if !errors.As(err, &e) {
		return unreachable(b.SMTP.Host, err) // the line broke
	}
	code := e.EnhancedCode
	switch is := func(x ...int) bool { return code == smtp.EnhancedCode{x[0], x[1], x[2]} }; {
	case e.Code/100 == 4:
		return fault.New(502, "mailbox-away",
			"Die Mail ging noch nicht hinaus. | Der Mailserver bittet um etwas Geduld. Es geht nichts verloren. | Ich versuche es alle paar Minuten von selbst wieder.",
			"The mail has not gone out yet. | The mail server asks for a little patience. Nothing is lost. | I try again by myself every few minutes.").With(err)
	case is(5, 1, 7), is(5, 1, 8), is(5, 7, 60), foreign.MatchString(e.Message):
		return fault.New(409, "mailbox-not-allowed",
			"Von "+b.Address+" darf ich gerade nicht senden. | Der Mailserver erkennt mich nicht als jemanden, dem diese Adresse gehört. Der Entwurf ist noch da. | Verbinde das Postfach neu. Bleibt es dabei, gibt jemand aus der Verwaltung die Adresse zum Senden frei.",
			"I may not send from "+b.Address+" right now. | The mail server does not know me as someone this address belongs to. The draft is still here. | Connect the mailbox again. If it stays like this, an admin allows sending from the address.").With(err)
	case is(5, 3, 4), e.Code == 552 && large.MatchString(e.Message), large.MatchString(e.Message):
		return fault.New(413, "mail-too-big",
			"Die Mail ist dem Mailserver zu groß. | Mit ihren Anhängen liegt sie über dem, was er annimmt. Der Entwurf ist noch da. | Lass einen Anhang weg, oder schick einen Link darauf.",
			"The mail is too big for the mail server. | With its attachments it is more than it takes. The draft is still here. | Leave an attachment out, or send a link to it.").With(err)
	}
	return fault.New(502, "mail-refused",
		"Die Mail ging nicht hinaus. | Der Mailserver nimmt sie nicht an. Der Entwurf ist noch da. | Prüf die Adresse. Stimmt sie, versuch es in ein paar Minuten noch einmal.",
		"The mail did not go out. | The mail server does not take it. The draft is still here. | Check the address. If it is right, try again in a few minutes.").With(err)
}

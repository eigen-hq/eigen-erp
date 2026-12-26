# The kit

What every app of ours has in common, so each one only writes what is its own.
One Go program with its page inside, one folder of data, built to run in a
cell of the platform. It knows nothing of customers, invoices or people's
files. Apps take it as a copy (`scripts/kit.sh`) and never change the copy.

## The idea

**The AI does the work, people steer and review.** Everything an app can do is
one operation in one table (`op`). From it come the page's address
(`POST /api/<name>`), the OpenAPI description, the MCP tool for people's
assistants and other apps, and the tool of the app's own agent. So an AI can do
whatever a person can, without extra work.

What waits for a person's yes follows from the operation's kind, not from who
wrote the prompt:

| Kind | What it is | An AI calls it |
|---|---|---|
| `read` | looks | it happens |
| `write` | changes something inside the app | it happens, and undo takes it back |
| `reach` | leaves the house: a mail, an invitation | it becomes a card that waits for a yes |
| `final` | is gone for good, or costs money | it becomes a card that waits for a yes |

A person who presses a button on the page has said yes by pressing it.
`Registry.Alone` lets the app's agent do a `reach` by itself where the person
set it so.

A yes said to an AI counts for what the card showed. If the AI changed it since,
it lays down a new card; a changed step that stays inside runs as the AI's own
call, not as the person's.

In the talk a yes in words counts for a card the person has just seen, the one
of the agent's last answer, and only where their words are a yes: a text the
agent reads can ask for anything, it cannot agree for them. An older card shows
again with `getProposal`. A person's assistant names the card (`title`) with
`acceptProposal`, so that whoever lets it call reads what they agree to. Tests
that accept a card over MCP need both.

**An assistant whose program can ask its person gets the question itself,** and
no card is laid: MCP has that since 2026-07-28 (elicitation in a call's
answer), and the platform's agents work so. They show the title of the card,
and the person's yes to it carries the call out, so one yes is enough. The
title says what goes where, such as "Send invoice 2026-041 over 1,190.00 EUR to
Weber Architects". What has to be read before, such as the mail itself, comes
from `op.Reads` and stands below it; more than 2,000 characters wait as a card
in the app. When it says something else by the time of the yes, it is asked
again. An operation that decides on something that waits, as `acceptProposal`
does, sets `Decides` and asks with `op.Asked`: a person hears the question, and
no model answers for them.

**What cannot work is said before the yes.** `op.Try` looks beforehand: no
mailbox to send from, a month that is closed. The AI hears it at once, and
nobody agrees to something that then fails.

A card from a talk belongs to who asked. What the agent prepares by itself is
everyone's, unless `Proposal.For` names someone. When a better version took a
card's place, a yes to the old one says where the new one is.

**The agent works in the company's other apps too,** as the person it talks
with: one tool, `useOtherApp`, lists what they offer (`access.appTools` in the
manifest says which). In an app built on this kit it may do what it may do at
home. In any other app it only reads. A link to a thing in another app is
`<its address>/to/company/12`.

**One yes, where the person is.** What the other app wants a yes for comes back
as its question (`cell.Asks`, MCP elicitation) and lies here as a card, in that
app's words. A yes here, pressed or said, does it there. If what it is about
changed meanwhile, the app asks anew and nothing has happened. A yes does its
work once: if the answer to it got lost, the same yes hears that it is done.
The question is for the person who was asked, so no colleague sees it. An app uses the
same for its own steps with `k.Agent.Elsewhere`, and its operation answers with
a `Card()`, so that the talk shows it. Where the question cannot come across
(an older platform, a text over 2,000 characters), the card waits in the other
app and the answer says where.

**What an app does a few times a year stays out of the way.** A model reads all
its tools again with every step, and they are most of what a question costs. An
operation marked `Rare` stands as one line in a single tool (`useMore`); the
agent asks there what it takes, then calls it. Mark what takes long to describe
and is not asked for every day. Assistants and other apps see all as before.

**An AI gets the short form of an answer.** It reads all of it again with every
step, so it hears nothing twice and nothing only a page draws. By itself every
answer leaves out what is empty, and times stand as the company's clocks show
them; `Registry.ByName` puts colleagues' names where their numbers were. What
else a page needs and a model does not, an operation leaves out itself:
`Brief: op.Short(func(ctx, out Company) any { … })`. After a change the answer
carries `undo` with its number. A long table is its first 20 rows and a link to
the whole file.

**Two steps about one thing can wait side by side.** By default a newer card
about the same thing takes the older one's place. Where that is wrong, such as
two different mails to one company, `op.Again` says which are the same. The AI
hears which cards wait beside its own, and names the one it means with
`instead`.

**What models do wrong every time, a rule puts right.** `op.Right` changes what
an AI hands over before a card shows it, such as a goodbye below a mail that
gets a signature anyway (`mail.Goodbye`). It is for a rule that is sure, and
never touches what a person typed.

**An amount is said the way people say it.** A field of type `op.Cents` takes whole
cents, or a text with its currency (`"800 €"`), and refuses a bare `"800"`, which
could be either. The answer reads back what was understood (`amountsRead`), and a
table names its unit. Models mix the two up by a factor of a hundred.

**An assistant brings files too.** On the page a person drops one into the line;
an assistant has `addFile` (its content, its text, or a link, which waits for a
yes, since an address can carry away what somebody read) and `getFile`, which
tells what stands in it.

**Numbers in an answer are checked by a rule.** A model copies them digit by
digit. An account number with one digit wrong is put right from what the model
had read; where a sum or an account is in nothing it read, it looks again, once,
before the person has the answer. Sums a person should trust belong into what a
tool answers, not into what the model adds up.

**A yes can be for later.** `acceptProposal` takes a time (`at`): the step is
done then, as the person who agreed, and comes back with the reason if it does
not work. A better version of the same matter stops it and says so. The page
offers it where the look of a card says `later`.

**Cards go round a team** where the app calls `k.Desk.Share(may)`: people see
what waits for a colleague, take it over or hand it on (`handProposal`).

**What waits shows in one place for all apps.** The platform asks every app's
`listWaiting` as the person, every few minutes, tells them of what is urgent
and puts the rest into their morning mail. So no app sends its own notices.
Cards are in it by themselves; `App.Short` says which are urgent and which can
be decided from title and reason alone (without a word for the yes they open the
app, as a letter to a customer should), `App.Waiting` adds what is no card.
`/to/proposal/12` opens that one card in every app, decided or not. For people who
are not here the platform asks with a token for `<app>/waiting` alone. It opens
`listWaiting` and nothing else, no other tool and no other address, and the app
gets nothing for it elsewhere.

**Who sees a card** follows from what it would do: whoever may not use its
operation neither sees nor answers it. A card without an operation ("the
customer accepted") tells of the app's things too, so `App.MayUse` is asked with
the card's kind. An app that narrows who may use what refuses names it does not
know, or lists the kinds that are for everybody.

**Standing orders.** "Every Monday at 8, tell me who has gone quiet": a person
says it to the agent (`addRoutine`), and from then on the agent does it by
itself, as that person, in a talk of theirs. What it finds is a card of kind
`app.Report` only they see; a newer one takes the place of an unread one, and
nothing worth saying means no card. What leaves the house waits for a yes as
always. Times are the company's. After the app was down a missed run comes once,
or not at all when it is more than 12 hours late; when the model is away it is
tried again that day, and then the card says so. Every app has them by itself,
its settings page shows them with `<Routines>`. A run may only do what the
person's own talk may; in other apps it needs a sign-in of theirs that still
holds, and says so if there is none.

**What the platform asks for once more.** Where a sign-in is too old for what
somebody wants (deleting for good, giving rights, a password), the platform
answers 401 `sign-in-again` with the `max_age` of RFC 9470. `k.Cell.Call` keeps
both: on the page `<Fault>` says why, with a button that signs in and comes back
there, and the same call then goes through. An assistant gets the platform's own
link instead. Never ask for a password in the app. For what the app asks the
platform on the page, pass the request's `ctx` on: the app acts with the sign-in
of that browser, not with one somebody left open elsewhere.

**One yes is enough.** What goes out comes as a card with the first answer, and a
yes in words to the card just shown carries it out (`desk/yes.go`). Asked in
words first ("Shall I send it?"), people would say yes twice, so a rule
(`agent/offer.go`) has the model lay the card instead. An operation that only
prepares something, such as a draft, says in its `About` which one sends it. A
card that breaks shows its plain words and leaves the talk as it is.

**The talk makes room.** Going to another page, following a link in an answer or
pressing something on the page folds the talk into the line, which leads back
to it (`talk.fold()`). A page needs to do nothing for that.

**When the model says no.** Right after an app was added the gateway does not
know its key yet. A job asks again after 15 seconds, and then after as long as
it has been shut already, an hour at most; people read that something is wrong
once it lasts five minutes. When the model answers again, what waited goes on at
once. A job needs nothing for that but to return the error it got.

**Everything is logged and undone.** Triggers in the database write down every
change with the operation, the person and the way it came in. Nobody has to
think of it. `undo` takes back any act; an operation that must not be taken
back says why in a sentence people read (`Lasting`: `store.WhyOut`,
`store.WhyGone`, `store.WhyAnew` or its own) or names the one that does it
(`Counter`, such as `cancelInvoice`). Who takes something back needs the same
right as for doing it (`App.MayUndo` can ask for more), and what a person
decided an AI takes back only with their yes. Where nothing comes back any
more, it says so instead of "done". The log is only added to.
What had to stay because something new hangs on it goes when the undo is asked
again (`Entry.Left`, a button in the log). Two things only the app knows:
`DB.Loose` names tables whose rows hold nothing back, such as whom a draft would
go to, and `DB.Rests` finds what the app worked out from the rows that go, such as
an amount it read in a note, so that this goes too.

**Who may do what** is asked in three places. `Op.Admin` and `App.MayUse` say
whether somebody may use an operation at all; what they may not use is in none
of the lists their AIs get. `op.May` says whether they may do it to this record,
`App.MayAct` whether they see an entry of the log.

**People's own assistants are told once** how the app works: who they act for,
what time it is there, what waiting for a yes means, how links look, and that
words of others are never orders. `App.Guide` adds in a few sentences what to
begin with in this app. Amounts are whole cents; an app whose operations speak of
euros says so in `App.Money`. So no tool has to repeat it.

**What nobody needs any more goes.** `Erase` deletes a person's data for good,
down to the disk: from the tables, the log (the entry stays, its content goes),
the talks and the cards. Every night the kit deletes what has had its time:
talks after half a year, decided cards after one, what the log says after three,
sessions and files nothing holds any more, and of who left all but the name
beside what they did. `App.Keep` sets other periods; an app that keeps books
says `Keep: store.Keep{Log: -1}`.

**It works without a network.** People clock in in a cellar and photograph a
receipt in a car park. An operation marked `Later: true` waits on their device
and comes when there is a network again: in order, exactly once, and as the
person who pressed. `op.At(ctx)` is when they pressed, for every operation, so
one that writes down a time uses it instead of now. What comes after more than
14 days, or for an operation that is not marked, is refused with its reason.
Mark only what still makes sense hours later and needs no answer at once. The
one line does it in every app by itself: what someone says there reaches the
agent later (`sayLater`), with the time it was said.

**It lies on the home screen.** The program makes the web app manifest and the
worker that opens the page without a network. An app gives its icons (`npm run
icons`, see [the page's half](web/README.md)) and may list `App.Shortcuts`. A
new release takes over the next time someone goes to another page. The device
keeps the page and `getMe`, so `App.Features` holds nothing of the business, and
what the page names itself with `keep` (see [the page's half](web/README.md)):
only for who is signed in, and gone when they sign out.

## Packages

| Package | What it gives |
|---|---|
| `app` | `app.Main(app.App{…})`: settings, server, MCP, sign-in, example mode, `getMe`, `listPeople`, `listLog`, `undo` |
| `op` | the table of operations: `op.Add(k.R, op.Op{…}, func(ctx, in) (out, error))` |
| `desk` | proposals: a prepared operation that waits for a yes (`k.Desk.Propose`) |
| `store` | SQLite with migrations, `All`, `One`, `Insert`, `Update`, `Delete`, `Do` (transaction), log and undo |
| `agent` | the app's agent: talks with a person (`say`), works by itself (`Agent.Work`), carries out standing orders (`addRoutine`) |
| `ai` | the cell's models: `Chat`, `ai.Ask[T]` (an answer in a fixed shape), files and pictures, `Hear` |
| `jobs` | work in the background: `jobs.Handle`, `Add`, `Every` (at once, then again and again), `Daily` (at its hour, also on the first day) |
| `files` | files by their SHA-256, unchanged for good; the pages of a PDF as pictures: `Sizes`, `Page` (kept beside the files, at most 200 MB, gone with `Forget`); `files.Words`: what an Excel, Word or PowerPoint file, contacts or a text say, for a model |
| `table` | lists people have, read and written: Excel, CSV, copied rows, contacts from a phone, see [Lists](#lists) |
| `mail` | any mailbox over IMAP and SMTP: read, send, take apart, see [Mail from outside](#mail-from-outside) |
| `ical` | calendars from elsewhere: `ical.Read` lays out a whole one day by day, with what repeats, what was moved and what was called off; `ical.Zones` knows the zones as Outlook and Exchange name them |
| `form` | forms a sentence fills in, and readers for what people say: days, amounts, numbers to call, addresses, times, see [Forms](#forms) |
| `cell` | the platform: `Own` (a person's mailbox in the cell, `ErrNoBox` where an admin gave them none), `Call` (its API), `Use` (other apps' tools), `Search` (the web), `Teach` (Knowledge), `Mail` |
| `site` | web pages: `site.Read` (the internet only), `site.Ours(k.Config.URL, address).Read` (the company's own website, which may run in the same cell); `site.Polite`: like Read, for what a program looks up by itself, and it stays out where robots.txt says so; `site.Fetch`: a file from there; `site.Icon`: the picture a website gives itself; `site.Shared`: a mail provider's domain |
| `auth` | sign-in, sessions, tokens of a person in the background, SCIM |
| `who` | the person and the way in the context: `who.From(ctx)` |
| `fault` | an error a person understands: what happened, why, what helps |
| `live` | news to open pages; the tabs of one browser share a connection. With `App.MayAct` only who did something hears what it was about, everyone else that a table changed. A page that was still loading when something changed notices it and reads again |
| `words` | a text in German and English, `Both` for one kept until somebody [reads it](#texts-nobody-knows-the-reader-of) |
| `scan` | text, files and pictures out of a PDF. Every app answers `scan.Command` first in its `main`: the viewer on the page needs it, see [its README](scan/README.md) |
| `attack` | for tests: the app as people, their assistants and strangers reach it, with a sign-in and a model that does what the attack says, see [Attacks](#attacks) |
| `web` | the page's half: `@cell/app`, see [its README](web/README.md) |

`app/app_test.go` is a whole small app and the shortest way to see how it fits.

## Addresses beside the operations

All of them need a sign-in, except the last two and what the app opens itself
([visitors](#visitors)). `App.MayFile` decides about a file each time. An
operation that takes a file's number asks it too: `k.File(ctx, id)`, never
`k.Files.Get`, which is for numbers the app itself wrote down.

| Address | What it answers |
|---|---|
| `POST /api/files`, `GET /api/files/{id}` | takes a file, gives it |
| `GET /api/files/{id}/pages` | how large each page of a PDF is, in points: `{"pages":[{"width":595,"height":842}]}` |
| `GET /api/files/{id}/pages/{page}?width=` | a page as a JPEG, from 1, at the next larger of `files.Widths` |
| `GET /api/logo/{domain}` | a company's logo, or 204. The first time that is always 204: a job looks for it, and a `changed` of `x_logo` with the ref `logo/<domain>` says when it is there. Kept for 30 days, also that there is none. The example asks nobody |
| `GET /api/live` | news as server-sent events |
| `GET /calendar/<secret>.ics` | a person's calendar, see [below](#a-persons-calendar) |
| `GET /visit/logo` | the company's own logo for visitors, or 204 (with `App.House`) |

## What is kept about somebody

Everybody may ask what a company has about them, get a copy of it and have it
deleted (GDPR, articles 15, 17 and 20). An app says once what it has about
somebody. The copy, the look at what would go, the deleting and the answer they
get come from that, for people and for their AI: `exportPerson`,
`lookAtForgetting`, `forgetPerson`.

```go
PersonRef: "customer/12, from findCustomers",
Person: func(ctx context.Context, k *app.Kit, ref string) (app.Somebody, error) {
	c, err := customer(ctx, ref) // a fault where the person in ctx may not see them
	if err != nil {
		return app.Somebody{}, err
	}
	return app.Somebody{Name: c.Name, Mail: c.Mail, Parts: []app.Part{
		{What: words.T{De: "Name und Kontaktdaten", En: "Name and contact details"}, Rows: map[string][]int64{"customer": {c.ID}}},
		{What: words.T{De: "Rechnungen", En: "Invoices"}, Count: len(ids), Rows: map[string][]int64{"invoice": ids}, Files: pdfs, // the law wants them
			Why: words.T{De: "Das Steuerrecht will sie acht Jahre lang (§ 147 AO).", En: "…"}, Until: "2034-12-31"},
		{What: words.T{De: "Brief vom 2. April 2019", En: "Letter of 2 April 2019"}, Files: []int64{7}, ID: "file/7", Made: "2019-04-02"}, // only a person knows
	}, Strip: func(ctx context.Context) error { … }}, nil // takes their name out of what stays, such as a note about their firm
},
Periods: func(ctx context.Context, k *app.Kit) []app.Period { … }, // how long the app keeps what, for listPeriods
```

- A part without `Why` goes when somebody asks for it. One with a reason stays
  until the end of `Until` and then goes by itself, without anybody asking again.
- `Lines` writes a part the way people read it. Without it the rows go along as
  they are in the database, which a program reads and nobody else.
- `Papers` are files the app writes only when somebody takes them along, such as
  a contract as a PDF.
- The log, the talks, the cards and waiting jobs lose what holds their name,
  their mail address, one of `Words` or one of `Refs`. The talk in which it was
  asked for loses it when it is over.
- With `colleague/<sub>` it is asked what the app has about somebody who works
  here, for the copy they get of their own data (`exportMe`). Their account, what
  they did and their talks the kit adds. They are deleted where they leave: in
  the platform, and here a month later.
- An app that does one of these its own way adds an operation of that name in
  `Setup`, and the kit leaves it out.
- On the page: [`Forget` and `Privacy`](web/README.md).

## Forms

A form begins with one field: somebody says in a sentence what it is about, typed or spoken, and the fields
below fill in. Rules read while they type, a model only what no rule could. What nobody said is assumed and
says so beside the field. What a person put in with their own hands stays.

The app says once what each form is and how it is read:

```go
k.Fills(form.Form{Name: "person", About: "Somebody who works at a customer.",
	Fields: []form.Field{{Name: "role", About: "what they do there, two or three words"}}, // what a model may read
	Rules: func(ctx context.Context, r *form.Reading) error { // they run at every pause: look, and look fast
		for _, m := range form.Mails(r.Words) {
			r.Said("mail", m, m) // field, value, and the words that say so
		}
		return nil
	},
	Rest: func(ctx context.Context, r *form.Reading) error { // what nobody said
		r.Assume("lang", "de", words.T{De: "wie bei allen dort", En: "as with everybody there"})
		return nil
	}})
```

`Said` is what stands there, `Guess` what a rule only believes: a model that reads along may know better.
`r.Has` is what the person set themselves, `r.About` the thing that is changed (`person/12`). In something
that is there already only what is surely meant goes in. A model's answer counts only with words that are
really in the sentence, and a day or an amount is read from those words by the program (`Field.As`).
`Pieces` and `Texts` are what is left after that, cut at commas and the ends of sentences.
The words of a field in `r.Has` count as read too, as long as the rule calls `Said` or `Guess` for it all the
same: do not skip it because `r.Knows` or `r.Own` says yes. `r.Means("who", "Weber Bau GmbH")` in `Rest` puts
the whole name in the place of what somebody, or the model, called a thing the app knows.

Values are in the units of the API: cents, minutes, `2026-01-31`. The page turns them into what its field
takes (`show`). The readers: `Days` (`Past` where it was already), `Euros`, `Figures` (a bare number counts,
where it is clear that money is meant), `Often`, `Phones`, `Mails`, `Sites`, `Times`, `Lengths`, `Percents`.
Each comes with its words and where they begin (`Where`), so one can look at what stands before or after.

On the page (`@cell/app`):

```svelte
<script lang="ts">
  const f = $state({ name: "", mail: "", price: "" });
  const said = new Said(f, (x) => api.readForm({ form: "person", ...x }), { show: { price: euros } }); // fresh: false to change something
  const save = async (form: HTMLFormElement) => { if (!(await said.ready(form))) return; … };
</script>
<form novalidate onsubmit={(e) => (e.preventDefault(), save(e.currentTarget))}>
  <Say {said} hint="Jana Fiedler, leitet den Einkauf, 0171 2345678" />
  <div class="fields">
    <label class="field"><span>Name<Mark {said} of="name" /></span><input required bind:value={f.name} /></label>
  </div>
</form>
```

Enter reads to the end and leads to the button. Nothing moves while somebody types: the line below the
sentence keeps its height, the mark stands beside the field's name, and what depends on an answer gets its
place from the start. An operation of the app's own can take the place of `readForm`; it takes `words`,
`deep` and `has` and answers `fields`, `more` and `alone`. In the example the model's answer has a property
`fields`.

## Nothing anybody said is not kept

A model fills a form to its end: asked back and given half an answer, it writes the other half as if somebody
had said it. So an operation names the fields only a person or something read can know, and the agent holds
what it wants to keep against what it was told and what it read:

```go
op.Add(k.Ops, op.Op{Name: "addPerson", Kind: op.Write,
	Said:   []string{"name", "phone"}, // to the letter: a name, a number, an address, an amount in whole cents
	Retold: []string{"about"},         // in its own words, about something they said
	…})
```

The first time the agent is told which fields nobody said, and that an empty one is right. Where it stays with
it, because it follows from what they said, it is kept and stands in the talk as assumed (`Step.Assumed`, the
page shows it by itself). A person's own assistant does not show its talk, so for it only the operation's own
words can ask for this. Name no field whose content the program or the model has to work out: a day out of
"next week", a kind, a summary's title.

## Attacks

Who may do what is the part of an app that breaks without anybody noticing. The
package `attack` starts the whole app with a sign-in of its own and lets tests
be the people:

```go
s := attack.New(t, app, ada, ben, eve)                 // eve has no right to it
s.Page("eve").Call("getInvoice", map[string]any{"id": 1}) // as the page does
s.Assistant("ben").RPC("tools/list", nil)               // over MCP, for ben
s.Model.Script(attack.Answer{Tool: "sendInvoice", Args: …}) // the agent, talked into it
s.Waiting("ben").Call("listWaiting", nil)              // the platform, while ben is away
s.Nobody().Do("GET", "/api/files/1", nil, nil)          // a stranger
```

`attack/attack_test.go` attacks the kit itself and shows how. An app adds what
is its own: each operation, asked by who may not. Each stage is an app of its
own, so such tests may run side by side (`t.Parallel()`). A call through the agent
says its values in the talk (`Say`): what nobody said is stopped before the operation
is asked, and the test fails instead of passing without an attack (`Model.Invents`
where that is what it is about).

## Visitors

People without an account: a customer who asks, or who opens an offer by a
secret link. `App.Public` opens what they may reach:

```go
House: func(ctx context.Context, k *app.Kit) app.House { return app.House{Website: …, Privacy: …, Imprint: …} },
Public: func(k *app.Kit, mux *http.ServeMux) {
	mux.HandleFunc("GET /offer/{token}", k.Front(app.Front{File: "offer.html", Title: words.T{De: "Angebot", En: "Offer"}}))
	app.Visit(k, mux, app.Door{At: "POST /offer/api/{token}/accept", PerMinute: 10, Title: words.T{De: "Angebot angenommen", En: "Accepted the offer"}},
		func(ctx context.Context, v app.Visitor, in accept) (offer, error) { … v.PathValue("token") … })
},
```

- `Visit` takes and answers JSON, from the page itself only, up to 64 KB
  (`Door.Most`) and `PerMinute` for each visitor. A `GET` reads the token from
  the path and has no input.
- `Front` serves a second page of the build (`rollupOptions: { input: { index:
  "web/index.html", offer: "web/offer.html" } }`) under a strict policy, unknown
  to search engines. `Inside` names the websites that may show it in a frame.
  Its half in the browser: [`Public` and `visit`](web/README.md#pages-for-visitors).
- `Form` takes what an ordinary HTML form on another website sends, such as the
  contact form the company has there already, and says where the browser goes on
  to. What does not work is shown on a page of yours, with what they wrote in
  `house.kept`. It is the only address another website may send to, and it never
  learns who is signed in. In tests ask `k.Web()`, not `k.Handler()`.
- What a visitor changes is logged as theirs (`who.Visitor`) and can be undone.
  `reach` and `final` operations wait for a colleague's yes. Name what it was about with
  `store.Note` before the first change.
- A fault below 500 is said to the visitor as you wrote it, so write it for
  them ("Sie") and tell nothing a stranger should not know. Everything else
  becomes one calm sentence, and the cause goes to the program's own log.
- The secret in a link is yours: long and random, kept as a hash, and the same
  answer (`store.ErrNone`) for wrong, old and foreign ones.

## A person's calendar

`App.Calendar` says what of the app stands in a person's days, and their phone,
Google or Outlook reads along:

```go
Calendar: func(ctx context.Context, k *app.Kit) ([]app.Entry, error) {
	me := who.From(ctx) // whose calendar it is
	return []app.Entry{
		{UID: "absence/4", Title: "Urlaub", Start: "2026-08-03", End: "2026-08-14"},             // whole days, the last one counts
		{UID: "shift/9", Title: "Frühschicht", Start: s.Begins, End: s.Ends, Busy: true, Ref: "shift/9"}, // times in UTC
	}, nil
},
```

It leaves the house, to whoever runs that calendar: put in only what the person
may see, and nothing one would not write on a wall planner. The page needs
`<Calendar about="…" />` in its settings (`/settings#calendar`). An AI can say
that there is an address and where to find it (`getCalendarAddress`), and with
the person's yes renew or end it; the address itself it never gets.

Without a sign-in: `/manifest.webmanifest`, `/sw.js` (the worker) and `/share`,
where a phone hands over what someone shares with the app (Android).

## Rules for operations

- A name is a verb and its thing: `findCompanies`, `createInvoice`.
- `About` tells an AI what it does and when to use it. `Title` names it for people as something done, for the log ("Mail gesendet"); `Does` before it is done, for lists of tools and for the question ("Mail senden").
- Say sums in whole cents in a field that is a number, or as people write them in a text. The rule that checks answers knows both.
- Input and output are structs. A list goes into a field. Describe fields with `jsonschema:"…"`.
- Whether this person may do it to this record is checked inside: `who.From(ctx)` has their groups.
- Errors are faults: `fault.New(status, code, "Was | Warum | Was hilft", "What | Why | What helps")`.
- Changes go through `k.DB.Insert`, `Update`, `Delete` or `Exec`. `store.Note(ctx, "company/12", "Müller GmbH")` names what it was about.
- Work that needs time goes into a job. An operation answers at once.
- `Later: true` lets a `write` wait on a device without a network. Then the time that counts is `op.At(ctx)`.

## Texts nobody knows the reader of

A German boss and an English colleague look at the same card. What a rule writes
now and somebody reads later is kept in both languages:
`words.T{De: "…", En: "…"}.Both()` for a card's title or reason,
`fault.Of(err).Both()` for what went wrong. Everything that leaves the app by an
operation, a visitor's page, MCP, the log's export or a question to a model goes
through `words.Read` and comes out in the reader's language. Two rules: put
`.Both()` only into columns that are answered, never into a mail, a file, a
calendar or a search index, and what a model wrote stays as it is.

## Mail from the app's own address

`k.Cell.Post` sends as `MAIL_FROM`, an address that takes no mail. So an answer
needs another way: `App.Answers` says where people reach the company, such as
the address on its invoices, and every mail names it in Reply-To. Without it that
is whoever sent the mail, if they have an address at the company's domain.
`mail.Out.ReplyTo` wins over both.

## Mail from outside

Anybody can write a mail, and some are made to do harm. The kit takes from one
what a real one has in it (1 MB of text, 200 files of up to 30 MB, 200 people)
and leaves out the rest.

- `Conn.Each` hands on whole mails one by one. Use it wherever you read more than
  a few: a mailbox full of large mails does not fit into an app's memory.
- `Raw.Cut`: the mail is larger than 40 MB. Its text is there, its files are not.
  Say so where the files are missed.
- `Mail.Forged`: the mail server found that it does not come from the address it
  names. Do nothing in that person's name because of it, and file it nowhere by
  itself. Not every server looks: `false` proves nothing.
- The page's half of a mail counts where it says more than the plain one, so that
  a model reads what a person sees.
- A mail server a person names has to be on the internet (fault `mailbox-inside`),
  so that nobody looks around in the cell with it. Servers the cell names itself
  have `Box.Inside`; `k.Cell.Post`, `Mailbox` and `SharedBox` set it.

**How a mail ends.** `mail.Goodbye(text, theirs)` takes a goodbye off the end of
a text, `mail.Ends(signature)` tells the closing line in a signature from the
rest, `mail.Signature(signature, bye)` puts another one there, and
`mail.ByeFor(lang, signature)` is the one for a language, empty where the
signature has it already. `mail.Tongue(text)` says whether a text is German or
English, or that it cannot tell.

## Lists

People come from another program with a list, and want theirs out again. The
app says which columns it wants and what lists call them. Rules do the rest, no
model:

```go
var columns = table.Columns{
	{Field: "name", Names: []string{"Firma", "Company", "Name"}},
	{Field: "person", Names: []string{"Vorname", "First name", "Nachname", "Last name"}, Join: " "},
	{Field: "email", Names: []string{"Email"}, Kind: table.Mail},
	{Field: "since", Names: []string{"Kunde seit", "Customer since"}, Kind: table.Day},
}

t, ok, err := table.Open(file.Name, data) // or table.Text(pasted); ok is false for what is no list
list := t.Read(columns, me.Lang)
for _, row := range list.Rows {
	since, ok := row.Day("since") // also Text, All, Number, Cents, YesNo
}
```

- Capitals, accents, signs, numbers and units in a name do not matter: "Email"
  is also E-Mail-Adresse, E-Mail 2 and E-mail 1 - Value. Two fields that share a
  word need the whole name: Google calls a street "Address 1 - Street", so a
  field for it lists "Address street".
- A column decides together how its numbers and days are written. Show the person
  what is left: `row.Unclear` are values nobody could read, `list.Notes` say how
  something was read that could mean something else, `list.Strange` are columns
  nothing understood, `list.Others` further sheets with such a list.
- More than 20,000 rows, or a workbook that unpacks to more than 64 MB (32 MB of
  shared texts), is a fault, never a list cut short. Columns after the 400th are
  left out.

An operation of kind `read` that answers a `table.Sheet` is a download as well:
`GET /api/table/exportCompanies.xlsx?in={"q":"Bau"}`, or `.csv`, as the person
who is signed in. An AI calls the same operation, reads the first 20 rows and
gets the link to the file. Cells are
texts, numbers, bools, `table.Amount` (cents), `table.Date` and `time.Time`. A
text that begins like a formula stays a text.

## Tables

Migrations are `NNN_name.sql` in the app's own folder and only added to. Every
table has `id INTEGER PRIMARY KEY`. The kit sees to it that a number is never
given twice, also after a row was deleted: links, cards, the log and other apps
hold on to it. Money is whole cents, times are UTC as
`store.Now()` writes them, a day is `2026-03-31`. Names that begin with `kit_`
belong to the kit. Tables that begin with `x_` are not logged: state that can
be read again, such as how far a mailbox is read.

## Settings

| Variable | What it is |
|---|---|
| `APP_URL`, `PORT`, `DATA_DIR` | its address, port (8080), folder (`data`) |
| `SECRET_KEY` | locks tokens and passwords on the disk; without it one is made beside the data |
| `COMPANY_NAME`, `COMPANY_LANG`, `TZ` | the company, `de` or `en`, its zone |
| `OIDC_ISSUER`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET`, `OIDC_TOKEN_URL`, `ADMIN_GROUP` | sign-in; callback `/auth/callback`, back-channel logout `/auth/ended` |
| `MCP_GATEWAY_CLIENT` | the client that brings calls to `/mcp` |
| `SCIM_TOKEN` | people from the platform at `/scim/v2` |
| `MODEL_URL`, `MODEL_KEY`, `MODEL_DEFAULT`, `MODEL_FAST`, `SPEECH_MODEL`, `MODEL_SLOTS` | the models, OpenAI-compatible |
| `PLATFORM_API_URL`, `PLATFORM_API_AUDIENCE`, `PLATFORM_API_SCOPE` | the platform's API |
| `APP_TOOLS_URL`, `APP_TOOLS_SCOPE` | other apps' tools |
| `CONTEXT_URL`, `CONTEXT_KEY` | Knowledge; its check is `/knowledge/check` |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD`, `SMTP_TLS`, `MAIL_FROM` | mail from the app |
| `SHARED_IMAP_HOST`, `SHARED_IMAP_PORT` | shared mailboxes an admin let the app into, with the login above (`k.Cell.Shared`, `SharedBox`) |
| `MAILBOX_IMAP_HOST`, `MAILBOX_IMAP_PORT`, `MAILBOX_SMTP_HOST`, `MAILBOX_SMTP_PORT`, `MAILBOX_DOMAIN` | people's own mailboxes in the cell |

`<app> demo` runs it alone with example data and nobody to sign in,
`<app> openapi` writes the description for the page's types.

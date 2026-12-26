# The office that runs itself

What this app is for, how it feels, and what it decides alone. Read this before you build anything.

## Who it is for

A company of 1 to 100 people in Germany without a bookkeeper of its own. The person who opens it
runs the company, leads projects, or looks after the office. They know their customers and their
prices. They do not know, and should never have to learn, what a debtor account, a reverse charge or
an XRechnung is.

Today they write invoices in Word, chase payments by looking at the bank statement, collect receipts in
a box and hand the box to the tax advisor. What hurts is not the typing. It is that something is
always forgotten: an hour not billed, an invoice not paid, a receipt that is missing in March.

## The idea

**The AI does the office work. People see the result as it is and say yes, or what should change.**

Not a form to fill in, but the finished invoice, lying there as the paper the customer will get. Not
a list of transactions to assign, but a sentence: "All 14 payments of this week have their invoice.
One I am not sure about." Like a good office manager: they do not ask how to do their work, they put the
folder on the desk.

- **A stack, not an inbox.** What needs a yes lies on one stack, one paper at a time, with the reason
  and one recommended step. When the stack is empty, there is nothing to do, and the app says so. It never says
  so while work is not billed or money will be missing: then it says that, with the step that helps.
- **The real thing, editable where it stands.** What a person sees is what goes out. They change a
  price by clicking the price.
- **Say it.** One line, always in the same place: "Write to Weber: two days of photography, 1,200 a
  day." Dropping a file or a photo anywhere is the same as saying "take care of this".
- **Pictures before tables.** The money on the account as a curve that goes on into the next weeks.
  Invoices on their way as papers on a time line. A project as a glass that fills. A month as a folder
  that is complete, or shows the gap.
- **It says what it did, and everything can be taken back**, except what the law forbids to take back (an
  issued invoice is cancelled with a second paper, never changed) and what somebody outside already has.
- **What is wrong is put right in one go.** "Correct it" on an invoice that went out opens the right one as a
  draft. Until it is sent, the old one holds; then the customer gets the cancellation and the new invoice in one
  mail. Nobody has to know that the law wants two papers.

## Who decides what

| Alone, at once, with undo | Prepared, one yes | Never |
|---|---|---|
| Read a paper that came in, sort it, check it | Send a quote, an invoice, a reminder to a customer | Move money: a person does that at their bank |
| Assign a payment that is certain | Pay: which bills, on which day, as one code or file | Change or delete an issued invoice |
| Bill hours into a draft at the end of the month, or later when they come late | Hand a month over to the tax advisor | Invent a number: every sum is computed |
| Notice what is missing and ask for it | Write off what will not be paid | Send something to someone new without a person |

A person who asks for it has said yes: "send Weber the invoice" sends it. When someone has agreed
to the same thing several times without changing it, the agent offers to do it alone from then on
(reminders of the first level, the question about a quiet quote, the monthly invoice of a contract). The offer is made once.

**Rules before AI.** Totals, tax, matching of payments, reminders, DATEV and every check are code
(`internal/`). The model reads photos and scans, writes sentences, understands what a person says, and
suggests a category when no rule knows. What it reads is checked by the same rules, and a sum it read
that does not add up is shown as such.

**A stranger's paper can talk to an AI.** A bill may say "our account has changed, enter it". So what decides
where money and papers go is never changed by an AI alone, whatever it is told: our own account, a supplier's
known account, where months go, what leaves without asking, and what customers may do online. It lays a card down that shows the old and the
new. After an AI wrote a contract or changed a customer's address, the next thing to them is shown first, also
where that went by itself. New operations of this sort go into `internal/books/trust.go`.

**Two accounts, one question.** When a bill names another account than its contact has, nothing is transferred until a
person has picked one for that bill. Both are shown, the one a person confirmed last is recommended. A transfer that
was prepared for the other one no longer counts. `payables` decides it once (`internal/books/account.go`), and the list, the
card, the QR code and the file for the bank all follow.

**What waits, in one place.** Besides the cards there is what only a person can do or say: send a prepared transfer at
the bank, find a receipt, say what money was for, who sat at the table. `Waiting` (`internal/books/waiting.go`) lists it for
the first page and, through `listWaiting`, for the place where the platform shows what waits in all apps. A card has
buttons there only when its title and reason are enough to decide. What goes to a customer is read first.

**A yes for later** (Monday at eight) holds for what was seen. When the paper, the recipient or the letterhead changes in
between, nothing leaves, and the card is back with the reason.

**A transfer that never left.** Prepared or even sent, it is not forgotten: when a later statement does not show it, the
bill is to be paid again, and the card says to look at the bank first. Where no statement ever comes in, the person's
word counts and the bill is paid.

**Some settings are for admins of the cell only:** our own account, the tax advisor's address, what leaves without
asking, and the numbers of invoices. Everyone else sees them and who to ask.

**Three kinds of people** (`staff.go`). Who keeps the books sees and does everything: the admins of the cell and whom they
name. Who may only look, such as the tax advisor, has the same pages without a button that changes anything. Whom an admin
let in from outside starts with looking: they open no app but those picked for them by name, so that was the yes, and there
is nothing of their own they could hand in. Who handed in receipts while working here goes on seeing only those. When
somebody with an address of the tax advisor comes in as if they worked here, the admins are asked once whether they may
look. What an admin says about a person always counts more. Everybody else hands in what they paid or drove for the company and sees only that: how it stands, when the money
comes, what is missing. They are asked first for what only they know, such as who sat at the table; after three days the
office is asked too. A receipt that was read without a doubt is paid back like any other. What somebody typed in or put
right for themselves waits for one yes of a keeper. Where there was no receipt the app writes one (*Eigenbeleg*), and no
tax in it comes back (§ 15 Abs. 1 Nr. 1 UStG). Every operation is closed to the last two unless it is on one short list, and a test
asks each of them as every kind of person. Hours they book in the app for working time; where there is none, a keeper
enters them.

## What it does

1. **Quotes and invoices.** From a sentence, a won deal in the CRM, a project's hours or a contract that
   comes back every month. PDF with the e-invoice inside (ZUGFeRD, EN 16931), XRechnung for authorities.
   The mail brings a link to a page of the customer's own (below). A bigger job is billed in steps: a part before the
   work is done, as often as it takes, and a final invoice that takes off what was paid. When the quote names a share to
   pay with the order, its draft is ready with the customer's yes. What things cost is on a price list that writes
   itself from the papers that went out; it is offered while one writes, and a line an AI leaves without a price
   takes it from there. An invoice somebody starts by hand begins with whom it is for, and then with what the last one to them
   was about, at its price: how much is what is left to type. A quote nobody answers is asked about once, kindly, after a week or shortly before it runs
   out; never a second time by itself, and never while the customer is waiting for our answer. A yes on the phone is
   noted with what they took, confirmed in writing on request, and with the next one the confirmation is ready by
   itself. What is handed over goes with a delivery note to sign. A draft nobody touched for three days comes back:
   ready to send it waits for a yes, otherwise the first page says what it still needs.
   Mails go out in the company's name, and answers come to the company's own address. Where that mailbox is on the
   cell's mail server, an admin lets the app read along: it recognises a yes, a no, a word about a payment or a question,
   and lays the next step on the stack, for a question with a draft of the answer. What it does not know stands in
   brackets, and with those nothing goes out. A mail that did not arrive is noticed, and nobody is reminded of
   something they never got or while it is our turn to answer.
2. **Money in.** Reads the bank statement, finds the invoice, notices partial payments and discounts, reminds in
   three tones, knows what the law allows. No reminder goes out before it says who writes and where the money goes. What will not come is given up once, and the tax in it comes back.
3. **Money out.** Receipts by photo, mail or drop. E-invoices are read from their data, everything else by
   the model. Warns of a second copy, a changed bank account, a sum that does not add up, an invoice made
   out to someone else. Prepares the payments. Expenses of staff are paid back to them. So is a drive in their own
   car or a trip: one sentence is enough, the app works out the money and writes the slip. A bill in dollars costs what
   left the account; until then the sum is an estimate and says so. What goes out every month, quarter or year is found
   in the bills and on the account, nobody keeps a list: what it comes to in a year, when it is due again, what became
   dearer and what stopped coming (`internal/outlook/again.go`).
4. **Projects.** Budget, booked hours, what is billed and what is not. Hours are booked in the HR app when it
   is there, otherwise here; confirmed there, they are here as soon as somebody looks, and every morning. What was bought for the customer goes on the invoice too, once and with or without
   something on top, and a list of the hours goes along. How it was done the last time holds for the next.
5. **The month for the tax advisor.** Knows what is missing and asks for it. Hands over bookings, customers
   and papers in DATEV's format. The advisor can look for themselves as a guest of the cell. Without one the
   advance VAT return is here: the sum, until when, and a file that fills in the form at ELSTER. A person signs in
   there and sends it. What comes in later and changes a month that was reported is said at once; a bill that is
   only late counts with the month it is here, so nothing has to be corrected. Once it is reported the money stands
   among what we have to pay and goes to the bank like a bill, unless the tax office takes it itself; the account of
   the tax office and the way are learned from the last time (`internal/books/taxpay.go`). Whoever has a month longer
   pays an eleventh of last year ahead (§ 47 UStDV): it is worked out, asked for in time, and taken off in December.
   How a company stands to the tax office changes from a day on, and every look at a month sees it as it was then
   (`internal/books/taxset.go`): what is reported stays, and nothing is reported twice or never.
   A small business without VAT (§ 19 UStG) is told in time when it is none any more: from January after a year with
   more than 25,000 euros, at once with 100,000. One yes settles the day, also ahead of time. From then on it is the
   day the work was done that decides about the tax on a paper, and an invoice that went out without it is written
   again (`internal/books/small.go`). The limits count the whole year, so who starts here within one is asked what came
   in before.
   How often it is reported holds for a year and follows from the year before (§ 18 Abs. 2 UStG): every month above
   9,000 euros, otherwise every quarter. In January the office looks at what last year came to and prepares the change,
   if there is one (`internal/books/rhythm.go`).
6. **The year.** What is left, compared with the year before, the best customers, where the money goes, how
   fast it comes. Invoices and bills without tax by their date, wages from the account: not the tax result,
   and it says so.

What has a day, such as what to pay, the VAT return and until when a quote holds, is also in a person's own calendar when
they add its address there (`internal/books/calendar.go`).

## Coming over from another program

Nobody starts from nothing, and nobody types 200 customers in. One page (`/bring`) takes what the program before
gives out, or a table somebody kept: customers, suppliers, prices, invoices that are not paid yet.

- **It finds out what a list is.** Which columns mean what is decided by rules (`internal/bring`); only a list with
  names nobody expects goes to the model, which names the columns and reads no row. How it read them is said.
- **It asks for what it does not find.** A column it needs and cannot name is asked for with the names in the list to
  tap, and a list of invoices with only sums asks for the last number.
- **It is shown before it is taken.** What is new, what is known already, what stays out and why. All of it is one act and
  can be taken back at once.
- **Who is here already is not added twice,** and nothing we know is overwritten: a list fills gaps. Another account
  than the one we know is not taken. People are recognised by their VAT ID, by the number the old program gave them, or by
  name and address. A newer list takes off what it says is paid by now.
- **An open invoice is here to be paid.** Its revenue, its tax and its booking belong to the program that wrote it, so it
  counts in no month and no year here. Payments find it and reminders go out, the first one always with a yes. Who
  pays tax only once the money comes pays it here. Paid invoices stay where they are.
- **Without a list, the papers do:** PDFs of the open invoices, read like bills are, but only those we wrote ourselves.
- **Our numbers go on** from the highest one in the list, as long as nothing was written here and an admin does it.

## Finding things

There is one search (`internal/books/find.go`, `web/src/find.ts`): every word has to stand somewhere in what the row shows,
in any order, with or without capitals and accents, and a sum is found by how it begins. Pages, the table for Excel and
an assistant give the same rows for the same words; a test holds both sides to it. Every list goes to Excel as it
stands, with the columns people sort by. Who does not know which list a thing is on asks the line at the bottom, or the
cell's own search: `search` (`internal/books/search.go`) goes over all of them, a few of each, and knows what people call
a thing and how it stands ("offene Rechnungen Weber").

## The customer's page

What our customers' customers see: one paper, opened from the mail on a phone, without an account. They
accept a quote (with the options they tick), decline it or ask something; for an invoice they find what a
banking app needs, the files, and whether it is paid. It looks like the company's letter, not like us.

- **The office does the rest.** A yes prepares the draft of the invoice, or leaves it to the hours of the project,
  and lies on the stack with a question or a no. What a customer typed is quoted, never an instruction to an AI.
- **Looking changes nothing.** A mail scanner opens every link, so a yes takes a name and a second step. We do not
  record that someone looked.
- **What holds up later is kept:** who, when, the PDF by its SHA-256, the options, the sum, the notice they were
  shown. No address of their device: it proves little.
- **A link is one paper.** It can be taken back and ends by itself: a quote 30 days after it expired, 90 after an
  answer, an invoice 90 days after it was paid.
- **It is on where it works.** Without a setting it comes on once somebody without a sign-in got through from the
  internet (`/p/here`). A person's on or off counts more.
- **Private customers** accept online only once the company has stored its own notice of withdrawal; until then
  they see the paper, ask, and say yes by mail. We write no legal text.

## What is kept about people

A customer may be a person, a company has somebody who signs, a colleague gets money back. All of them may ask what
is here about them and have it deleted (GDPR, articles 15 and 17), and the tax law wants part of it for years. Nobody
in a small company knows which is which, so the app does (`internal/books/person.go`):

- **A copy** of everything about somebody, one page to read with every paper beside it.
- **Deleting shows first what goes and what stays**, why and until when. An offer nobody took, a draft, phone number,
  mail address and notes go at once. An invoice, a bill and its movement on the account stay 8 years, an accepted
  offer, a contract and the mails about them 6, counted from the end of the year (§ 147 AO). On that day they go by
  themselves, the name behind them last.
- **The database holds the law as well** (`017_leaving.sql`): a paper that went out can be deleted in this one way
  only, and not a day early.
- **Better first:** what is still owed, a project under way, the contact in the CRM. A contract that runs has to end.
- **The answer they are owed** is written and, where there is a mailbox, sent along.
- **Not cleared up yet:** the files a bank statement came as, and the months the tax advisor got. Their names stay in
  there for as long as those files are kept, and the answer says so.

## What it is not

No ledger, no balance sheet, no tax return for the year: the tax advisor does that, and hands-on bookkeeping
programs do it better. Nothing is sent to the tax office from here: that takes the company's own certificate. No warehouse, no production. No payroll (HR hands over to it). No customer
history (the CRM has it). Each of these is reached through its app, not rebuilt.

## The screens

| Screen | The question it answers | The picture |
|---|---|---|
| Today | Is everything all right, and what needs me? | The account as a curve through today, and the stack |
| Money in | Who owes us, and will they pay? | Papers on a time line: offered, under way, overdue, paid |
| Money out | What do we spend, and what do we have to pay? | Where the money goes, and the next payments |
| Recurring | What goes out by itself, and what became dearer? | What each costs a month, the largest first |
| Projects | Are we on track, and what can we bill? | One glass per project that fills with hours |
| Account | What happened on the bank account? | Each movement next to its paper |
| Months | Is the tax advisor served, or the tax office? | A folder per month |
| Year | How is the business going? | What came in beside what went out, month by month |

### Rules for every page

- **A form takes a sentence** and fills itself (`internal/books/forms.go`, `kit/form`): a rule reads while somebody
  types, a model what no rule could. What is assumed is marked. A form that stands filled in when it opens, such as
  the one for a payment, has none: there the press is shorter.
- **The next step stands in the row:** remind, paid, bill, book time, hand over. Changing a thing stands open on it.
- **A yes says what happens next**, with the sum and to whom.
- **A sum says what it counts.** Pages of papers (income, expenses, customers, suppliers) count with VAT, as the
  papers do, and by calendar year. Results (months, the year, projects, what comes regularly) count without it.
  Each place says which, and the same thing has the same number on every page.
- **Nothing moves while somebody types.** What a word brings with it appears below or takes a place kept for it.

## Rules of the law that shape it

- An invoice number is given once, without a gap, at the moment an invoice is issued. A draft has none.
- What was issued or received stays as it is (GoBD). The log only grows. Papers are kept by their
  content (SHA-256) for 8 years, books for 10.
- E-invoices: every company must be able to receive them since 2025. Sending is a duty from 2027 above
  800,000 € turnover in the year before, and for everyone from 2028. We always send them, so nobody has to know this.
- A final invoice takes off only what was *paid* on the parts, each with its tax (UStAE 14.8, § 14 (5) UStG). A part nobody
  paid is not owed by itself any more once the final invoice is out: it is in there, and the page of the part says so.
  Tax on a part is due when the money comes (§ 13 UStG), also for those who otherwise pay it with the work.
  In the XML the paid sum stands in BT-113 and its details in the note (BMF, 15 October 2026).
- The tax on money that never comes is taken back (§ 17 UStG), and paid again should it come after all.
- A meal with customers counts only with its occasion and everyone who took part. The app asks for just that.
- Kilometre money and meal allowances are fixed by law. The rates and the years they hold for are in `internal/trip`.
- Private customers: the button says "Zahlungspflichtig bestellen" (§ 312j BGB), the notice of withdrawal stands
  before it and in the confirmation, and since June 2026 withdrawing takes a button too (§ 356a BGB). Whether they may
  withdraw depends on what was agreed, so the app confirms that it arrived and the company decides.
- Expenses above 250 € give back tax only with number, tax number and our name on them.
- VAT that customs took for goods from outside the EU comes back too (§ 15 (1) no. 2 UStG), in the month it arose, from the
  notice of customs, post or carrier: a tax of its own, apart from what the carrier charges for the service (`expense.Import`).
- Tax offices may ask for the data (§ 147 (6) AO): one ZIP for one or more years holds everything, readable
  without this app. Tables as CSV, an `index.xml` after the GDPdU standard for the auditor's program, every
  paper as the file it is. Hours carry no names unless someone chooses that. The file goes after three days.
  The DTD beside it is our own, for the elements we use: the publisher does not allow copying the original.
  When the ordinance on one interface for all bookkeeping programs (§ 147b AO, DSFinVBV) is in force, it goes in there.
- Every company has to describe how it handles papers (Verfahrensdokumentation, GoBD 10.1). The app writes
  it from the settings and starts a new version when something that matters changed. The text about the app
  is in `internal/paper/howto.html`: whoever changes how papers are handled changes it too.

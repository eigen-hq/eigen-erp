package books

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/amount"
	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// A model fills a form to its end. After a question and its answer it writes "Leistung pauschal, 1, 399.99,
// today" as if somebody had said all of it, and then the card had nothing to show as assumed. So what it wrote
// is held against what the person said in the talk: whatever they never said is assumed, and they see it
// before their yes. An assistant of their own says nothing about its talk; there only a name that says nothing
// is seen through.

// heard marks what an agent put on a paper that nobody said. was is the paper as it stood before.
func (b *Books) heard(ctx context.Context, was sales.Doc, in *Draft) error {
	if !byAI(ctx) {
		return nil
	}
	said, talks, err := b.saidInTalk(ctx)
	if err != nil {
		return err
	}
	var old sales.Line
	if len(was.Lines) > 0 {
		old = was.Lines[0]
	}
	if len(in.Lines) == 1 {
		l := &in.Lines[0]
		named := cmp.Or(strings.TrimSpace(l.Title), strings.TrimSpace(in.Title))
		switch {
		case named == "" || named == old.Title:
		case saysNothing(named):
			in.assumed = append(in.assumed, assumedVague)
		case talks && in.Project == 0 && !said.about(named):
			in.assumed = append(in.assumed, assumedWhat)
		}
		// The one price they named is the sum they named, wherever the agent wrote it down.
		if talks && in.Sum == 0 && l.Price > 0 && l.Price != old.Price && (l.Qty == 0 || l.Qty == amount.One) && l.Discount == 0 && !l.Optional && said.sum(l.Price) {
			in.Sum, in.SumIs, l.Price = l.Price, said.tax(), 0
		}
	}
	if !talks {
		return nil
	}
	in.untaxed = in.Sum > 0 && !saysTax.MatchString(said.text)
	if in.Kind != sales.Quote && in.Step != sales.Part && !in.From.IsZero() && in.From != was.From && !saysWhen.MatchString(said.text) {
		in.assumed = append(in.assumed, assumedWhen)
	}
	return nil
}

// spoken is all a person said in a talk, in small letters.
type spoken struct{ text string }

func (b *Books) saidInTalk(ctx context.Context) (spoken, bool, error) {
	talk := desk.Talk(ctx)
	if talk == 0 || who.From(ctx).Via != who.Chat {
		return spoken{}, false, nil
	}
	l, err := store.All[string](ctx, b.DB, `SELECT coalesce(body->>'$.text','') FROM kit_turn WHERE talk=? AND role='user' ORDER BY id DESC LIMIT 50`, talk)
	return spoken{folded(strings.Join(l, "\n"))}, err == nil && len(l) > 0, err
}

var (
	foldUmlauts = strings.NewReplacer("ä", "a", "ö", "o", "ü", "u", "ß", "ss")
	wordsIn     = regexp.MustCompile(`\pL+`)
	numbersIn   = regexp.MustCompile(`\d+(?:[.,]\d+)*`)
	saysNet     = regexp.MustCompile(`netto|\bnet\b|\bzzgl|zuzuglich|\bplus (?:vat|tax|mwst|umsatzsteuer|ust)\b`)
	saysGross   = regexp.MustCompile(`brutto|\bgross\b|\binkl|\bincl|\bdrin\b`)
	saysTax     = regexp.MustCompile(saysNet.String() + "|" + saysGross.String() + `|steuer|mwst|\bm\.\s?w|\bust\b|\bvat\b|\btax`)
	saysWhen    = regexp.MustCompile(`heute|gestern|morgen|\bjetzt|\bgerade|\bvorhin|\beben\b|woche|monat|\bjahr|(?:mon|diens|donners|frei|sams|sonn)tag|mittwoch|` +
		`today|yesterday|\bnow\b|\bjust\b|week|month|\byear|(?:mon|tues|wednes|thurs|fri|satur|sun)day|` +
		`\bjan(?:uar|uary)?\b|\bfeb|\bmarz\b|\bmarch\b|\bapril|\bmai\b|\bmay \d|\bjun[ie]|\bjul[iy]|\baug(?:ust)?\b|\bsep(?:t|\b)|\bo[kc]t(?:ober)?\b|\bnov(?:ember)?\b|\bde[zc](?:ember)?\b|` +
		`\b\d{1,2}\.\s?\d{1,2}\.|\d{4}-\d\d|\b\d{1,2}/\d{1,2}`)
	// empty are the words that say nothing about what was done.
	empty = strings.Fields(`leistung leistungen dienstleistung dienstleistungen arbeit arbeiten service services work works job pauschal pauschale pauschalbetrag betrag
		nach absprache vereinbarung vereinbart besprochen laut gemass wie auftrag rechnung invoice as agreed flat rate fee lump sum per for fur und and the die der das
		sonstige sonstiges diverse diverses allgemein allgemeine erbrachte general services rendered position posten item amount total gesamt gesamtbetrag`)
)

func folded(s string) string { return foldUmlauts.Replace(strings.ToLower(s)) }

// saysNothing is a name such as "Leistung pauschal": the law wants to read what was done.
func saysNothing(title string) bool {
	l := wordsIn.FindAllString(folded(title), -1)
	return len(l) > 0 && !slices.ContainsFunc(l, func(w string) bool { return !slices.Contains(empty, w) })
}

// about says whether they spoke of it: one word that says something begins like one of theirs, or stands in it.
func (s spoken) about(title string) bool {
	return slices.ContainsFunc(wordsIn.FindAllString(folded(title), -1), func(w string) bool {
		if len(w) < 4 {
			return len(w) == 3 && strings.Contains(s.text, w)
		}
		return !slices.Contains(empty, w) && strings.Contains(s.text, w[:min(len(w), 5)])
	})
}

// tax is what they said about the tax in a sum: net, gross, or nothing that is clear.
func (s spoken) tax() string {
	net, gross := saysNet.MatchString(s.text), saysGross.MatchString(s.text)
	switch {
	case net && !gross:
		return assumedNet
	case gross && !net:
		return assumedGross
	}
	return ""
}

// sum says whether they named this figure.
func (s spoken) sum(c amount.Cents) bool {
	return slices.ContainsFunc(numbersIn.FindAllString(s.text, -1), func(n string) bool {
		x, err := amount.Parse(n)
		return err == nil && x == c
	})
}

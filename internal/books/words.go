package books

import (
	"context"
	"fmt"

	"github.com/eigen-hq/eigen-erp/internal/sales"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

func (b *Books) lang(ctx context.Context) string {
	if l := who.From(ctx).Lang; l != "" {
		return l
	}
	return b.Lang()
}

// langOf is the language a customer gets their papers in.
func (b *Books) langOf(ctx context.Context, partner int64) (string, error) {
	p, err := b.partner(ctx, partner)
	if p.Lang == "" {
		p.Lang = "de"
	}
	return p.Lang, err
}

func (b *Books) gap(ctx context.Context, g sales.Gap) Gap { return Gap{g, gapWords(g).In(b.lang(ctx))} }

// gapWords says what is missing on a paper.
func gapWords(g sales.Gap) words.T {
	switch g.Name {
	case "seller-address":
		return text("Die Anschrift der eigenen Firma fehlt.", "Your own company's address is missing.")
	case "seller-tax":
		return text("Die eigene Steuernummer oder USt-IdNr. fehlt.", "Your own tax number or VAT ID is missing.")
	case "seller-iban":
		return text("Das eigene Bankkonto fehlt, auf das gezahlt werden soll.", "Your own bank account to pay to is missing.")
	case "seller-phone":
		return text("Eure Telefonnummer fehlt. Behörden nehmen eine Rechnung nur mit ihr an.", "Your phone number is missing. Authorities take an invoice only with it.")
	case "seller-email":
		return text("Eure Mailadresse fehlt. Behörden nehmen eine Rechnung nur mit ihr an.", "Your mail address is missing. Authorities take an invoice only with it.")
	case "buyer-email":
		return text("Die Mailadresse des Kunden fehlt. Ohne sie weist seine Software die E-Rechnung ab.", "The customer's mail address is missing. Without it their software turns the e-invoice away.")
	case "buyer-name":
		return text("Es steht noch nicht darauf, für wen es ist.", "It does not say yet who it is for.")
	case "buyer-address":
		return text("Die Anschrift des Kunden fehlt.", "The customer's address is missing.")
	case "buyer-vat-id":
		return text("Die USt-IdNr. des Kunden fehlt. Ohne sie fällt hier deutsche Steuer an.", "The customer's VAT ID is missing. Without it German tax applies.")
	case "buyer-vat-id-reverse":
		return text("Die USt-IdNr. des Kunden fehlt. Weil er die Steuer hier selbst zahlt, nimmt seine Software die E-Rechnung nur mit ihr an.", "The customer's VAT ID is missing. As they pay the tax here themselves, their software takes the e-invoice only with it.")
	case "seller-vat-id":
		return text("Eure USt-IdNr. fehlt. Auf eine Rechnung ohne deutsche Steuer ins Ausland gehört sie. Ihr bekommt sie kostenlos beim Bundeszentralamt für Steuern.", "Your VAT ID is missing. It belongs on an invoice that goes abroad without German tax. You get one free of charge from the Bundeszentralamt für Steuern.")
	case "when-done":
		return text("Es fehlt, wann die Arbeit gemacht wurde.", "It is missing when the work was done.")
	case "no-lines":
		return text("Es steht noch keine Leistung darauf.", "There is nothing listed on it yet.")
	case "line-title":
		return text(fmt.Sprintf("In Zeile %d fehlt, wofür sie ist.", g.Line), fmt.Sprintf("Line %d does not say what it is for.", g.Line))
	case "line-qty":
		return text(fmt.Sprintf("In Zeile %d fehlt die Menge.", g.Line), fmt.Sprintf("Line %d has no quantity.", g.Line))
	case "line-vat":
		return text(fmt.Sprintf("In Zeile %d fehlt die Steuer.", g.Line), fmt.Sprintf("Line %d has no tax.", g.Line))
	case "line-optional":
		return text(fmt.Sprintf("Zeile %d ist nur ein Vorschlag, der auf keine Rechnung gehört.", g.Line), fmt.Sprintf("Line %d is only an option, which does not belong on an invoice.", g.Line))
	case "small-mixed":
		return text("Mit und ohne Steuer geht nicht auf einem Papier.", "With and without tax does not go on one paper.")
	case "less-than-paid":
		return text("Der Kunde hat schon mehr angezahlt, als hier steht. Nimm auf, was noch fehlt, oder storniere eine Abschlagsrechnung und schreib sie kleiner neu.", "The customer has paid more in advance than this comes to. Add what is still missing, or cancel a progress invoice and write it again for less.")
	case "negative":
		return text("Die Summe liegt unter null. Dafür ist eine Stornorechnung da.", "The total is below zero. A cancellation is there for that.")
	}
	return text("Es fehlt noch etwas.", "Something is still missing.")
}

package books

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/app"
)

// DemoModel answers a few sentences in the example, where no model is connected. It works through the
// same operations as a real one; it only understands much less.
func DemoModel(*app.Kit) http.RoundTripper { return demoModel{} }

type demoModel struct{}

type demoMsg struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
	Calls   []struct {
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	} `json:"tool_calls"`
}

func (m demoMsg) text() string {
	var s string
	if json.Unmarshal(m.Content, &s) == nil {
		return s
	}
	var parts []struct {
		Text string `json:"text"`
	}
	_ = json.Unmarshal(m.Content, &parts)
	for _, p := range parts {
		s += p.Text + "\n"
	}
	return s
}

func (demoModel) RoundTrip(r *http.Request) (*http.Response, error) {
	var in struct {
		Messages []demoMsg `json:"messages"`
		Tools    []struct {
			Function struct {
				Name       string `json:"name"`
				Parameters struct {
					Properties map[string]any `json:"properties"`
				} `json:"parameters"`
			} `json:"function"`
		} `json:"tools"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return nil, err
	}
	text, tool, args := demoAnswer(in.Messages)
	if len(in.Tools) == 1 && in.Tools[0].Function.Name == ai.Answer && in.Tools[0].Function.Parameters.Properties["fields"] != nil {
		text, tool, args = "", ai.Answer, map[string]any{"fields": []any{}} // a sentence for a form (forms.go): the rules read what there is
	}
	delta := map[string]any{"content": text}
	if tool != "" {
		raw, _ := json.Marshal(args)
		delta = map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "c" + strconv.Itoa(len(in.Messages)), "type": "function", "function": map[string]any{"name": tool, "arguments": string(raw)}}}}
	}
	raw, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": delta}}})
	body := "data: " + string(raw) + "\n\ndata: [DONE]\n\n"
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

var (
	demoHours  = regexp.MustCompile(`(?i)(\d+(?:[.,]\d+)?)\s*(?:stunden|std|hours|h\b)`)
	demoSum    = regexp.MustCompile(`(?i)(\d+(?:[.,]\d{1,2})?)\s*(?:€|euro)|€\s?(\d+(?:\.\d{1,2})?)`)
	demoSend   = regexp.MustCompile(`(?i)\b(schick|send)`)
	demoBill   = regexp.MustCompile(`(?i)rechnung|berechne|rechne|invoice|bill`)
	demoOwed   = regexp.MustCompile(`(?i)schuld|offen|überfällig|säumig|gezahlt|bezahlt|owe|overdue|late|paid`)
	demoYear   = regexp.MustCompile(`(?i)\bjahr|\byear|beste[nr]? kunde|best customer`)
	demoStands = regexp.MustCompile(`(?i)wie steh|lage|konto|geld|reicht|how .*(do|stand)|money|account`)
	demoGerman = regexp.MustCompile(`(?i)\b(der|die|das|und|wer|wie|ist|schreib|bitte|uns|eine|dem|für|stunden|rechnung)\b`)
	demoNames  = map[string]string{"weber": "Architekturbüro Weber", "lindgren": "Café Lindgren", "café": "Café Lindgren", "klee": "Buchhandlung Klee", "bibliothek": "Stadtbibliothek Köln", "library": "Stadtbibliothek Köln", "duval": "Atelier Duval SARL"}
)

func demoAnswer(l []demoMsg) (text, tool string, args any) {
	asked := ""
	for _, x := range l {
		if x.Role == "user" {
			asked, _, _ = strings.Cut(x.text(), "\n\n[") // below it the kit says how the cards stand
		}
	}
	say := func(de, en string) string {
		if demoGerman.MatchString(asked) {
			return de
		}
		return en
	}
	last := l[len(l)-1]
	if last.Role == "tool" {
		name := ""
		for _, x := range l {
			if len(x.Calls) > 0 {
				name = x.Calls[0].Function.Name
			}
		}
		var d struct {
			ID int64 `json:"id"`
		}
		if name == "createDocument" && demoSend.MatchString(asked) && json.Unmarshal([]byte(last.text()), &d) == nil && d.ID != 0 {
			return "", "sendDocument", map[string]any{"id": d.ID}
		}
		return demoResult(name, last.text(), say), "", nil
	}
	low := strings.ToLower(asked)
	h := demoHours.FindStringSubmatch(asked)
	who := ""
	for k, v := range demoNames {
		if strings.Contains(low, k) {
			who = v
		}
	}
	switch {
	case demoBill.MatchString(asked) && strings.Contains(low, "hotel"):
		return "", "billProject", map[string]any{"project": 3}
	case who != "" && h != nil:
		n, _ := strconv.ParseFloat(strings.Replace(h[1], ",", ".", 1), 64)
		return "", "createDocument", map[string]any{"customer": map[string]any{"name": who}, "title": say("Arbeiten nach Aufwand", "Work by the hour"),
			"lines": []any{map[string]any{"title": say("Arbeit in Werkstatt und vor Ort", "Work in the shop and on site"), "qty": n, "unit": "hour", "price": 68}}}
	case who != "" && demoBill.MatchString(asked) && demoSum.MatchString(asked):
		m := demoSum.FindStringSubmatch(asked)
		n, _ := strconv.ParseFloat(strings.Replace(m[1]+m[2], ",", ".", 1), 64)
		return "", "createDocument", map[string]any{"customer": map[string]any{"name": who}, "sum": n}
	case demoYear.MatchString(asked):
		return "", "getYear", map[string]any{}
	case demoOwed.MatchString(asked):
		return "", "listDocuments", map[string]any{"state": "overdue"}
	case demoStands.MatchString(asked):
		return "", "getToday", map[string]any{}
	}
	return say("In diesem Beispiel ist kein KI-Modell verbunden, deshalb verstehe ich nur ein paar Sätze. Probier „Schreib Weber eine Rechnung über 12 Stunden“ oder „Wer schuldet uns noch Geld?“.",
		"No AI model is connected in this example, so I only understand a few sentences. Try \"Write Weber an invoice over 12 hours\" or \"Who still owes us money?\"."), "", nil
}

func demoResult(tool, raw string, say func(de, en string) string) string {
	switch tool {
	case "getToday":
		var v struct {
			Says string `json:"says"`
		}
		_ = json.Unmarshal([]byte(raw), &v)
		return v.Says
	case "getYear":
		var v Year
		_ = json.Unmarshal([]byte(raw), &v)
		out := v.Says
		for i, c := range v.Customers[:min(3, len(v.Customers))] {
			if i == 0 {
				out += "\n\n" + say("Am meisten kam von:", "Most came from:") + "\n"
			}
			out += fmt.Sprintf("\n- [%s](#partner/%d): %s", c.Name, c.ID, c.Sum.Text(say("de", "en"), "EUR"))
		}
		return out + "\n\n" + v.Means
	case "listDocuments":
		var v struct {
			Papers []DocumentLine `json:"papers"`
		}
		_ = json.Unmarshal([]byte(raw), &v)
		if len(v.Papers) == 0 {
			return say("Niemand ist zu spät. Alles, was fällig war, ist bezahlt.", "Nobody is late. Everything that was due is paid.")
		}
		out := say("Diese Rechnungen sind überfällig:", "These invoices are overdue:") + "\n"
		for _, d := range v.Papers {
			rest := d.Gross - d.Paid
			out += fmt.Sprintf("\n- [%s](#document/%d): %s, %s", d.Name, d.ID, rest.Text(say("de", "en"), "EUR"), say(fmt.Sprintf("seit %d Tagen", d.Late), fmt.Sprintf("for %d days", d.Late)))
		}
		return out + "\n\n" + say("Die Erinnerungen liegen auf der Startseite bereit.", "The reminders are ready on the home page.")
	case "sendDocument":
		return say("Die Rechnung ist fertig. Was ich angenommen habe, steht auf der Karte; mit deinem Ja geht sie hinaus.", "The invoice is ready. What I assumed is on the card; with your yes it goes out.")
	case "createDocument", "billProject":
		var v DocumentView
		if json.Unmarshal([]byte(raw), &v) != nil || v.ID == 0 {
			break
		}
		return say(fmt.Sprintf("Der Entwurf für [%s](#document/%d) ist fertig: %s ohne Steuer. Schau kurz drüber, dann geht er raus.", v.Doc.Buyer.Name, v.ID, v.Net.Text("de", "EUR")),
			fmt.Sprintf("The draft for [%s](#document/%d) is ready: %s without tax. Take a quick look, then it goes out.", v.Doc.Buyer.Name, v.ID, v.Net.Text("en", "EUR")))
	}
	return say("Das hat gerade nicht geklappt. Im Beispiel verstehe ich nur wenig.", "That did not work just now. I only understand little in the example.")
}

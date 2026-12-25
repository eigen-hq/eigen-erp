package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/scan"
	"github.com/eigen-hq/eigen-kit/site"
	"github.com/eigen-hq/eigen-kit/words"
)

// On the page a person drops a file into the line. An assistant has no page: it brings a file with addFile
// and reads one with getFile.

const (
	inline  = 5 << 20 // what comes inside a call; it lies in memory several times on its way
	maxCall = 8 << 20 // a whole call of an assistant
	portion = 16_000  // characters of a file at a time
	readAll = 2 << 20 // of one file
)

type bringIn struct {
	Name string `json:"name,omitempty" jsonschema:"with its ending, such as Price list 2027.pdf. With link it may be left out"`
	Text string `json:"text,omitempty" jsonschema:"what is in it, for plain text: csv, vcf, txt, md"`
	Data string `json:"data,omitempty" jsonschema:"what is in it as base64, for any other kind, up to 5 MB"`
	Link string `json:"link,omitempty" jsonschema:"instead: where it lies on the internet, open to everybody, up to 20 MB"`
}

// Brought is a file that is here now.
type Brought struct {
	File files.File `json:"file"`
	Says string     `json:"says"`
}

type fileIn struct {
	ID    int64 `json:"id" jsonschema:"the file's number"`
	After int   `json:"after,omitempty" jsonschema:"to read on: more from the answer before"`
}

// InWords is what stands in a file.
type InWords struct {
	File files.File `json:"file"`
	URL  string     `json:"url" jsonschema:"where the person opens it"`
	Text string     `json:"text"`
	More int        `json:"more,omitempty" jsonschema:"it goes on: call again with after set to this"`
	Says string     `json:"says,omitempty"`
}

func (k *Kit) bringing() {
	op.Add(k.R, op.Op{Name: "addFile", Kind: op.Write, Rare: true, Title: words.T{De: "Datei gebracht", En: "Brought a file"}, Does: words.T{De: "Datei bringen", En: "Bring a file"},
		About: "Brings a file in from outside, such as a price list, a list of contacts or a paper to attach: with its content, or from a link. It answers the file's number, which the calls that take a file want. By itself nothing is done with it."},
		func(ctx context.Context, in bringIn) (Brought, error) {
			name, data, err := in.open(ctx)
			if err != nil {
				return Brought{}, err
			}
			f, err := k.Files.Put(ctx, name, bytes.NewReader(data))
			return Brought{File: f, Says: "It is here, and nothing has been done with it yet: give its id to the call that needs it."}, err
		},
		// Whoever writes an address can hide in it what they read here. So a person sees where it leads.
		op.Asks("Fetching it from a link", func(_ context.Context, in bringIn) bool { return in.Link != "" }),
		op.Card(func(_ context.Context, in bringIn) (string, string) {
			return words.T{De: "Eine Datei aus dem Internet holen: " + in.Link, En: "Fetch a file from the internet: " + in.Link}.Both(), ""
		}))
	op.Add(k.R, op.Op{Name: "getFile", Kind: op.Read, Title: words.T{De: "Datei gelesen", En: "Read a file"},
		About: "What stands in a file here, as text: a PDF, Word, Excel, a presentation, a list. A long one comes in parts. For what a paper of ours or of somebody else really says, such as a price."},
		func(ctx context.Context, in fileIn) (InWords, error) {
			f, err := k.File(ctx, in.ID)
			if err != nil {
				return InWords{}, err
			}
			out := InWords{File: f, URL: fmt.Sprintf("%s/api/files/%d", strings.TrimRight(k.Config.URL, "/"), f.ID)}
			text, err := k.inWords(ctx, f)
			if err != nil {
				return out, err
			}
			out.Text, out.More = part(text, in.After)
			return out, nil
		})
}

// open is the file somebody brings: its name and its content.
func (in bringIn) open(ctx context.Context) (string, []byte, error) {
	name := strings.TrimSpace(in.Name)
	n := 0
	for _, s := range []string{in.Text, in.Data, in.Link} {
		if s != "" {
			n++
		}
	}
	if n != 1 {
		return "", nil, fault.Bad("Was ist in der Datei? | Es braucht genau eines: ihren Text, ihren Inhalt oder einen Link. | ", "What is in this file? | It takes exactly one of text, data and link. | Call it again with one of them.")
	}
	if name == "" && in.Link == "" {
		return "", nil, fault.Bad("Wie heißt die Datei? | An der Endung sehe ich, was es ist. | Nenn einen Namen wie Preisliste.pdf.", "What is this file called? | Its ending says what it is. | Give it a name such as Price list.pdf.")
	}
	switch {
	case in.Text != "":
		return name, []byte(in.Text), nil
	case in.Data != "":
		s := in.Data
		if _, rest, ok := strings.Cut(s, ";base64,"); ok && strings.HasPrefix(s, "data:") {
			s = rest
		}
		s = strings.TrimRight(strings.NewReplacer("\n", "", "\r", "", " ", "", "-", "+", "_", "/").Replace(s), "=")
		if base64.RawStdEncoding.DecodedLen(len(s)) > inline {
			return "", nil, fault.New(413, "file-too-big", "Diese Datei ist zu groß für einen Aufruf. | So nehme ich bis zu 5 MB. | Gib mir einen Link, oder zieh sie in der App in die Zeile.", "This file is too big for a call. | I take up to 5 MB this way. | Give me a link to it, or the person drops it into the line in the app.")
		}
		data, err := base64.RawStdEncoding.DecodeString(s)
		if err != nil {
			return "", nil, fault.Bad("Der Inhalt dieser Datei kam nicht heil an. | | Schick sie noch einmal, oder gib mir einen Link.", "The content of this file did not arrive whole. | data has to be base64, all of it. | Send it once more, or give me a link.").With(err)
		}
		return name, data, nil
	}
	data, there, err := site.Fetch(ctx, in.Link, files.Max)
	if name == "" {
		name = there
	}
	switch {
	case errors.Is(err, site.ErrPage):
		return "", nil, fault.New(422, "link-is-a-page", "Dort liegt keine Datei, sondern eine Seite. | Meist muss man sich dort erst anmelden, und das kann ich nicht. | Nimm einen Link, der für alle offen ist, oder zieh die Datei in der App in die Zeile.",
			"There is a page at this address, not a file. | Most often one has to sign in there first, which I cannot. | Use a link that is open to everybody, or the person drops the file into the line in the app.")
	case errors.Is(err, site.ErrBig):
		return "", nil, fault.New(413, "file-too-big", "Diese Datei ist zu groß. | Ich nehme Dateien bis 20 MB. | Teil sie auf oder nimm eine kleinere Fassung.", "This file is too big. | I take files up to 20 MB. | Split it or use a smaller version.")
	case err != nil:
		return "", nil, fault.New(422, "link-does-not-open", "Unter diesem Link bekomme ich keine Datei. | Er führt nirgendwohin, oder nicht ins Internet. | Sieh ihn dir noch einmal an, oder zieh die Datei in der App in die Zeile.",
			"I get no file at this link. | It leads nowhere, or not to the internet. | Look at it once more, or the person drops the file into the line in the app.").With(err)
	}
	return name, data, nil
}

// inWords is what stands in a file, however it was made.
func (k *Kit) inWords(ctx context.Context, f files.File) (string, error) {
	_, data, err := k.Files.Read(ctx, f.ID)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(f.Mime, "image/") {
		return "", noWords()
	}
	if f.Mime != "application/pdf" {
		return files.Words(f.Name, data, readAll)
	}
	p, err := scan.Read(ctx, data, false)
	switch {
	case errors.Is(err, scan.ErrLocked):
		return "", fault.New(422, "file-locked", "Diese Datei ist mit einem Passwort gesperrt. | Ohne das Passwort liest sie niemand. | Öffne sie selbst und speichere sie ohne Passwort.",
			"This file is locked with a password. | Nobody reads it without. | The person can open it and save it without a password.")
	case errors.Is(err, scan.ErrHeavy):
		return "", fault.New(413, "file-too-big", "Diese Datei ist zu groß, um sie hier zu lesen. | | Teil sie auf, oder öffne sie selbst.", "This file is too big to read here. | | Split it, or the person opens it themself.")
	case err != nil:
		return "", fault.New(422, "file-broken", "Diese Datei ist beschädigt. | Beim Speichern oder Übertragen ist etwas verloren gegangen. | Speichere sie neu und gib sie mir noch einmal.",
			"This file is damaged. | Something was lost when it was saved or sent. | Save it anew and bring it again.").With(err)
	case p.Scanned():
		return "", noWords()
	}
	return p.Text, nil
}

func noWords() error {
	return fault.New(422, "file-has-no-words", "Diese Datei ist ein Bild. | Darin steht kein Text, den ich herausholen kann. | Öffne sie selbst.",
		"This file is a picture. | There is no text in it that could be taken out. | The person has to open it and tell you what it says.")
}

// part is a piece of a long text from after so many bytes on, and where the next begins; 0: it was the last.
func part(s string, after int) (string, int) {
	after = min(max(after, 0), len(s))
	for after < len(s) && !utf8.RuneStart(s[after]) {
		after++
	}
	s = s[after:]
	if len(s) <= portion {
		return s, 0
	}
	end := portion
	if i := strings.LastIndexByte(s[:end], '\n'); i > portion/2 {
		end = i + 1
	}
	for !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end], after + end
}

package files

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/internal/markup"
	"github.com/eigen-hq/eigen-kit/table"
)

var (
	unreadable = fault.New(415, "file-unreadable",
		"Diese Datei kann ich nicht lesen. | Ihr Format kenne ich nicht. | Speichere sie als PDF, Word, Excel oder Text und gib sie mir noch einmal.",
		"I cannot read this file. | I do not know its format. | Save it as PDF, Word, Excel or text and give it to me again.")
	broken = fault.New(422, "file-broken",
		"Diese Datei ist beschädigt. | Beim Speichern oder Übertragen ist etwas verloren gegangen. | Speichere sie neu und gib sie mir noch einmal.",
		"This file is damaged. | Something was lost when it was saved or sent. | Save it anew and give it to me again.")
)

// Words is what a file says, for a model that reads neither Excel nor Word: a workbook sheet by sheet
// with its rows, a letter with its paragraphs and tables, a presentation slide by slide, contacts as
// a table, and a text whatever program wrote it. It ends after so many bytes and says so. Pictures
// and PDFs go to a model as they are.
func Words(name string, data []byte, most int) (string, error) {
	if s, more, ok, err := table.AsText(name, data, most); ok || err != nil {
		return cut(s, most, more), err
	}
	if s, ok := table.Decode(data); ok {
		return cut(s, most, false), nil
	}
	if !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return "", unreadable
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", broken.With(err)
	}
	var parts []string
	slides := has(z, "ppt/presentation.xml")
	switch {
	case has(z, "word/document.xml"):
		parts = []string{"word/document.xml"}
	case slides:
		if parts, err = slidesOf(z); err != nil {
			return "", broken.With(err)
		}
	default:
		return "", unreadable
	}
	var b strings.Builder
	all := io.LimitedReader{N: 64 << 20} // unpacked, for all slides together
	for i, p := range parts {
		if slides {
			b.WriteString("Slide " + strconv.Itoa(i+1) + ":\n")
		}
		f, err := z.Open(p)
		if err != nil {
			return "", broken.With(err)
		}
		all.R = f
		err = prose(&all, &b, most)
		_ = f.Close()
		if err != nil {
			return "", broken.With(err)
		}
		if b.Len() > most {
			break
		}
		b.WriteByte('\n')
	}
	return cut(strings.TrimSpace(b.String()), most, false), nil
}

// cut ends a text after so many bytes, between two letters, and says that there was more.
func cut(s string, most int, more bool) string {
	if len(s) > most {
		for most > 0 && !utf8.RuneStart(s[most]) {
			most--
		}
		s, more = s[:most], true
	}
	if more {
		s += "\n[the rest is left out]"
	}
	return s
}

func has(z *zip.Reader, name string) bool {
	f, err := z.Open(name)
	if err == nil {
		_ = f.Close()
	}
	return err == nil
}

// slidesOf are the slides in the order they are shown.
func slidesOf(z *zip.Reader) ([]string, error) {
	read := func(name string, v any) error {
		f, err := z.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		return xml.NewDecoder(io.LimitReader(f, 1<<20)).Decode(v)
	}
	var show struct {
		Slides []struct {
			ID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sldIdLst>sldId"`
	}
	var links struct {
		All []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := errors.Join(read("ppt/presentation.xml", &show), read("ppt/_rels/presentation.xml.rels", &links)); err != nil {
		return nil, err
	}
	to := map[string]string{}
	for _, l := range links.All {
		to[l.ID] = strings.TrimPrefix(path.Join("/ppt", l.Target), "/")
		if strings.HasPrefix(l.Target, "/") {
			to[l.ID] = strings.TrimPrefix(l.Target, "/")
		}
	}
	var out []string
	for _, s := range show.Slides {
		if to[s.ID] != "" {
			out = append(out, to[s.ID])
		}
	}
	return out, nil
}

// prose writes the words of a Word document or a slide, which call their parts the same: a paragraph
// a line, a table's row a line with tabs between its cells. It stops once there are enough.
func prose(r io.Reader, b *strings.Builder, most int) error {
	d := markup.New(r)
	in, cells, inCell := false, 0, 0 // cells of this row so far, and how deep in cells it is
	fresh := true                    // nothing in this cell yet
	for b.Len() <= most {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch x := tok.(type) {
		case xml.CharData:
			if in {
				b.Write(x)
				fresh = false
			}
		case xml.StartElement:
			switch x.Name.Local {
			case "Fallback", "pPr", "rPr": // the same once more for old programs; how it looks
				if err := d.Skip(); err != nil {
					return err
				}
			case "t":
				in = true
			case "tab":
				b.WriteByte(map[bool]byte{true: ' ', false: '\t'}[inCell > 0])
			case "br", "cr":
				b.WriteByte(map[bool]byte{true: ' ', false: '\n'}[inCell > 0])
			case "tr":
				if inCell == 0 {
					cells = 0
				}
			case "tc":
				if inCell++; inCell == 1 {
					if cells++; cells > 1 {
						b.WriteByte('\t')
					}
					fresh = true
				}
			case "p":
				if inCell > 0 && !fresh {
					b.WriteByte(' ')
				}
			}
		case xml.EndElement:
			switch x.Name.Local {
			case "t":
				in = false
			case "tc":
				inCell--
			case "tr":
				if inCell == 0 {
					b.WriteByte('\n')
				}
			case "p":
				if inCell == 0 {
					b.WriteByte('\n')
				}
			}
		}
	}
	return nil
}

package files

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/fault"
)

func pack(parts ...string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for i := 0; i < len(parts); i += 2 {
		w, _ := z.Create(parts[i])
		_, _ = w.Write([]byte(parts[i+1]))
	}
	_ = z.Close()
	return b.Bytes()
}

func TestWords(t *testing.T) {
	const w = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"`
	letter := pack("[Content_Types].xml", "<Types/>", "word/document.xml", `<w:document `+w+`><w:body>
<w:p><w:pPr><w:tabs><w:tab w:pos="1"/></w:tabs></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t>Angebot </w:t></w:r><w:r><w:t xml:space="preserve">für </w:t></w:r><w:del><w:r><w:delText>alt</w:delText></w:r></w:del><w:r><w:t>Müller &amp; Söhne</w:t></w:r></w:p>
<w:tbl><w:tr><w:tc><w:p><w:r><w:t>Leistung</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Preis</w:t></w:r></w:p></w:tc></w:tr>
<w:tr><w:tc><w:p><w:r><w:t>Dach</w:t></w:r></w:p><w:p><w:r><w:t>und Rinne</w:t></w:r></w:p></w:tc><w:tc><w:p/></w:tc><w:tc><w:tbl><w:tr><w:tc><w:p><w:r><w:t>innen</w:t></w:r></w:p></w:tc></w:tr></w:tbl></w:tc></w:tr></w:tbl>
<w:p><w:r><w:t>Gruß</w:t><w:br/><w:t>Eva</w:t></w:r></w:p>
<mc:AlternateContent><mc:Choice><w:p><w:r><w:t>Kasten</w:t></w:r></w:p></mc:Choice><mc:Fallback><w:p><w:r><w:t>Kasten</w:t></w:r></w:p></mc:Fallback></mc:AlternateContent></w:body></w:document>`)
	const p = `xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	slide := func(s string) string {
		return `<p:sld ` + p + `><p:cSld><a:p><a:r><a:rPr lang="de"/><a:t>` + s + `</a:t></a:r></a:p></p:cSld></p:sld>`
	}
	slides := pack("ppt/presentation.xml", `<p:presentation `+p+`><p:sldIdLst><p:sldId id="256" r:id="rId3"/><p:sldId id="257" r:id="rId2"/></p:sldIdLst></p:presentation>`,
		"ppt/_rels/presentation.xml.rels", `<Relationships><Relationship Id="rId2" Target="slides/slide1.xml"/><Relationship Id="rId3" Target="/ppt/slides/slide2.xml"/></Relationships>`,
		"ppt/slides/slide1.xml", slide("Zum Schluss"), "ppt/slides/slide2.xml", slide("Der Anfang"))
	for _, x := range []struct {
		name string
		data []byte
		most int
		want string
	}{
		{"Angebot.docx", letter, 1000, "Angebot für Müller & Söhne\nLeistung\tPreis\nDach und Rinne\t\tinnen\nGruß\nEva\nKasten"},
		{"Folien.pptx", slides, 1000, "Slide 1:\nDer Anfang\n\nSlide 2:\nZum Schluss"},
		{"Kontakt.vcf", []byte("BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Tom Brandt\r\nEMAIL:tom@x.example\r\nEND:VCARD\r\n"), 1000, "Name\tEmail\nTom Brandt\ttom@x.example"},
		{"alt.txt", []byte("Gr\xfc\xdfe"), 1000, "Grüße"},
		{"lang.txt", []byte("aaaüb"), 4, "aaa\n[the rest is left out]"},
		{"lang.docx", letter, 9, "Angebot f\n[the rest is left out]"},
	} {
		if s, err := Words(x.name, x.data, x.most); err != nil || s != x.want {
			t.Errorf("%s: %q %v", x.name, s, err)
		}
	}
	for name, x := range map[string]struct {
		data []byte
		code string
	}{"a.zip": {pack("a.txt", "x"), "file-unreadable"}, "a.bin": {[]byte("\x00\x01"), "file-unreadable"}, "kaputt.docx": {letter[:300], "file-broken"}, "cut.docx": {pack("word/document.xml", "<w:p><w:t>x"), "file-broken"},
		"deep.docx": {pack("word/document.xml", "<w:p><w:pPr>"+strings.Repeat("<a>", 5000)), "file-broken"}} {
		if s, err := Words(name, x.data, 100); err == nil || fault.Of(err).Code != x.code {
			t.Errorf("%s: %q %v", name, s, err)
		}
	}
	if s, err := Words("x.docx", pack("word/document.xml", "<w:p><w:t>"+strings.Repeat("0", 1<<20)+"</w:t></w:p>"), 100); err != nil || len(s) > 200 {
		t.Error(len(s), err)
	}
}

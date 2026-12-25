// Package markup reads the XML inside Office files from outside. A file of 60 KB can unpack to one
// word of 60 MB or to millions of elements inside each other, and a decoder keeps both in memory.
package markup

import (
	"encoding/xml"
	"errors"
	"io"
)

const (
	longest = 1 << 20 // one piece: a cell in Excel ends at 32,767 letters
	deepest = 1000    // elements inside each other
)

// ErrBig says that a piece is too long or too deep.
var ErrBig = errors.New("markup too long or too deep")

// Reader goes through a file piece by piece.
type Reader struct {
	d    *xml.Decoder
	r    io.Reader
	left int
	deep int
}

func New(r io.Reader) *Reader {
	m := &Reader{r: r}
	m.d = xml.NewDecoder(sips{m})
	return m
}

// Token is the next piece, valid until the one after it.
func (m *Reader) Token() (xml.Token, error) {
	m.left = longest
	tok, err := m.d.Token()
	switch tok.(type) {
	case xml.StartElement:
		if m.deep++; m.deep > deepest {
			return nil, ErrBig
		}
	case xml.EndElement:
		m.deep--
	}
	return tok, err
}

// Skip leaves out the rest of the element that has just begun.
func (m *Reader) Skip() error {
	for out := m.deep - 1; m.deep > out; {
		if _, err := m.Token(); err != nil {
			return err
		}
	}
	return nil
}

type sips struct{ m *Reader }

func (s sips) Read(p []byte) (int, error) {
	if s.m.left <= 0 {
		return 0, ErrBig
	}
	n, err := s.m.r.Read(p[:min(len(p), s.m.left)])
	s.m.left -= n
	return n, err
}

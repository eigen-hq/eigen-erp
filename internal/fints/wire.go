package fints

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
)

// How FinTS writes things down: segments end with ', their fields with +, the parts of a field with :, and what is
// binary says how long it is (@12@...). Everything is in ISO 8859-1.

type segment struct {
	Kind    string
	Version int
	Fields  [][]byte
}

var errWire = errors.New("the bank's answer cannot be read")

// parse reads a message. What is inside the envelope comes after it.
func parse(data []byte, deep int) ([]segment, error) {
	var out []segment
	for _, raw := range split(data, '\'') {
		if len(raw) == 0 {
			continue
		}
		fields := split(raw, '+')
		head := split(fields[0], ':')
		if len(head) < 3 {
			return nil, errWire
		}
		version, err := strconv.Atoi(string(head[2]))
		if err != nil {
			return nil, errWire
		}
		s := segment{string(head[0]), version, fields[1:]}
		out = append(out, s)
		if s.Kind == "HNVSD" && len(s.Fields) > 0 && deep < 1 {
			if in, ok := blob(s.Fields[0]); ok {
				more, err := parse(in, deep+1)
				if err != nil {
					return nil, err
				}
				out = append(out, more...)
			}
		}
	}
	return out, nil
}

// split cuts at a sign that stands neither after a ? nor in something binary.
func split(data []byte, at byte) [][]byte {
	var out [][]byte
	start := 0
	for i := 0; i < len(data); i++ {
		switch data[i] {
		case '?':
			i++
		case '@':
			if n, head := binaryAt(data[i:]); head > 0 && n <= len(data)-i-head {
				i += head + n - 1
			}
		case at:
			out = append(out, data[start:i])
			start = i + 1
		}
	}
	return append(out, data[start:])
}

// binaryAt reads @12@: how much follows, and how long the head itself is.
func binaryAt(b []byte) (n, head int) {
	if len(b) == 0 || b[0] != '@' {
		return 0, 0
	}
	end := bytes.IndexByte(b[1:min(len(b), 14)], '@')
	if end < 1 {
		return 0, 0
	}
	n, err := strconv.Atoi(string(b[1 : end+1]))
	if err != nil || n < 0 {
		return 0, 0
	}
	return n, end + 2
}

func blob(b []byte) ([]byte, bool) {
	n, head := binaryAt(b)
	return b[min(head, len(b)):], head > 0 && head+n == len(b)
}

// part is one part of a field, as text.
func (s segment) part(field, i int) string {
	if l := s.parts(field); i < len(l) {
		return l[i]
	}
	return ""
}

func (s segment) parts(field int) []string {
	if field >= len(s.Fields) {
		return nil
	}
	if _, ok := blob(s.Fields[field]); ok {
		return nil
	}
	var out []string
	for _, p := range split(s.Fields[field], ':') {
		out = append(out, readable(p))
	}
	return out
}

// all are the parts of every field in a row.
func (s segment) all() (out []string) {
	for i := range s.Fields {
		if l := s.parts(i); l != nil {
			out = append(out, l...)
		} else {
			out = append(out, "")
		}
	}
	return out
}

func readable(b []byte) string {
	var s strings.Builder
	for i := 0; i < len(b); i++ {
		if b[i] == '?' && i+1 < len(b) {
			i++
		}
		s.WriteRune(rune(b[i])) // ISO 8859-1 is the start of Unicode
	}
	return s.String()
}

// plain writes a value so that it stays one: in ISO 8859-1, its signs escaped.
func plain(v string) string {
	var out []byte
	for _, r := range v {
		switch {
		case strings.ContainsRune("?+:'@", r):
			out = append(out, '?', byte(r))
		case r > 0xff || r < ' ':
			out = append(out, ' ')
		default:
			out = append(out, byte(r))
		}
	}
	return string(out)
}

// fields joins values to one field.
func join(values ...string) string {
	for i, v := range values {
		values[i] = plain(v)
	}
	return strings.Join(values, ":")
}

func binary(b string) string { return "@" + strconv.Itoa(len(b)) + "@" + b }

type answer []segment

func (a answer) of(kind string) (out []segment) {
	for _, s := range a {
		if s.Kind == kind {
			out = append(out, s)
		}
	}
	return out
}

// told are the bank's words about what it was asked: a code of four digits, a text, and what belongs to it.
type told struct {
	Code, Text string
	More       []string
}

func (a answer) told() (out []told) {
	for _, s := range a {
		if s.Kind != "HIRMG" && s.Kind != "HIRMS" {
			continue
		}
		for i := range s.Fields {
			if l := s.parts(i); len(l) > 0 && len(l[0]) == 4 {
				t := told{Code: l[0]}
				if len(l) > 2 {
					t.Text, t.More = l[2], l[3:]
				}
				out = append(out, t)
			}
		}
	}
	return out
}

func (a answer) says(codes ...string) (told, bool) {
	for _, t := range a.told() {
		for _, c := range codes {
			if t.Code == c {
				return t, true
			}
		}
	}
	return told{}, false
}

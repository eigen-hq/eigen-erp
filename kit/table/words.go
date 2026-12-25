package table

import "strings"

// AsText is an Excel file or contacts from a phone as words: every sheet with its name, a row a line,
// the cells set apart by tabs. more says that it stopped after so many bytes; ok is false for any
// other file.
func AsText(name string, data []byte, most int) (s string, more, ok bool, err error) {
	if text, is := Decode(data); is && !isCards(text) {
		return "", false, false, nil
	}
	t, more, ok, err := open(name, data, maxRows)
	if !ok || err != nil {
		return "", false, ok, err
	}
	var b strings.Builder
	oneLine := strings.NewReplacer("\t", " ", "\r\n", " ", "\n", " ")
	for _, s := range append([]Table{t}, t.More...) {
		if s.Name != "" {
			b.WriteString("Sheet \"" + s.Name + "\":\n")
		}
		for _, r := range s.Rows {
			for i, c := range r {
				if i > 0 {
					b.WriteByte('\t')
				}
				_, _ = oneLine.WriteString(&b, c)
			}
			b.WriteByte('\n')
			if b.Len() > most {
				return b.String(), true, true, nil
			}
		}
		b.WriteByte('\n')
	}
	return strings.TrimSpace(b.String()), more, true, nil
}

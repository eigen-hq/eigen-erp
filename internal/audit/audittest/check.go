// Package audittest reads an export the way an auditor's program does.
package audittest

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/eigen-hq/eigen-erp/internal/audit"
)

// Check holds an index.xml against the description of its elements: every element is known, and its children stand in the order they must have.
func Check(index []byte) error {
	models := map[string]*regexp.Regexp{}
	for _, m := range regexp.MustCompile(`<!ELEMENT (\w+) ([^>]+)>`).FindAllStringSubmatch(string(audit.DTD), -1) {
		model := ""
		if m[2] != "EMPTY" && m[2] != "(#PCDATA)" {
			// The model is nearly a regular expression already: names become names with a space after them.
			model = regexp.MustCompile(`\w+`).ReplaceAllString(strings.NewReplacer(" ", "", ",", "").Replace(regexp.MustCompile(`(\w+)`).ReplaceAllString(m[2], "($1)")), "$0 ")
		}
		x, err := regexp.Compile("^(?:" + model + ")$")
		if err != nil {
			return fmt.Errorf("%s: %w", m[1], err)
		}
		models[m[1]] = x
	}
	type open struct{ name, children string }
	var at []open
	d := xml.NewDecoder(bytes.NewReader(index))
	for {
		t, err := d.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch t := t.(type) {
		case xml.StartElement:
			if models[t.Name.Local] == nil {
				return fmt.Errorf("the element %s is not described", t.Name.Local)
			}
			if len(at) > 0 {
				at[len(at)-1].children += t.Name.Local + " "
			}
			at = append(at, open{name: t.Name.Local})
		case xml.EndElement:
			e := at[len(at)-1]
			at = at[:len(at)-1]
			if !models[e.name].MatchString(e.children) {
				return fmt.Errorf("%s holds %q", e.name, e.children)
			}
		}
	}
}

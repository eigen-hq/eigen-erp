package books

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// What the agent is told to link leads to that thing's page here. The kit's
// example was a customer of the CRM, and its link opened the settings (F88).
func TestLinksLeadSomewhere(t *testing.T) {
	read := func(path string) string {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	pages := read("../../web/src/lib.ts")
	for name, text := range map[string]string{"the kit's words": read("../../kit/agent/base.md"), "Prompt": Prompt, "LookPrompt": LookPrompt} {
		found := regexp.MustCompile(`\]\(#(\w+)/`).FindAllStringSubmatch(text, -1)
		for _, m := range found {
			if m[1] == "company" || !strings.Contains(pages, `case "`+m[1]+`":`) {
				t.Errorf("%s links #%s/12, and no page here shows one", name, m[1])
			}
		}
		if len(found) == 0 && name != "the kit's words" {
			t.Errorf("%s does not say how to link", name)
		}
	}
}

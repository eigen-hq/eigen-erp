package scan

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == Command {
		if err := Main(os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

// one is a PDF of one page with a sentence on it.
const one = `%PDF-1.4
1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj
2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj
3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]/Contents 4 0 R/Resources<</Font<</F1 5 0 R>>>>>>endobj
4 0 obj<</Length 98>>stream
BT /F1 18 Tf 72 720 Td (We meet on Monday at nine in the big room, bring the plan along.) Tj ET
endstream endobj
5 0 obj<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>endobj
trailer<</Root 1 0 R>>
%%EOF`

func TestRead(t *testing.T) {
	p, err := Read(context.Background(), []byte(one), false)
	if err != nil {
		t.Fatal(err)
	}
	if p.Pages != 1 || p.Scanned() || len(p.Pictures) != 0 || !strings.Contains(p.Text, "Monday at nine") {
		t.Errorf("%d pages, %d pictures, %q", p.Pages, len(p.Pictures), p.Text)
	}
	if p, err = Read(context.Background(), []byte(one), true); err != nil || len(p.Pictures) != 1 || !strings.HasPrefix(string(p.Pictures[0]), "\xff\xd8") {
		t.Errorf("%v, %d pictures", err, len(p.Pictures))
	}
	if _, err := Read(context.Background(), []byte("no PDF at all"), false); err == nil {
		t.Error("a text was read as a PDF")
	}
}

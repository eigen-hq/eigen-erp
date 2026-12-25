package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/who"
)

// An assistant brings a file and reads one. A link it names is seen by a person first.
func TestAnAssistantBringsAFile(t *testing.T) {
	k, err := New(t.Context(), notes(new(int)), slog.New(slog.DiscardHandler), true, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer k.DB.Close()
	ctx := who.With(t.Context(), who.Person{Sub: "ida", Via: who.Assistant, Lang: "en"})
	bring := func(ctx context.Context, in map[string]any) (Brought, string) {
		b, err := op.Call[Brought](ctx, k.R, "addFile", in)
		if err != nil {
			return b, fault.Of(err).Code
		}
		return b, ""
	}
	list, c := bring(ctx, map[string]any{"name": "prices.csv", "text": strings.Repeat("Coffee;12.50\n", 3000)})
	if c != "" || list.File.ID == 0 || list.File.Name != "prices.csv" {
		t.Fatal(list, c)
	}
	read := func(id int64, after int) InWords {
		t.Helper()
		w, err := op.Call[InWords](ctx, k.R, "getFile", map[string]any{"id": id, "after": after})
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	all, after := "", 0
	for range 9 {
		w := read(list.File.ID, after)
		if all, after = all+w.Text, w.More; after == 0 {
			break
		}
	}
	if n := strings.Count(all, "Coffee"); n != 3000 || after != 0 {
		t.Errorf("%d of 3000 lines in all parts, %d", n, after)
	}
	letter, c := bring(ctx, map[string]any{"name": "note.txt", "data": "data:text/plain;base64," + base64.StdEncoding.EncodeToString([]byte("Grüße"))})
	if c != "" || read(letter.File.ID, 0).Text != "Grüße" {
		t.Error(letter, c)
	}
	for want, in := range map[string]map[string]any{
		"input":        {"name": "a.txt"},
		"file-too-big": {"name": "a.bin", "data": strings.Repeat("A", 7<<20)},
	} {
		if _, c := bring(ctx, in); c != want {
			t.Errorf("%s, not %s", c, want)
		}
	}
	png, _ := bring(ctx, map[string]any{"name": "a.png", "data": "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="})
	if _, err := op.Call[InWords](ctx, k.R, "getFile", map[string]any{"id": png.File.ID}); err == nil || fault.Of(err).Code != "file-has-no-words" {
		t.Error("a picture was read:", err)
	}
	raw, _ := json.Marshal(map[string]any{"link": "https://127.0.0.1/secret"})
	out, err := k.R.Run(ctx, "addFile", raw)
	if s, _ := json.Marshal(out); err != nil || !strings.Contains(string(s), `"waits":true`) || !strings.Contains(string(s), "127.0.0.1/secret") {
		t.Errorf("a link was followed without a yes: %s %v", s, err)
	}
	if _, c := bring(who.As(ctx, who.Page), map[string]any{"link": "https://127.0.0.1/secret"}); c != "link-does-not-open" {
		t.Errorf("a link into the house: %s", c)
	}
}

package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/form"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/words"
)

// Fills are the forms of the app that a sentence fills in. The page asks readForm with what somebody
// types and puts the answer into its fields (kit/web: Said and Say.svelte). It saves nothing: that is the
// form's own operation, when the person says so.
func (k *Kit) Fills(forms ...form.Form) {
	op.Add(k.R, op.Op{Name: "readForm", Kind: op.Read, Title: words.T{De: "Formular aus einem Satz gefüllt", En: "Filled in a form from a sentence"},
		About:  "Reads a sentence into the fields of a form: " + strings.Join(form.Names(forms), ", ") + ". What nobody said is assumed and says why. Nothing is saved.",
		Closed: "An AI fills in the fields of the operation itself."},
		func(ctx context.Context, in form.In) (form.Read, error) {
			i := slices.IndexFunc(forms, func(f form.Form) bool { return f.Name == in.Form })
			if i < 0 {
				return form.Read{}, fault.Bad("Dieses Formular kenne ich nicht. | Die Seite ist wohl älter als die App. | Lade sie neu.", "I do not know this form. | The page is probably older than the app. | Reload it.")
			}
			return forms[i].Fill(ctx, k.AI, in, time.Now().In(k.Config.Zone))
		})
}

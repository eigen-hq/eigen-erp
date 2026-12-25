package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"

	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// Form opens an address to an ordinary HTML form on another website, such as the contact form the
// company has there already. The browser sends the form and then goes on to where f says: a path of
// ours, or an address f has checked, because whatever stands in the form may come from anyone.
//
// What does not work is shown on page, which finds the fault and everything they wrote in house.fault
// and house.kept, so nobody types it twice. Files are left out. An address opened like this never
// learns who is signed in here: nothing another website sends counts as a click of theirs.
func Form(k *Kit, d Door, page Front, f func(ctx context.Context, v Visitor, in url.Values) (string, error)) {
	if d.PerMinute <= 0 || d.Title.Empty() {
		panic(fmt.Sprintf("the address %q needs a limit, and a title for the log", d.At))
	}
	if k.forms == nil {
		return // only Web lets other websites in
	}
	may, most, show := k.sparing(d.PerMinute), cmp.Or(d.Most, 64<<10), k.front(page)
	k.forms.HandleFunc(d.At, func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del("Cookie")
		r.Header.Del("Authorization")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		to, err := func() (string, error) {
			if !may(r) {
				w.Header().Set("Retry-After", "60")
				return "", tooOften
			}
			r.Body = http.MaxBytesReader(w, r.Body, most)
			err := r.ParseForm()
			if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t == "multipart/form-data" {
				if err = r.ParseMultipartForm(most); r.MultipartForm != nil {
					_ = r.MultipartForm.RemoveAll()
				}
			}
			if big := (*http.MaxBytesError)(nil); errors.As(err, &big) {
				return "", tooMuch
			}
			if err != nil || len(r.PostForm) == 0 {
				return "", notWhole.With(err)
			}
			lang := langOf(r)
			ctx := store.Begin(who.With(r.Context(), who.Person{Via: who.Visitor, Lang: lang}), &store.Act{Op: d.At, Title: d.Title})
			return f(ctx, Visitor{r.WithContext(ctx), lang}, r.PostForm)
		}()
		if err == nil {
			http.Redirect(w, r, to, http.StatusSeeOther)
			return
		}
		said, status := k.forVisitors(r, err)
		kept := map[string]string{}
		for name := range r.PostForm {
			kept[name] = r.PostForm.Get(name)
		}
		show(w, r, status, map[string]any{"fault": said, "kept": kept})
	})
}

// Web is what the program listens with: everything of Handler, and the addresses of Form before it.
// They stand apart because Handler refuses what another website sends.
func (k *Kit) Web() http.Handler {
	k.forms = http.NewServeMux()
	inside := k.Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, at := k.forms.Handler(r); at != "" {
			k.forms.ServeHTTP(w, r)
			return
		}
		inside.ServeHTTP(w, r)
	})
}

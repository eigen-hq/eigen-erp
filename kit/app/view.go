package app

import (
	"net/http"
	"strconv"

	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/scan"
)

// What the viewer on the page asks for (View.svelte): a PDF comes as pictures of its pages.

// mayFile is the file an address names, if this person may open it.
func (k *Kit) mayFile(r *http.Request) (files.File, error) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	f, err := k.Files.Get(r.Context(), id)
	if err == nil && k.App.MayFile != nil {
		err = k.App.MayFile(r.Context(), f)
	}
	return f, err
}

// pages says how many pages a PDF has and how large they are, so that everything has its place before the first is drawn.
func (k *Kit) pages(w http.ResponseWriter, r *http.Request) error {
	f, err := k.mayFile(r)
	if err != nil {
		return err
	}
	s, err := k.Files.Sizes(r.Context(), f)
	if err != nil {
		return err
	}
	return answer(w, r, struct {
		Pages []scan.Size `json:"pages"`
	}{s})
}

func (k *Kit) picture(w http.ResponseWriter, r *http.Request) error {
	f, err := k.mayFile(r)
	if err != nil {
		return err
	}
	n, _ := strconv.Atoi(r.PathValue("page"))
	width, _ := strconv.Atoi(r.URL.Query().Get("width"))
	raw, err := k.Files.Page(r.Context(), f, n, width)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	_, _ = w.Write(raw)
	return nil
}

package app

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/scan"
	"github.com/eigen-hq/eigen-kit/who"
)

// What the viewer on the page asks for (View.svelte): a PDF comes as pictures of its pages.

// File finds a file, if the person in ctx may open it. Whoever takes a file by its number from outside
// asks here and not Files.Get: numbers can be guessed.
func (k *Kit) File(ctx context.Context, id int64) (files.File, error) {
	f, err := k.Files.Get(ctx, id)
	if me := who.From(ctx); err == nil && f.Of != "" {
		if f.By != me.Sub && (me.Sub != "" || me.Via == who.Visitor) { // not even an admin reads what somebody fetched about themselves
			err = fault.Missing("Diese Datei", "This file")
		}
	} else if err == nil && k.App.MayFile != nil {
		err = k.App.MayFile(ctx, f)
	}
	if err != nil {
		return files.File{}, err
	}
	return f, nil
}

// asked is the file an address names.
func (k *Kit) asked(r *http.Request) (files.File, error) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return k.File(r.Context(), id)
}

// pages says how many pages a PDF has and how large they are, so that everything has its place before the first is drawn.
func (k *Kit) pages(w http.ResponseWriter, r *http.Request) error {
	f, err := k.asked(r)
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
	f, err := k.asked(r)
	if err != nil {
		return err
	}
	n, _ := strconv.Atoi(r.PathValue("page"))
	width, _ := strconv.Atoi(r.URL.Query().Get("width"))
	tag := fmt.Sprintf("%s-%d-%d", f.SHA256, n, width)
	if r.Header.Get("If-None-Match") == `"`+tag+`"` { // it has not changed, and they may still see it
		files.Again(w, tag)
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	raw, err := k.Files.Page(r.Context(), f, n, width)
	if err != nil {
		return err
	}
	files.Again(w, tag)
	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = w.Write(raw)
	return nil
}

package app

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"html"
	"io"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-kit/words"
)

// The app on a phone's home screen: what it is called there, its icon, and the
// worker that opens the page without a network. All of it follows from what
// the program knows, so no app writes any of it.

// Shortcut is one thing a long press on the app's icon offers.
type Shortcut struct {
	Name words.T
	// URL is the page it opens: /companies. /?say puts the cursor into the line.
	URL string
}

//go:embed worker.js
var worker string

// built is the page as this program carries it.
type built struct {
	// Page is index.html with what a phone wants to know in its head.
	Page string `json:"page"`
	// Release changes with anything the page is made of.
	Release string `json:"release"`
	// Files is what the page needs to open.
	Files []string `json:"files"`
	CSP   string   `json:"csp"`
}

// The bar of the page is black in both tones, and so is what the phone draws around it.
const bar = "#000000"

var fonts = regexp.MustCompile(`/assets/[\w.-]+\.woff2`)

func (k *Kit) build() (built, error) {
	b := built{Files: []string{}, CSP: csp}
	if k.App.UI == nil {
		return b, fs.ErrNotExist
	}
	raw, err := fs.ReadFile(k.App.UI, "index.html")
	if err != nil {
		return b, err
	}
	all, _ := fs.Glob(k.App.UI, "assets/*")
	for _, f := range all {
		// Of the fonts only those of the page's own style: a look brings more than a dozen.
		if e := path.Ext(f); e != ".woff2" && e != ".map" {
			b.Files = append(b.Files, "/"+f)
		}
		if path.Ext(f) == ".css" && strings.Contains(string(raw), f) {
			text, err := fs.ReadFile(k.App.UI, f)
			if err != nil {
				return b, err
			}
			b.Files = append(b.Files, fonts.FindAllString(string(text), -1)...)
		}
	}
	slices.Sort(b.Files)
	b.Files = slices.Compact(b.Files)
	sum := sha256.New()
	_, _ = io.WriteString(sum, worker+string(raw)+k.App.Title+strings.Join(b.Files, " "))
	b.Release = hex.EncodeToString(sum.Sum(nil))[:16]
	head := `<link rel="manifest" href="/manifest.webmanifest" />
    <meta name="release" content="` + b.Release + `" />
    <meta name="theme-color" content="` + bar + `" />
    <meta name="mobile-web-app-capable" content="yes" />
    <meta name="apple-mobile-web-app-capable" content="yes" />
    <meta name="apple-mobile-web-app-title" content="` + html.EscapeString(k.App.Title) + `" />
    <meta name="apple-mobile-web-app-status-bar-style" content="black" />
  `
	if k.has("icon-apple.png") {
		head = `<link rel="apple-touch-icon" href="/icon-apple.png" />` + "\n    " + head
	}
	b.Page = strings.Replace(string(raw), "</head>", "  "+head+"</head>", 1)
	return b, nil
}

func (k *Kit) has(file string) bool {
	_, err := fs.Stat(k.App.UI, file)
	return err == nil
}

func (k *Kit) install(mux *http.ServeMux) {
	if k.App.UI == nil {
		return
	}
	mux.HandleFunc("GET /manifest.webmanifest", k.manifest)
	mux.HandleFunc("GET /sw.js", func(w http.ResponseWriter, _ *http.Request) {
		b, err := k.built()
		if err != nil { // the browser drops the worker it has
			http.Error(w, "this build has no page", http.StatusNotFound)
			return
		}
		raw, _ := json.Marshal(b)
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = io.WriteString(w, "const KIT = "+string(raw)+";\n"+worker)
	})
	// The worker takes what a phone shares. Only where it is gone does that come here: the page says so and has a worker again.
	mux.HandleFunc("POST /share", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/?given=lost", http.StatusSeeOther)
	})
}

// manifest is how the app stands on a home screen. ?tone=paper is for a person who has the page light.
func (k *Kit) manifest(w http.ResponseWriter, r *http.Request) {
	type icon struct {
		Src     string `json:"src"`
		Sizes   string `json:"sizes"`
		Type    string `json:"type"`
		Purpose string `json:"purpose,omitempty"`
	}
	icons := []icon{}
	for _, i := range []icon{{"/icon-192.png", "192x192", "image/png", ""}, {"/icon-512.png", "512x512", "image/png", ""}, {"/icon-mask.png", "512x512", "image/png", "maskable"}, {"/favicon.svg", "any", "image/svg+xml", ""}} {
		if k.has(i.Src[1:]) {
			icons = append(icons, i)
		}
	}
	lang := langOf(r)
	shortcuts := []map[string]string{}
	for _, s := range k.App.Shortcuts {
		shortcuts = append(shortcuts, map[string]string{"name": s.Name.In(lang), "url": s.URL})
	}
	paper := "#0d0e10"
	if r.URL.Query().Get("tone") == "paper" {
		paper = "#ffffff"
	}
	raw, _ := json.Marshal(map[string]any{
		"id": "/", "name": k.App.Title, "short_name": k.App.Title, "lang": lang, "start_url": "/", "scope": "/", "display": "standalone",
		"background_color": paper, "theme_color": bar, "icons": icons, "shortcuts": shortcuts,
		"share_target": map[string]any{"action": "/share", "method": "POST", "enctype": "multipart/form-data", "params": map[string]any{
			"title": "title", "text": "text", "url": "url",
			"files": []any{map[string]any{"name": "files", "accept": []string{"image/*", "audio/*", "text/*", "message/*", "application/*"}}},
		}},
	})
	w.Header().Set("Content-Type", "application/manifest+json")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Vary", "Accept-Language")
	_, _ = w.Write(raw)
}

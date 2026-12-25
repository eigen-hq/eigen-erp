// The program: the office of a small company, with its page inside.
package main

import (
	"embed"
	"encoding/json"
	"io/fs"
	"log/slog"
	"os"

	"github.com/eigen-hq/eigen-erp/internal/books"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/scan"
)

//go:embed all:dist
var dist embed.FS

// brand.json holds the product's name, for the program and its page. The technical name stays erp.
//
//go:embed brand.json
var brand []byte

var version = "0.1.0"

func main() {
	if len(os.Args) > 1 && os.Args[1] == scan.Command { // reads one PDF in a process of its own
		if err := scan.Main(os.Stdin, os.Stdout); err != nil {
			slog.Error("read", "error", err)
			os.Exit(1)
		}
		return
	}
	ui, _ := fs.Sub(dist, "dist")
	var about struct{ Name string }
	if err := json.Unmarshal(brand, &about); err != nil {
		panic(err)
	}
	app.Main(books.App(about.Name, version, ui))
}

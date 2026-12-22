package main

import (
	"embed"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed web/pdfjs
var pdfAssets embed.FS

//go:embed web/lecteur.pdf.mjs
var pdfScript []byte

//go:embed web/lecteur.pdf.css
var pdfStyle []byte

//go:embed web/lecteur.pdf.html
var pdfHTML string

var pdfReader = template.Must(template.New("pdf").Parse(pdfHTML))

func registerPDF(mux *http.ServeMux) {
	assets, err := fs.Sub(pdfAssets, "web/pdfjs")
	if err != nil {
		panic(err)
	}
	files := http.StripPrefix("/_pdf/pdfjs/", http.FileServerFS(assets))
	mux.HandleFunc("/_pdf/pdfjs/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("/_pdf/lecteur.mjs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(pdfScript)
	})
	mux.HandleFunc("/_pdf/lecteur.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(pdfStyle)
	})
}

func isPDF(name string) bool {
	return strings.EqualFold(path.Ext(name), ".pdf")
}

func servePDF(w http.ResponseWriter, name string, folder bool) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	pdfReader.Execute(w, struct {
		Name   string
		Folder bool
	}{path.Base(name), folder})
}

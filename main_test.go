package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSharePDFFile(t *testing.T) {
	dir := t.TempDir()
	const name = "Rapport été #2%.pdf"
	const original = "%PDF-1.7\ncontenu"
	pdf := filepath.Join(dir, name)
	writeFixture(t, pdf, original)
	writeFixture(t, filepath.Join(dir, "voisin.md"), "autre fichier")

	folder := share{root: dir}
	folderHandler := folder.handler(newStore(folder))
	assertResponse(t, request(folderHandler, "GET", "/", ""), 200, "voisin.md")
	assertResponse(t, request(folderHandler, "POST", "/_commentaires/api",
		`{"page":"/voisin.md","text":"Remarque du dossier"}`), 200, "Remarque du dossier")

	file, err := openShare(pdf)
	if err != nil {
		t.Fatal(err)
	}
	handler := file.handler(newStore(file))
	redirect := request(handler, "GET", "/", "")
	assertResponse(t, redirect, 302, "")
	location := redirect.Header().Get("Location")
	if want := "/Rapport%20%C3%A9t%C3%A9%20%232%25.pdf"; location != want {
		t.Fatalf("Location = %q, attendu %q", location, want)
	}
	assertResponse(t, request(handler, "GET", location, ""), 200, "PDF original")
	assertResponse(t, request(handler, "GET", location+"?raw=1", ""), 200, original)
	assertResponse(t, request(handler, "GET", "/_pdf/lecteur.mjs", ""), 200, "getDocument")
	assertResponse(t, request(handler, "GET", "/_pdf/pdfjs/build/pdf.min.mjs", ""), 200, "pdfjsVersion")
	assertResponse(t, request(handler, "GET", "/_commentaires/widget.js", ""), 200, "location.pathname")
	assertResponse(t, request(handler, "GET", "/voisin.md", ""), 404, "")

	rangeRequest := httptest.NewRequest("GET", location+"?raw=1", nil)
	rangeRequest.Header.Set("Range", "bytes=0-7")
	partial := httptest.NewRecorder()
	handler.ServeHTTP(partial, rangeRequest)
	assertResponse(t, partial, 206, "%PDF-1.7")

	assertResponse(t, request(handler, "POST", "/_commentaires/api",
		`{"page":"/voisin.md","text":"Hors partage"}`), 404, "")
	assertResponse(t, request(handler, "POST", "/_commentaires/api",
		`{"page":"/Rapport été #2%.pdf","pdf":{"page":2,"end":17},"passage":"Passage concerné","text":"Corriger ce passage"}`),
		200, "Corriger ce passage")
	export, err := os.ReadFile(filepath.Join(dir, mdName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(export), name+"` · p. 2") || !strings.Contains(string(export), "> Passage concerné") {
		t.Fatalf("Export sans le repère PDF attendu :\n%s", export)
	}

	handler = file.handler(newStore(file))
	review := request(handler, "GET", "/_commentaires", "")
	assertResponse(t, review, 200, location+"#page=2&amp;note=2")
	if strings.Contains(review.Body.String(), "Remarque du dossier") {
		t.Fatal("La page de relecture affiche une remarque d'un autre fichier")
	}
	assertResponse(t, request(handler, "DELETE", "/_commentaires/api?id=1", ""), 200, "")
	assertResponse(t, request(handler, "DELETE", "/_commentaires/api?all=1", ""), 200, "")
	folderHandler = folder.handler(newStore(folder))
	assertResponse(t, request(folderHandler, "GET", "/_commentaires/api", ""), 200, "Remarque du dossier")
	assertResponse(t, request(handler, "GET", "/_commentaires/api", ""), 200, "[]")
}

func TestShareOtherFiles(t *testing.T) {
	tests := []struct {
		name, content, rendered string
	}{
		{"index.html", "<body>Une page</body>", "/_commentaires/widget.js"},
		{"calcul.jl", "x = 3\n", `id="L1"`},
		{"_commentaires", "Fichier sans extension", "Fichier sans extension"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			full := filepath.Join(t.TempDir(), tt.name)
			writeFixture(t, full, tt.content)
			file, err := openShare(full)
			if err != nil {
				t.Fatal(err)
			}
			handler := file.handler(newStore(file))
			redirect := request(handler, "GET", "/", "")
			assertResponse(t, redirect, 302, "")
			assertResponse(t, request(handler, "GET", redirect.Header().Get("Location"), ""), 200, tt.rendered)
		})
	}
}

func writeFixture(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func request(handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(method, path, strings.NewReader(body)))
	return response
}

func assertResponse(t *testing.T, response *httptest.ResponseRecorder, status int, body string) {
	t.Helper()
	if response.Code != status || !strings.Contains(response.Body.String(), body) {
		t.Fatalf("Réponse : %d, %q. Attendu : %d, avec %q", response.Code, response.Body.String(), status, body)
	}
}

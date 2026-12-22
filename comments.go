package main

// Commentaires de relecture : un bouton 💬 est injecté dans chaque page HTML
// et dans les afficheurs de code et de PDF,
// les remarques sont stockées dans .commentaires.json et recopiées en clair
// dans Comments.md, à la racine du dossier partagé, pour être lues par un agent.

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web/widget.js
var widgetJS []byte

const (
	jsonName     = ".commentaires.json"
	mdName       = "Comments.md"
	legacyMDName = "COMMENTAIRES.md"
	exportMarker = "<!-- SofaNotes export -->\n"
)

type comment struct {
	ID      int        `json:"id"`
	Time    time.Time  `json:"time"`
	Page    string     `json:"page"`
	Section string     `json:"section,omitempty"`
	Lines   string     `json:"lines,omitempty"`
	PDF     *pdfAnchor `json:"pdf,omitempty"`
	Passage string     `json:"passage,omitempty"`
	Text    string     `json:"text"`
}

type pdfAnchor struct {
	Page   int    `json:"page"`
	Start  int    `json:"start,omitempty"`
	End    int    `json:"end,omitempty"`
	Prefix string `json:"prefix,omitempty"`
	Suffix string `json:"suffix,omitempty"`
}

type store struct {
	mu           sync.Mutex
	share        share
	jsonPath     string
	markdownPath string
	nextID       int
	items        []comment
}

func newStore(documents share) (*store, error) {
	jsonFile, markdownFile := jsonName, mdName
	// Réutilise les bases distinctes que les anciennes versions créaient
	// quand un fichier de commentaires était lui-même partagé.
	if strings.EqualFold(documents.file, jsonName) || strings.EqualFold(documents.file, legacyMDName) {
		jsonFile, markdownFile = documents.file+jsonName, documents.file+"."+mdName
	}
	markdownPath, err := chooseExportPath(documents, markdownFile)
	if err != nil {
		return nil, err
	}
	s := &store{
		share:        documents,
		jsonPath:     filepath.Join(documents.root, jsonFile),
		markdownPath: markdownPath,
		nextID:       1,
	}
	b, err := os.ReadFile(s.jsonPath)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.items); err != nil {
		return nil, fmt.Errorf("lecture des commentaires dans %s : %w", s.jsonPath, err)
	}
	for _, c := range s.items {
		if c.ID >= s.nextID {
			s.nextID = c.ID + 1
		}
	}
	return s, nil
}

// chooseExportPath évite d'écraser un document qui porte déjà le nom de l'export.
func chooseExportPath(documents share, name string) (string, error) {
	base := strings.TrimSuffix(name, ".md")
	for n := 1; ; n++ {
		candidate := name
		if n > 1 {
			candidate = fmt.Sprintf("%s (%d).md", base, n)
		}
		if strings.EqualFold(candidate, documents.file) {
			continue
		}
		full := filepath.Join(documents.root, candidate)
		available, _, err := exportPathStatus(full)
		if err != nil || available {
			return full, err
		}
	}
}

// exportPathStatus reconnaît un fichier absent ou un export créé par SofaNotes.
func exportPathStatus(filename string) (available, exists bool, err error) {
	info, err := os.Lstat(filename)
	if os.IsNotExist(err) {
		return true, false, nil
	}
	if err != nil {
		return false, false, err
	}
	if !info.Mode().IsRegular() {
		return false, true, nil
	}
	f, err := os.Open(filename)
	if err != nil {
		return false, true, err
	}
	defer f.Close()
	marker := make([]byte, len(exportMarker))
	_, err = io.ReadFull(f, marker)
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		return false, true, nil
	}
	return string(marker) == exportMarker, true, err
}

// save écrit le JSON et régénère l'export Markdown.
// Appelé avec s.mu verrouillé.
func (s *store) save() error {
	b, _ := json.MarshalIndent(s.items, "", "  ")
	if err := os.WriteFile(s.jsonPath, b, 0o644); err != nil {
		return err
	}
	return s.writeExport()
}

func (s *store) writeExport() error {
	available, exists, err := exportPathStatus(s.markdownPath)
	if err != nil {
		return err
	}
	if !available {
		return fmt.Errorf("%s ne peut pas être remplacé par l'export SofaNotes", s.markdownPath)
	}
	if len(s.items) == 0 {
		if exists {
			return os.Remove(s.markdownPath)
		}
		return nil
	}
	return os.WriteFile(s.markdownPath, []byte(s.markdown()), 0o644)
}

func (s *store) markdown() string {
	var b strings.Builder
	b.WriteString(exportMarker)
	fmt.Fprintf(&b, "# Commentaires de relecture\n\n")
	fmt.Fprintf(&b, "Dossier : `%s`\n\n", s.share.root)
	b.WriteString("Remarques saisies en relisant la documentation ou le code. Pour chacune : " +
		"le fichier (chemin relatif au dossier ci-dessus), la page, la section ou les lignes visées, " +
		"le passage concerné s'il y en a un, puis la remarque. Les fichiers HTML peuvent " +
		"être générés : corriger de préférence la source qui les produit. Les numéros de " +
		"ligne correspondent au fichier au moment du commentaire.\n")
	n := 0
	for i, c := range s.items {
		if i == 0 || c.Page != s.items[i-1].Page {
			fmt.Fprintf(&b, "\n## %s\n", c.Page)
		}
		n++
		fmt.Fprintf(&b, "\n### %d.", n)
		if c.Lines != "" {
			fmt.Fprintf(&b, " `%s:%s`", c.Page, c.Lines)
		}
		if c.PDF != nil {
			fmt.Fprintf(&b, " `%s` · p. %d", c.Page, c.PDF.Page)
		}
		if c.Section != "" {
			fmt.Fprintf(&b, " Section « %s »", c.Section)
		}
		fmt.Fprintf(&b, " (%s)\n\n", c.Time.Format("2006-01-02 15:04"))
		if c.Lines != "" && c.Passage != "" {
			fence := "```"
			for strings.Contains(c.Passage, fence) {
				fence += "`"
			}
			name := ""
			if l := sourceLang(c.Page); l != nil {
				name = l.Name
			}
			fmt.Fprintf(&b, "%s%s\n%s\n%s\n\n", fence, name, c.Passage, fence)
		} else if c.Passage != "" {
			for _, l := range strings.Split(c.Passage, "\n") {
				fmt.Fprintf(&b, "> %s\n", l)
			}
			b.WriteString("\n")
		}
		b.WriteString(c.Text + "\n")
	}
	return b.String()
}

func (s *store) add(c comment) (comment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c.ID = s.nextID
	s.nextID++
	c.Time = time.Now()
	// On garde les commentaires d'une même page ensemble, dans l'ordre de saisie.
	pos := len(s.items)
	for i := len(s.items) - 1; i >= 0; i-- {
		if s.items[i].Page == c.Page {
			pos = i + 1
			break
		}
	}
	s.items = append(s.items[:pos], append([]comment{c}, s.items[pos:]...)...)
	return c, s.save()
}

func (s *store) remove(id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, c := range s.items {
		if c.ID == id && s.includes(c.Page) {
			s.items = append(s.items[:i], s.items[i+1:]...)
			return s.save()
		}
	}
	return nil
}

func (s *store) clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items = slices.DeleteFunc(s.items, func(c comment) bool {
		return s.includes(c.Page)
	})
	return s.save()
}

func (s *store) includes(page string) bool {
	return s.share.file == "" || s.share.file == page
}

func (s *store) list(page string) []comment {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []comment{}
	for _, c := range s.items {
		if s.includes(c.Page) && (page == "" || c.Page == page) {
			out = append(out, c)
		}
	}
	return out
}

// pageName transforme un chemin d'URL en chemin de fichier relatif au dossier.
func pageName(p string) string {
	if strings.HasSuffix(p, "/") {
		p += "index.html"
	}
	return strings.TrimPrefix(path.Clean("/"+p), "/")
}

func (s *store) requestPage(p string) string {
	if s.share.file != "" && p == s.share.filePath() {
		return s.share.file
	}
	return pageName(p)
}

func (s *store) apiHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch r.Method {
	case http.MethodGet:
		page := r.URL.Query().Get("page")
		if page != "" {
			page = s.requestPage(page)
		}
		json.NewEncoder(w).Encode(s.list(page))
	case http.MethodPost:
		var c comment
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&c); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		c.Text = strings.TrimSpace(c.Text)
		if c.Lines == "" {
			c.Passage = strings.TrimSpace(c.Passage)
		} else {
			c.Passage = strings.TrimRight(c.Passage, " \n")
		}
		c.Lines = strings.TrimSpace(c.Lines)
		c.Section = strings.TrimSpace(c.Section)
		if c.Text == "" {
			http.Error(w, "commentaire vide", http.StatusBadRequest)
			return
		}
		c.Page = s.requestPage(c.Page)
		if !s.includes(c.Page) {
			http.NotFound(w, r)
			return
		}
		if a := c.PDF; a != nil {
			if !isPDF(c.Page) || a.Page < 1 || a.Start < 0 || a.End < a.Start ||
				(c.Passage != "" && a.End == a.Start) || len(a.Prefix) > 128 || len(a.Suffix) > 128 {
				http.Error(w, "repère PDF invalide", http.StatusBadRequest)
				return
			}
			c.Lines, c.Section = "", ""
		}
		c, err := s.add(c)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(c)
	case http.MethodDelete:
		var err error
		if r.URL.Query().Get("all") == "1" {
			err = s.clear()
		} else {
			id, _ := strconv.Atoi(r.URL.Query().Get("id"))
			err = s.remove(id)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	default:
		http.Error(w, "méthode non autorisée", http.StatusMethodNotAllowed)
	}
}

var reviewPage = template.Must(template.New("review").Parse(`<!doctype html>
<html lang="fr"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Commentaires</title>
<style>
 body{font-family:-apple-system,system-ui,sans-serif;margin:0;padding:16px;background:#fafafa;color:#222;max-width:800px;margin:auto}
 h1{font-size:1.3rem} h2{font-size:1rem;margin-top:24px;word-break:break-all}
 .c{background:#fff;border-radius:10px;padding:12px;margin:8px 0;box-shadow:0 1px 3px rgba(0,0,0,.08)}
 .meta{font-size:.8rem;color:#777} blockquote{margin:8px 0;padding-left:10px;border-left:3px solid #ccc;color:#555;white-space:pre-wrap}
 .t{white-space:pre-wrap} blockquote.code{font:12px/1.4 ui-monospace,Menlo,monospace;overflow-x:auto;white-space:pre} button{font-size:.9rem;padding:8px 12px;border-radius:8px;border:1px solid #ccc;background:#fff;color:#c00;margin-top:8px}
 a{color:#0a58ca} .top{display:flex;gap:12px;align-items:center;flex-wrap:wrap}
 @media (prefers-color-scheme:dark){body{background:#111;color:#eee}.c{background:#222}button{background:#222;border-color:#444}blockquote{color:#aaa}a{color:#6ea8fe}}
</style></head><body>
<div class="top"><a href="/">⬅️ Accueil</a>{{if .Items}}<button onclick="delAll()">Tout effacer</button>{{end}}</div>
<h1>💬 {{len .Items}} commentaire(s)</h1>
<p class="meta">Enregistrés dans <code>{{.MD}}</code></p>
{{range $c := .Items}}{{if $c.NewPage}}<h2><a href="{{$c.FileURL}}">{{$c.Page}}</a></h2>{{end}}
<div class="c"><div class="meta">{{if $c.PDF}}<a href="{{$c.FileURL}}#page={{$c.PDF.Page}}&amp;note={{$c.ID}}">page {{$c.PDF.Page}}</a> · {{else if $c.Lines}}<a href="{{$c.FileURL}}#L{{$c.Lines}}">lignes {{$c.Lines}}</a> · {{end}}{{if $c.Section}}§ {{$c.Section}} · {{end}}{{$c.Time.Format "02/01 15:04"}}</div>
{{if $c.Passage}}<blockquote{{if $c.Lines}} class="code"{{end}}>{{$c.Passage}}</blockquote>{{end}}<div class="t">{{$c.Text}}</div>
<button onclick="del({{$c.ID}})">Supprimer</button></div>
{{end}}
<script>
async function del(id){await fetch('/_commentaires/api?id='+id,{method:'DELETE'});location.reload()}
async function delAll(){if(confirm('Effacer tous les commentaires ?')){await fetch('/_commentaires/api?all=1',{method:'DELETE'});location.reload()}}
</script></body></html>`))

func (s *store) reviewHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	type item struct {
		comment
		NewPage bool
		FileURL string
	}
	var items []item
	for i, c := range s.list("") {
		filePath := "/" + c.Page
		if s.share.file != "" {
			filePath = s.share.filePath()
		}
		file := url.URL{Path: filePath}
		items = append(items, item{c, i == 0 || c.Page != items[i-1].Page, file.String()})
	}
	reviewPage.Execute(w, struct {
		Items []item
		MD    string
	}{items, s.markdownPath})
}

var bodyEnd = regexp.MustCompile(`(?i)</body>`)

// serveHTML envoie un fichier HTML en y ajoutant le script du bouton de commentaire.
func serveHTML(w http.ResponseWriter, file string) bool {
	b, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	tag := []byte(`<script src="/_commentaires/widget.js" defer></script>`)
	if locs := bodyEnd.FindAllIndex(b, -1); len(locs) > 0 {
		i := locs[len(locs)-1][0]
		b = append(b[:i:i], append(tag, b[i:]...)...)
	} else {
		b = append(b, tag...)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(b)
	return true
}

func isHTML(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".html" || ext == ".htm"
}

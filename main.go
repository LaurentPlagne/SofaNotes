// SofaNotes partage un fichier ou un répertoire sur le réseau local.
// Les pages HTML, les fichiers sources et les PDF reçoivent un bouton 💬
// pour noter des remarques.
package main

import (
	"flag"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mdp/qrterminal/v3"
)

var listing = template.Must(template.New("listing").Parse(`<!doctype html>
<html lang="fr"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Path}}</title>
<style>
 body{font-family:-apple-system,system-ui,sans-serif;margin:0;padding:16px;background:#fafafa;color:#222}
 h1{font-size:1.1rem;word-break:break-all}
 ul{list-style:none;padding:0;margin:0}
 li a{display:block;padding:14px 12px;margin:6px 0;background:#fff;border-radius:10px;
      text-decoration:none;color:#0a58ca;box-shadow:0 1px 3px rgba(0,0,0,.08);word-break:break-all}
 li a.dir{font-weight:600;color:#222}
 p a{color:#0a58ca}
 @media (prefers-color-scheme:dark){body{background:#111;color:#eee}li a,p a{color:#6ea8fe}li a{background:#222}li a.dir{color:#eee}}
</style></head><body>
<h1>📁 {{.Path}}</h1>
<p><a href="/_commentaires">💬 Commentaires de relecture</a></p><ul>
{{if .Parent}}<li><a class="dir" href="../">⬆️ ..</a></li>{{end}}
{{range .Entries}}<li><a class="{{if .Dir}}dir{{end}}" href="{{.Href}}">{{if .Dir}}📁{{else}}📄{{end}} {{.Name}}</a></li>
{{end}}</ul></body></html>`))

type entry struct {
	Name, Href string
	Dir        bool
}

type share struct {
	root string
	file string // vide pour le partage d'un répertoire
}

func openShare(target string) (share, error) {
	full, err := filepath.Abs(target)
	if err != nil {
		return share{}, err
	}
	info, err := os.Stat(full)
	if err != nil {
		return share{}, err
	}
	if info.IsDir() {
		return share{root: full}, nil
	}
	if !info.Mode().IsRegular() {
		return share{}, fmt.Errorf("%q n'est ni un fichier ordinaire ni un répertoire", full)
	}
	return share{root: filepath.Dir(full), file: filepath.Base(full)}, nil
}

func (s share) filePath() string {
	if s.file == "_commentaires" {
		return "/fichier/_commentaires"
	}
	return "/" + s.file
}

func (s share) handler(comments *store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/_commentaires/api", comments.apiHandler)
	mux.HandleFunc("/_commentaires", comments.reviewHandler)
	mux.HandleFunc("/_commentaires/widget.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(widgetJS)
	})
	registerPDF(mux)
	if s.file != "" {
		mux.HandleFunc("/", s.singleFileHandler)
	} else {
		mux.HandleFunc("/", s.directoryHandler())
	}
	return mux
}

func (s share) singleFileHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-cache")
	p := s.filePath()
	if r.URL.Path == "/" {
		u := url.URL{Path: p, RawQuery: r.URL.RawQuery}
		http.Redirect(w, r, u.String(), http.StatusFound)
		return
	}
	if r.URL.Path != p {
		http.NotFound(w, r)
		return
	}
	log.Printf("%s %s", r.RemoteAddr, r.URL.Path)
	full := filepath.Join(s.root, s.file)
	info, err := os.Stat(full)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	if serveDocument(w, r, full, p, false) {
		return
	}
	f, err := os.Open(full)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	http.ServeContent(w, r, s.file, info.ModTime(), f)
}

// serveDocument affiche les formats annotables et laisse le serveur de fichiers
// traiter les originaux et les autres formats.
func serveDocument(w http.ResponseWriter, r *http.Request, full, p string, folder bool) bool {
	if isPDF(p) {
		if r.URL.Query().Get("raw") == "1" {
			w.Header().Set("Content-Type", "application/pdf")
			return false
		}
		servePDF(w, p, folder)
		return true
	}
	if isHTML(full) && serveHTML(w, full) {
		return true
	}
	return serveSource(w, r, full, p, folder)
}

func (s share) directoryHandler() http.HandlerFunc {
	files := http.FileServer(http.Dir(s.root))
	return func(w http.ResponseWriter, r *http.Request) {
		log.Printf("%s %s", r.RemoteAddr, r.URL.Path)
		w.Header().Set("Cache-Control", "no-cache")

		p := path.Clean("/" + r.URL.Path)
		full := filepath.Join(s.root, filepath.FromSlash(p))
		info, err := os.Stat(full)
		if err != nil || !info.IsDir() {
			if err == nil && info.Mode().IsRegular() && serveDocument(w, r, full, p, true) {
				return
			}
			files.ServeHTTP(w, r)
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/") {
			http.Redirect(w, r, r.URL.Path+"/", http.StatusMovedPermanently)
			return
		}
		// Un index.html présent est servi à la place de la liste.
		if serveHTML(w, filepath.Join(full, "index.html")) {
			return
		}
		des, err := os.ReadDir(full)
		if err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		var entries []entry
		for _, de := range des {
			name := de.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			isDir := de.IsDir()
			if !isDir && de.Type()&os.ModeSymlink != 0 {
				if st, err := os.Stat(filepath.Join(full, name)); err == nil {
					isDir = st.IsDir()
				}
			}
			href := url.PathEscape(name)
			if isDir {
				href += "/"
			}
			entries = append(entries, entry{Name: name, Href: href, Dir: isDir})
		}
		// Dossiers d'abord, puis ordre alphabétique.
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].Dir != entries[j].Dir {
				return entries[i].Dir
			}
			return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
		})
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		listing.Execute(w, struct {
			Path    string
			Parent  bool
			Entries []entry
		}{p, p != "/", entries})
	}
}

// localIPs renvoie les adresses IPv4 privées de la machine.
func localIPs() []string {
	var ips []string
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok {
				if ip4 := ipn.IP.To4(); ip4 != nil && ip4.IsPrivate() {
					ips = append(ips, ip4.String())
				}
			}
		}
	}
	return ips
}

// preferredIP renvoie l'IP utilisée pour sortir sur le réseau (souvent le Wi-Fi).
func preferredIP() string {
	conn, err := net.Dial("udp", "8.8.8.8:80") // aucun paquet n'est envoyé
	if err != nil {
		return ""
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP.String()
}

func main() {
	port := flag.Int("port", 8000, "port d'écoute")
	noQR := flag.Bool("noqr", false, "ne pas afficher le QR code")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "SofaNotes ouvre un PDF, une page HTML ou du code à relire sur un téléphone.")
		fmt.Fprintf(os.Stderr, "Usage : %s [-port 8000] [-noqr] [fichier ou répertoire]\n", filepath.Base(os.Args[0]))
		flag.PrintDefaults()
		fmt.Fprintln(os.Stderr, "\nSans chemin, SofaNotes partage le répertoire courant.")
		fmt.Fprintf(os.Stderr, "Scannez le QR code depuis le même réseau. Les remarques sont exportées dans %s.\n", mdName)
	}
	flag.Parse()

	if flag.NArg() > 1 {
		flag.Usage()
		os.Exit(2)
	}
	target := "."
	if flag.NArg() == 1 {
		target = flag.Arg(0)
	}
	s, err := openShare(target)
	if err != nil {
		log.Fatal(err)
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", *port))
	if err != nil {
		log.Fatalf("impossible d'écouter sur le port %d : %v (essayez -port 8080)", *port, err)
	}
	listenPort := ln.Addr().(*net.TCPAddr).Port
	comments, err := newStore(s)
	if err != nil {
		log.Fatal(err)
	}
	if len(comments.items) > 0 {
		if err := comments.writeExport(); err != nil {
			log.Printf("export des commentaires : %v", err)
		}
	}

	fmt.Printf("\nPartage de : %s\n\n", filepath.Join(s.root, s.file))
	ips := localIPs()
	// On privilégie l'IP de sortie (souvent le Wi-Fi) si elle est locale.
	best := ""
	if len(ips) > 0 {
		best = ips[0]
		pref := preferredIP()
		for _, ip := range ips {
			if ip == pref {
				best = pref
			}
		}
	}
	for _, ip := range ips {
		fmt.Printf("  http://%s:%d/\n", ip, listenPort)
	}
	fmt.Printf("  http://localhost:%d/  (sur cet ordinateur)\n\n", listenPort)
	if best != "" && !*noQR {
		u := fmt.Sprintf("http://%s:%d/", best, listenPort)
		fmt.Printf("Scannez ce QR code avec votre téléphone (%s) :\n\n", u)
		qrterminal.GenerateWithConfig(u, qrterminal.Config{
			Level: qrterminal.L, Writer: os.Stdout, HalfBlocks: true,
			BlackChar: qrterminal.BLACK_BLACK, WhiteChar: qrterminal.WHITE_WHITE,
			WhiteBlackChar: qrterminal.WHITE_BLACK, BlackWhiteChar: qrterminal.BLACK_WHITE,
			QuietZone: 2,
		})
	}
	fmt.Printf("\nCommentaires de relecture : %s\n", comments.markdownPath)
	fmt.Println("Le téléphone doit être sur le même Wi-Fi. Ctrl+C pour arrêter.")
	log.Fatal(http.Serve(ln, s.handler(comments)))
}

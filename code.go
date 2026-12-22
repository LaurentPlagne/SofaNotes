package main

// Affichage des fichiers sources sur le téléphone : numéros de ligne, coloration
// syntaxique simple (Julia, C/C++ et quelques formats courants), et sélection
// de lignes pour les commentaires de relecture.

import (
	"bytes"
	"html"
	"html/template"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const maxSourceSize = 2 << 20

type lang struct {
	Name         string // nom pour les blocs de code Markdown
	LineComment  []string
	BlockComment [2]string
	Keywords     map[string]bool
	CharQuote    bool // ' délimite un caractère
	Preproc      bool // # en début de ligne (C/C++)
	Macros       bool // @macro (Julia)
}

func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var (
	langJulia = &lang{Name: "julia", LineComment: []string{"#"}, BlockComment: [2]string{"#=", "=#"},
		CharQuote: true, Macros: true, Keywords: words(`function end if else elseif for while return
		module using import export struct mutable abstract type primitive begin let do try catch
		finally macro quote const global local in isa where break continue baremodule true false
		nothing missing Inf NaN`)}
	langCpp = &lang{Name: "cpp", LineComment: []string{"//"}, BlockComment: [2]string{"/*", "*/"},
		CharQuote: true, Preproc: true, Keywords: words(`alignas alignof auto bool break case catch char
		char8_t char16_t char32_t class concept const consteval constexpr constinit const_cast continue
		co_await co_return co_yield decltype default delete do double dynamic_cast else enum explicit
		export extern false float for friend goto if inline int long mutable namespace new noexcept
		nullptr operator override final private protected public register reinterpret_cast requires
		return short signed sizeof static static_assert static_cast struct switch template this
		thread_local throw true try typedef typeid typename union unsigned using virtual void volatile
		wchar_t while size_t std NULL`)}
	langPython = &lang{Name: "python", LineComment: []string{"#"}, Keywords: words(`def class return if
		elif else for while in import from as with try except finally raise pass break continue lambda
		yield None True False and or not is global nonlocal async await`)}
	langShell = &lang{Name: "sh", LineComment: []string{"#"}, Keywords: words(`if then else elif fi for
		while do done case esac function return in export local`)}
	langCMake = &lang{Name: "cmake", LineComment: []string{"#"}, Keywords: map[string]bool{}}
	langTOML  = &lang{Name: "toml", LineComment: []string{"#"}, Keywords: words("true false")}
	langPlain = &lang{Name: "", Keywords: map[string]bool{}}
)

var langByExt = map[string]*lang{
	".jl": langJulia,
	".c":  langCpp, ".h": langCpp, ".cc": langCpp, ".cpp": langCpp, ".cxx": langCpp, ".c++": langCpp,
	".hh": langCpp, ".hpp": langCpp, ".hxx": langCpp, ".h++": langCpp, ".ipp": langCpp, ".tpp": langCpp,
	".inl": langCpp, ".cu": langCpp, ".cuh": langCpp, ".js": langCpp, ".ts": langCpp, ".go": langCpp,
	".rs": langCpp, ".java": langCpp,
	".py": langPython,
	".sh": langShell, ".bash": langShell, ".zsh": langShell,
	".cmake": langCMake,
	".toml":  langTOML, ".yml": langTOML, ".yaml": langTOML, ".cfg": langTOML, ".ini": langTOML,
	".md": langPlain, ".txt": langPlain, ".json": langPlain, ".tex": langPlain, ".rst": langPlain,
	".csv": langPlain, ".mk": langShell,
}

var langByName = map[string]*lang{
	"cmakelists.txt": langCMake, "makefile": langShell, "dockerfile": langShell,
	"license": langPlain, "readme": langPlain, "project.toml": langTOML, "manifest.toml": langTOML,
}

// sourceLang renvoie le langage d'un fichier source affichable, ou nil.
func sourceLang(file string) *lang {
	base := strings.ToLower(filepath.Base(file))
	if l, ok := langByName[base]; ok {
		return l
	}
	return langByExt[strings.ToLower(filepath.Ext(base))]
}

type token struct {
	class string // "" (texte), k, s, c, n, p (préprocesseur), m (macro)
	text  string
}

func isIdent(c byte) bool {
	return c == '_' || c == '!' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c >= 0x80
}

// tokenize découpe le source en jetons colorés ; volontairement simple.
func tokenize(src string, l *lang) []token {
	var toks []token
	emit := func(class, text string) {
		if n := len(toks); n > 0 && toks[n-1].class == class {
			toks[n-1].text += text
		} else {
			toks = append(toks, token{class, text})
		}
	}
	lineStart := true
	for i := 0; i < len(src); {
		c := src[i]
		rest := src[i:]
		switch {
		case l.BlockComment[0] != "" && strings.HasPrefix(rest, l.BlockComment[0]):
			end := strings.Index(rest[len(l.BlockComment[0]):], l.BlockComment[1])
			n := len(rest)
			if end >= 0 {
				n = len(l.BlockComment[0]) + end + len(l.BlockComment[1])
			}
			emit("c", rest[:n])
			i += n
			continue
		case hasAnyPrefix(rest, l.LineComment) || (l.Preproc && lineStart && c == '#'):
			n := strings.IndexByte(rest, '\n')
			if n < 0 {
				n = len(rest)
			}
			class := "c"
			if l.Preproc && c == '#' {
				class = "p"
				// Les directives peuvent se poursuivre avec un \ en fin de ligne.
				for n < len(rest) && n > 0 && rest[n-1] == '\\' {
					if m := strings.IndexByte(rest[n+1:], '\n'); m >= 0 {
						n += 1 + m
					} else {
						n = len(rest)
					}
				}
			}
			emit(class, rest[:n])
			i += n
			continue
		case c == '"' || c == '`' || (c == '\'' && l.CharQuote && (i == 0 || !isIdent(src[i-1]) && src[i-1] != ')' && src[i-1] != ']')):
			q := string(c)
			if strings.HasPrefix(rest, `"""`) {
				q = `"""`
			}
			n := len(q)
			for n < len(rest) {
				if rest[n] == '\\' {
					n += 2
					continue
				}
				if strings.HasPrefix(rest[n:], q) {
					n += len(q)
					break
				}
				if rest[n] == '\n' && len(q) == 1 && c != '`' {
					break
				}
				n++
			}
			if n > len(rest) {
				n = len(rest)
			}
			emit("s", rest[:n])
			i += n
			lineStart = false
			continue
		case l.Macros && c == '@' && i+1 < len(src) && isIdent(src[i+1]):
			n := 1
			for n < len(rest) && (isIdent(rest[n]) || rest[n] == '.') {
				n++
			}
			emit("m", rest[:n])
			i += n
			lineStart = false
			continue
		case c >= '0' && c <= '9' && (i == 0 || !isIdent(src[i-1])):
			n := 1
			for n < len(rest) && (isIdent(rest[n]) || rest[n] == '.') {
				n++
			}
			emit("n", rest[:n])
			i += n
			lineStart = false
			continue
		case isIdent(c) && c != '!':
			n := 1
			for n < len(rest) && isIdent(rest[n]) {
				n++
			}
			if l.Keywords[rest[:n]] {
				emit("k", rest[:n])
			} else {
				emit("", rest[:n])
			}
			i += n
			lineStart = false
			continue
		}
		if c == '\n' {
			lineStart = true
		} else if c != ' ' && c != '\t' {
			lineStart = false
		}
		emit("", string(c))
		i++
	}
	return toks
}

func hasAnyPrefix(s string, ps []string) bool {
	for _, p := range ps {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// highlight renvoie le HTML coloré de chaque ligne.
func highlight(src string, l *lang) []template.HTML {
	var lines []template.HTML
	var cur strings.Builder
	for _, t := range tokenize(src, l) {
		parts := strings.Split(t.text, "\n")
		for j, p := range parts {
			if j > 0 {
				lines = append(lines, template.HTML(cur.String()))
				cur.Reset()
			}
			if p == "" {
				continue
			}
			if t.class != "" {
				cur.WriteString(`<span class="` + t.class + `">` + html.EscapeString(p) + `</span>`)
			} else {
				cur.WriteString(html.EscapeString(p))
			}
		}
	}
	if cur.Len() > 0 {
		lines = append(lines, template.HTML(cur.String()))
	}
	return lines
}

var codePage = template.Must(template.New("code").Funcs(template.FuncMap{"inc": func(i int) int { return i + 1 }}).Parse(`<!doctype html>
<html lang="fr"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Name}}</title>
<style>
 :root{--bg:#fff;--fg:#24292f;--num:#8c959f;--on:#fff3b0;--k:#cf222e;--s:#0a3069;--c:#6e7781;--n:#0550ae;--p:#8250df;--m:#8250df;--bar:#f6f8fa}
 @media (prefers-color-scheme:dark){:root{--bg:#0d1117;--fg:#c9d1d9;--num:#6e7681;--on:#3b3415;--k:#ff7b72;--s:#a5d6ff;--c:#8b949e;--n:#79c0ff;--p:#d2a8ff;--m:#d2a8ff;--bar:#161b22}}
 body{margin:0;background:var(--bg);color:var(--fg);font-family:-apple-system,system-ui,sans-serif}
 header{position:sticky;top:0;background:var(--bar);padding:10px 12px;font-size:14px;z-index:5;
        display:flex;gap:10px;align-items:center;border-bottom:1px solid rgba(128,128,128,.2)}
 header b{flex:1;word-break:break-all} header a{color:inherit;text-decoration:none}
 header button{font-size:12px;border:1px solid var(--num);border-radius:6px;padding:3px 6px;background:none;color:inherit}
 header .font-size{min-width:44px;min-height:44px;font-size:16px}
 .code{font:13px/1.5 ui-monospace,SFMono-Regular,Menlo,monospace;padding:6px 0 90px;overflow-x:auto}
 body.large-code .code{font-size:19px}
 .l{display:flex;min-width:max-content}
 body.wrapped .l{min-width:0} body.wrapped .t{white-space:pre-wrap;word-break:break-word}
 .ln{flex:none;width:3.6em;padding-right:10px;text-align:right;color:var(--num);user-select:none;-webkit-user-select:none;cursor:pointer}
 .t{white-space:pre;padding-right:16px;flex:1}
 .l.on{background:var(--on)} .l.has .ln{color:#d63384;font-weight:700}
 .k{color:var(--k)} .s{color:var(--s)} .c{color:var(--c);font-style:italic} .n{color:var(--n)}
 .p{color:var(--p)} .m{color:var(--m)}
</style></head><body>
<header>{{if .Folder}}<a href="./">⬅️</a>{{end}}<b>{{.Path}}</b><button class="wrap" onclick="document.body.classList.toggle('wrapped')">↩︎ retour ligne</button><button class="font-size" aria-label="Grands caractères" aria-pressed="false">A+</button><a href="?raw=1">brut</a></header>
<div class="code">{{range $i, $l := .Lines}}<div class="l" id="L{{inc $i}}"><span class="ln">{{inc $i}}</span><span class="t">{{$l}}</span></div>
{{end}}</div>
<script>
(function(){
  var fontButton = document.querySelector('.font-size');
  function setLargeFont(large){
    document.body.classList.toggle('large-code', large);
    fontButton.setAttribute('aria-pressed', String(large));
    fontButton.textContent = large ? 'A−' : 'A+';
  }
  try { setLargeFont(localStorage.getItem('serveur-html-large-code') === '1'); } catch (e) {}
  fontButton.onclick = function(){
    var large = !document.body.classList.contains('large-code');
    setLargeFont(large);
    try { localStorage.setItem('serveur-html-large-code', large ? '1' : '0'); } catch (e) {}
  };
  // Touchez un numéro de ligne, puis un second pour étendre à une plage.
  var a = 0, b = 0;
  var rows = document.querySelectorAll('.l');
  function paint(){ for (var i = 0; i < rows.length; i++) rows[i].classList.toggle('on', a && i+1 >= a && i+1 <= b); }
  document.querySelector('.code').addEventListener('click', function(e){
    var n = e.target.closest('.ln'); if (!n) return;
    var k = +n.textContent;
    if (a && a === b && k === a) { a = b = 0; }
    else if (a && a === b) { a = Math.min(a, k); b = Math.max(b, k); }
    else { a = b = k; }
    paint();
  });
  function lineOf(node){ var el = node.nodeType === 1 ? node : node.parentElement; var l = el && el.closest('.l'); return l ? +l.id.slice(1) : 0; }
  window.commentHint = 'Touchez un numéro de ligne (puis un second pour une plage) avant 💬.';
  window.commentContext = function(sel){
    var x = a, y = b;
    if (!x && sel && sel.range) { x = lineOf(sel.range.startContainer); y = lineOf(sel.range.endContainer) || x; }
    if (!x) return null;
    var text = [];
    for (var i = x; i <= y && i - x < 60; i++) text.push(rows[i-1].querySelector('.t').textContent);
    return { lines: x === y ? '' + x : x + '-' + y, passage: text.join('\n') };
  };
  window.commentSaved = function(){ a = b = 0; paint(); window.commentMark(); };
  window.commentMark = function(){
    fetch('/_commentaires/api?page=' + encodeURIComponent(decodeURIComponent(location.pathname))).then(function(r){ return r.json(); }).then(function(cs){
      for (var i = 0; i < rows.length; i++) rows[i].classList.remove('has');
      cs.forEach(function(c){ if (!c.lines) return; var p = c.lines.split('-'); for (var i = +p[0]; i <= +(p[1]||p[0]); i++) if (rows[i-1]) rows[i-1].classList.add('has'); });
    });
  };
  window.commentMark();
  if (/^#L\d+$/.test(location.hash)) { a = b = +location.hash.slice(2); paint(); }
})();
</script>
<script src="/_commentaires/widget.js" defer></script>
</body></html>`))

// serveSource affiche un fichier source avec le bouton de commentaire.
// Renvoie false si le fichier n'est pas un source affichable.
func serveSource(w http.ResponseWriter, r *http.Request, file, urlPath string, folder bool) bool {
	if r.URL.Query().Get("raw") != "" {
		return false
	}
	l := sourceLang(file)
	if l == nil {
		return false
	}
	st, err := os.Stat(file)
	if err != nil || st.Size() > maxSourceSize {
		return false
	}
	b, err := os.ReadFile(file)
	if err != nil || bytes.IndexByte(b, 0) >= 0 || !utf8.Valid(b) {
		return false
	}
	src := strings.ReplaceAll(string(b), "\r\n", "\n")
	src = strings.TrimSuffix(src, "\n")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	codePage.Execute(w, struct {
		Name, Path string
		Lines      []template.HTML
		Folder     bool
	}{path.Base(urlPath), urlPath, highlight(src, l), folder})
	return true
}

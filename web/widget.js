// Bouton 💬 pour les pages HTML, les sources et les PDF.
(function () {
  if (window.__commentWidget) return;
  window.__commentWidget = true;

  var API = '/_commentaires/api';
  var page = decodeURIComponent(location.pathname);
  var lastSel = null; // dernière sélection non vide : le toucher du bouton l'efface souvent

  document.addEventListener('selectionchange', function () {
    var sel = window.getSelection();
    if (sel && sel.rangeCount && sel.toString().trim()) {
      lastSel = { text: sel.toString().trim(), range: sel.getRangeAt(0).cloneRange() };
      btn.classList.add('sel');
    } else if (lastSel) {
      // Sélection abandonnée ; délai pour laisser le toucher du bouton la récupérer.
      setTimeout(function () {
        var s = window.getSelection();
        if (!wrap.classList.contains('open') && !(s && s.toString().trim())) {
          lastSel = null;
          btn.classList.remove('sel');
        }
      }, 800);
    }
  });

  // Titre de la section qui contient le passage (ou le haut de l'écran).
  function section(range) {
    var hs = document.querySelectorAll('h1,h2,h3,h4');
    var found = '';
    for (var i = 0; i < hs.length; i++) {
      var h = hs[i];
      var before = range
        ? h.compareDocumentPosition(range.startContainer) & Node.DOCUMENT_POSITION_FOLLOWING
        : h.getBoundingClientRect().top < 80;
      if (before || (range && h.contains(range.startContainer))) found = h.textContent;
      else if (range) break;
    }
    return found.replace(/[¶#]\s*$/, '').replace(/\s+/g, ' ').trim().slice(0, 150);
  }

  var host = document.createElement('div');
  var root = host.attachShadow({ mode: 'open' });
  root.innerHTML =
    '<style>' +
    ':host{all:initial}' +
    '*{box-sizing:border-box;font-family:-apple-system,system-ui,sans-serif}' +
    '.surface{position:fixed;top:0;left:0;width:100%;height:100%;z-index:2147483646;pointer-events:none;transform-origin:top left}' +
    '.fab,.back,.sheet{position:absolute;pointer-events:auto}' +
    '.fab{right:16px;bottom:16px;width:56px;height:56px;border-radius:50%;border:0;' +
    'background:#0a58ca;color:#fff;font-size:26px;box-shadow:0 3px 10px rgba(0,0,0,.3);z-index:2147483646;cursor:pointer}' +
    '.fab.sel{background:#d63384}' +
    '.badge{position:absolute;top:-4px;right:-4px;background:#fff;color:#0a58ca;border-radius:10px;' +
    'font-size:12px;font-weight:700;padding:2px 6px;min-width:20px;box-shadow:0 1px 3px rgba(0,0,0,.3)}' +
    '.badge:empty{display:none}' +
    '.back{inset:0;background:rgba(0,0,0,.35);z-index:2147483646;display:none}' +
    '.sheet{left:0;right:0;bottom:0;max-height:90%;overflow:auto;background:#fff;color:#222;' +
    'border-radius:16px 16px 0 0;padding:16px;z-index:2147483647;display:none;max-width:700px;margin:auto}' +
    '.open .back,.open .sheet{display:block}.open .fab{display:none}' +
    '.q{border-left:3px solid #d63384;padding:4px 10px;color:#555;font-size:14px;max-height:120px;overflow:auto;white-space:pre-wrap;margin:0 0 8px}' +
    '.q.code{font:12px/1.4 ui-monospace,Menlo,monospace;white-space:pre}' +
    '.s{font-size:12px;color:#777;margin-bottom:8px}' +
    'textarea{width:100%;min-height:110px;font-size:16px;padding:10px;border-radius:10px;border:1px solid #ccc;background:inherit;color:inherit}' +
    '.row{display:flex;gap:8px;margin-top:10px;align-items:center}' +
    '.row button{flex:1;font-size:16px;padding:12px;border-radius:10px;border:0}' +
    '.ok{background:#0a58ca;color:#fff}.ko{background:#eee;color:#222}' +
    '.hint{font-size:12px;color:#888;margin-top:6px}' +
    'h3{font-size:14px;margin:18px 0 6px}' +
    '.c{font-size:14px;padding:8px 0;border-top:1px solid #eee;display:flex;gap:8px}' +
    '.c div{flex:1;white-space:pre-wrap}.c em{color:#777;display:block;font-size:12px}' +
    '.c button{border:0;background:none;font-size:18px}' +
    'a{color:#0a58ca;font-size:14px}' +
    '@media (prefers-color-scheme:dark){.sheet{background:#1e1e1e;color:#eee}.q{color:#bbb}.ko{background:#333;color:#eee}' +
    'textarea{border-color:#444}.c{border-color:#333}a{color:#6ea8fe}}' +
    '</style>' +
    '<div class="back"></div>' +
    '<button class="fab" title="Commenter">💬<span class="badge"></span></button>' +
    '<div class="sheet">' +
    '<div class="s"></div><p class="q"></p>' +
    '<textarea placeholder="Votre remarque… (🎤 du clavier pour dicter)"></textarea>' +
    '<div class="row"><button class="ko">Annuler</button><button class="ok">Enregistrer</button></div>' +
    '<div class="hint">Astuce : sélectionnez un passage avant de toucher 💬 pour le joindre au commentaire.</div>' +
    '<h3></h3><div class="list"></div>' +
    '<p><a href="/_commentaires">Tous les commentaires →</a></p>' +
    '</div>';

  var $ = function (s) { return root.querySelector(s); };
  var wrap = document.createElement('div');
  wrap.className = 'surface';
  while (root.childNodes.length > 1) wrap.appendChild(root.childNodes[1]);
  root.appendChild(wrap);
  var btn = $('.fab'), ta = $('textarea'), current = null;

  // Anchor the controls to the part of the page the user can see after zooming.
  var visual = window.visualViewport, viewportFrame = 0;
  function fitViewport() {
    viewportFrame = 0;
    var scale = visual.scale || 1;
    wrap.style.width = visual.width * scale + 'px';
    wrap.style.height = visual.height * scale + 'px';
    wrap.style.transform = 'translate(' + visual.offsetLeft + 'px,' + visual.offsetTop + 'px) scale(' + 1 / scale + ')';
  }
  function updateViewport() {
    if (!viewportFrame) viewportFrame = requestAnimationFrame(fitViewport);
  }
  if (visual) {
    visual.addEventListener('resize', updateViewport);
    visual.addEventListener('scroll', updateViewport);
    fitViewport();
  }

  function refresh() {
    fetch(API + '?page=' + encodeURIComponent(page)).then(function (r) { return r.json(); }).then(function (cs) {
      $('.badge').textContent = cs.length || '';
      $('h3').textContent = cs.length ? (window.commentJump ? 'Dans ce PDF' : 'Sur cette page') + ' (' + cs.length + ')' : '';
      var list = $('.list');
      list.innerHTML = '';
      cs.forEach(function (c) {
        var d = document.createElement('div');
        d.className = 'c';
        var t = document.createElement('div');
        if (c.pdf || c.lines || c.passage) {
          var em = document.createElement('em');
          var q = c.passage || '';
          if (q.length > 80) q = q.slice(0, 80) + '…';
          if (c.pdf) {
            var link = document.createElement('a');
            link.href = '#page=' + c.pdf.page + '&note=' + c.id;
            link.textContent = 'Page ' + c.pdf.page;
            if (window.commentJump) {
              link.onclick = function (event) {
                if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
                event.preventDefault();
                close();
                window.commentJump(c);
              };
            }
            em.appendChild(link);
            if (q) em.appendChild(document.createTextNode(' · « ' + q + ' »'));
          } else {
            em.textContent = c.lines ? 'L' + c.lines + (q ? ' · ' + q.split('\n')[0] : '') : '« ' + q + ' »';
          }
          t.appendChild(em);
        }
        t.appendChild(document.createTextNode(c.text));
        var x = document.createElement('button');
        x.textContent = '🗑';
        x.onclick = function () {
          fetch(API + '?id=' + c.id, { method: 'DELETE' }).then(function () {
            refresh();
            if (window.commentMark) window.commentMark();
          });
        };
        d.appendChild(t);
        d.appendChild(x);
        list.appendChild(d);
      });
      if (window.commentList) window.commentList(cs);
    });
  }

  function open() {
    // Les afficheurs de code et de PDF fournissent le repère de la remarque.
    var ctx = window.commentContext ? window.commentContext(lastSel) : null;
    if (window.commentContext) {
      current = { text: ctx ? ctx.passage : '', section: '', lines: ctx && ctx.lines || '', pdf: ctx && ctx.pdf || undefined };
      $('.s').textContent = ctx && ctx.label || (current.lines
        ? (current.lines.indexOf('-') > 0 ? 'Lignes ' : 'Ligne ') + current.lines : 'Fichier entier');
    } else {
      var sec = section(lastSel && lastSel.range);
      current = { text: lastSel ? lastSel.text : '', section: sec, lines: '' };
      $('.s').textContent = sec ? '§ ' + sec : '';
    }
    $('.q').textContent = current.text;
    $('.q').style.display = current.text ? '' : 'none';
    $('.q').classList.toggle('code', !!current.lines);
    wrap.classList.add('open');
    ta.focus({ preventScroll: true });
  }

  function close() {
    wrap.classList.remove('open');
    ta.blur();
  }

  btn.onclick = open;
  $('.back').onclick = close;
  $('.ko').onclick = close;
  $('.ok').onclick = function () {
    var text = ta.value.trim();
    if (!text) { ta.focus(); return; }
    var ok = $('.ok');
    ok.disabled = true;
    fetch(API, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ page: page, section: current.section, lines: current.lines, pdf: current.pdf, passage: current.text, text: text })
    }).then(function (r) {
      ok.disabled = false;
      if (!r.ok) throw new Error();
      ta.value = '';
      lastSel = null;
      btn.classList.remove('sel');
      var s = window.getSelection();
      if (s) s.removeAllRanges();
      close();
      refresh();
      if (window.commentSaved) window.commentSaved();
    }).catch(function () {
      ok.disabled = false;
      alert("Le commentaire n'a pas pu être enregistré. Le serveur tourne-t-il toujours ?");
    });
  };

  if (window.commentHint) $('.hint').textContent = window.commentHint;
  document.body.appendChild(host);
  refresh();
})();

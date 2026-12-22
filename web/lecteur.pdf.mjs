import { getDocument, GlobalWorkerOptions, PasswordResponses, TextLayer } from "./pdfjs/build/pdf.min.mjs";

const asset = (name) => new URL("./pdfjs/" + name, import.meta.url).href;
GlobalWorkerOptions.workerSrc = asset("build/pdf.worker.min.mjs");

const viewer = document.getElementById("viewer");
const status = document.getElementById("status");
const original = document.getElementById("original");
const pageInput = document.getElementById("page-number");
const pageSubmit = document.getElementById("page-submit");
const previous = document.getElementById("previous");
const next = document.getElementById("next");
const readingButton = document.getElementById("reading");
const zoomButton = document.getElementById("zoom");
const passwordForm = document.getElementById("password-form");
const passwordInput = document.getElementById("password");

let pdf;
let pageNumber = 1;
let zoom = 1;
let preferReading = matchMedia("(max-width: 600px) and (orientation: portrait)").matches;
let largeText = false;
let revision = 0;
let canvasTask;
let textLayer;
let detailJob;
let detailTimer;
let shown;
let comments = [];
let activeNote = 0;
let pendingScroll = false;

function hashFor(page, note = 0) {
  return "#page=" + page + (note ? "&note=" + note : "");
}

function showLocation() {
  const hash = new URLSearchParams(location.hash.slice(1));
  const number = Number(hash.get("page")) || 1;
  activeNote = Number(hash.get("note")) || 0;
  pendingScroll = !!activeNote;
  showPage(number, true);
}

function navigate(page, note = 0) {
  history.replaceState(null, "", hashFor(page, note));
  showLocation();
}

function updateControls() {
  pageInput.value = pageNumber;
  pageSubmit.hidden = true;
  previous.disabled = pageNumber <= 1;
  next.disabled = pageNumber >= pdf.numPages;
  original.hash = hashFor(pageNumber);
  updateViewControls();
}

function updateViewControls() {
  const ready = shown?.number === pageNumber && shown.preferReading === preferReading;
  const reading = shown?.reading;
  readingButton.disabled = !ready || !shown.text.trim();
  readingButton.textContent = reading ? "PDF" : "Texte";
  readingButton.setAttribute("aria-label", reading ? "Afficher la mise en page PDF" : "Lire en mode texte");
  zoomButton.disabled = !ready;
  const enlarged = reading ? largeText : zoom !== 1;
  const action = reading ? (enlarged ? "Réduire le texte" : "Agrandir le texte") : (enlarged ? "Ajuster" : "Agrandir");
  zoomButton.setAttribute("aria-pressed", String(enlarged));
  zoomButton.setAttribute("aria-label", action);
  zoomButton.textContent = reading ? (enlarged ? "A−" : "A+") : action;
}

function displayWidth() {
  return Math.max(1, Math.min(viewer.clientWidth - 16, 960));
}

function renderCanvas(page, viewport, canvas, width, height, density, left = 0, top = 0) {
  const scale = Math.min(density, Math.sqrt(7_000_000 / (width * height)), 4096 / width, 4096 / height);
  canvas.width = Math.max(1, Math.floor(width * scale));
  canvas.height = Math.max(1, Math.floor(height * scale));
  canvas.setAttribute("aria-hidden", "true");
  const x = canvas.width / width;
  const y = canvas.height / height;
  return page.render({ canvas, viewport, transform: [x, 0, 0, y, -left * x, -top * y] });
}

function cancelDetail() {
  detailJob?.task.cancel();
  detailJob = undefined;
}

function removeDetail(view) {
  if (!view?.detail) return;
  view.detail.canvas.remove();
  view.detail.canvas.width = view.detail.canvas.height = 0;
  view.detail = undefined;
}

function covers(detail, visible, density) {
  return detail && Math.abs(detail.density - density) <= density * .05 &&
    detail.left <= visible.left && detail.top <= visible.top &&
    detail.right >= visible.right && detail.bottom >= visible.bottom;
}

async function renderDetail() {
  const view = shown;
  if (!view || view.reading || view.preferReading !== preferReading ||
      view.number !== pageNumber || view.zoom !== zoom || view.width !== displayWidth()) return;
  const visual = window.visualViewport;
  const density = (devicePixelRatio || 1) * (visual?.scale || 1);
  const { canvas, element, page, viewport } = view;
  const baseDensity = Math.min(canvas.width / viewport.width, canvas.height / viewport.height);
  if (density <= baseDensity * 1.05) {
    cancelDetail();
    removeDetail(view);
    return;
  }

  const box = element.getBoundingClientRect();
  const clip = viewer.getBoundingClientRect();
  const x = visual?.offsetLeft || 0;
  const y = visual?.offsetTop || 0;
  const visible = {
    left: Math.max(0, x - box.left, clip.left - box.left),
    top: Math.max(0, y - box.top),
    right: Math.min(viewport.width, x + (visual?.width ?? innerWidth) - box.left, clip.right - box.left),
    bottom: Math.min(viewport.height, y + (visual?.height ?? innerHeight) - box.top),
  };
  if (visible.left >= visible.right || visible.top >= visible.bottom) {
    cancelDetail();
    return;
  }
  if (covers(view.detail, visible, density)) {
    cancelDetail();
    return;
  }
  if (covers(detailJob, visible, density)) return;
  cancelDetail();

  // Redraw only the visible area and a margin for panning at high zoom.
  const marginX = (visible.right - visible.left) / 4;
  const marginY = (visible.bottom - visible.top) / 4;
  const left = Math.max(0, Math.floor(visible.left - marginX));
  const top = Math.max(0, Math.floor(visible.top - marginY));
  const right = Math.min(viewport.width, Math.ceil(visible.right + marginX));
  const bottom = Math.min(viewport.height, Math.ceil(visible.bottom + marginY));
  const detail = document.createElement("canvas");
  detail.className = "pdf-detail";
  detail.style.left = left + "px";
  detail.style.top = top + "px";
  detail.style.width = right - left + "px";
  detail.style.height = bottom - top + "px";
  const task = renderCanvas(page, viewport, detail, right - left, bottom - top, density, left, top);
  const job = { task, canvas: detail, density, left, top, right, bottom };
  detailJob = job;
  try {
    await task.promise;
    if (detailJob !== job || shown !== view) return;
    removeDetail(view);
    canvas.after(detail);
    view.detail = job;
  } catch (error) {
    if (detailJob === job) console.warn(error);
  } finally {
    if (view.detail !== job) detail.width = detail.height = 0;
    if (detailJob === job) detailJob = undefined;
  }
}

function scheduleDetail() {
  clearTimeout(detailTimer);
  detailTimer = setTimeout(renderDetail, 120);
}

function readingLayer(items) {
  if (!items.some((item) => item.str?.trim())) return;
  const article = document.createElement("article");
  article.className = "reading-text";
  let paragraph = "";
  let line = "";
  let first;
  let previousLine;

  function appendParagraph() {
    if (!paragraph) return;
    const block = document.createElement("p");
    block.dir = "auto";
    block.textContent = paragraph;
    article.append(block);
    paragraph = "";
  }

  function appendLine() {
    if (first && previousLine) {
      const height = Math.max(first.height, previousLine.height, 1);
      const gap = Math.abs(first.transform[5] - previousLine.transform[5]);
      if (gap > height * 1.6 || previousLine.height > first.height * 1.3) appendParagraph();
    }
    // Keep the same characters and line breaks as PDF.js's positioned text layer.
    // HTML wraps that text visually to fit the screen without changing quote offsets.
    paragraph += line;
    previousLine = first || previousLine;
    line = "";
    first = undefined;
  }

  for (const item of items) {
    if (item.str) {
      if (item.str.trim()) first ??= item;
      line += item.str;
    }
    if (item.hasEOL) {
      line += "\n";
      appendLine();
    }
  }
  appendLine();
  appendParagraph();
  return article;
}

async function showPage(number, scrollToTop) {
  if (!pdf) return;
  pageNumber = Math.min(pdf.numPages, Math.max(1, Math.trunc(number)));
  const requested = pageNumber;
  const width = displayWidth();
  const requestedZoom = zoom;
  const requestedReading = preferReading;
  updateControls();
  if (scrollToTop) {
    window.getSelection()?.removeAllRanges();
    window.scrollTo(0, 0);
    viewer.scrollLeft = 0;
  }

  const request = ++revision;
  canvasTask?.cancel();
  textLayer?.cancel();
  canvasTask = textLayer = undefined;
  if (shown?.number === requested && shown.preferReading === requestedReading &&
      (shown.reading || (shown.width === width && shown.zoom === requestedZoom))) {
    status.textContent = shown.message;
    paintMarks();
    scheduleDetail();
    return;
  }
  cancelDetail();
  status.textContent = "Chargement de la page " + requested + "…";

  try {
    const page = await pdf.getPage(requested);
    if (request !== revision) return;
    const content = requestedReading ? await page.getTextContent().catch(() => undefined) : undefined;
    if (request !== revision) return;
    let layer = content && readingLayer(content.items);
    const reading = !!layer;
    const element = document.createElement("div");
    const marks = document.createElement("div");
    marks.className = "marks";
    marks.setAttribute("aria-hidden", "true");
    let viewport, canvas;
    if (reading) {
      element.className = "pdf-reading";
      element.classList.toggle("large", largeText);
      element.append(marks, layer);
    } else {
      const base = page.getViewport({ scale: 1 });
      viewport = page.getViewport({ scale: requestedZoom * width / base.width });
      element.className = "pdf-page";
      element.style.width = viewport.width + "px";
      element.style.height = viewport.height + "px";
      const scale = viewport.scale * viewport.userUnit;
      element.style.setProperty("--total-scale-factor", scale);
      canvas = document.createElement("canvas");
      layer = document.createElement("div");
      layer.className = "textLayer";
      element.append(canvas, marks, layer);
      canvasTask = renderCanvas(page, viewport, canvas, viewport.width, viewport.height, devicePixelRatio || 1);
      textLayer = new TextLayer({
        container: layer,
        textContentSource: content || page.streamTextContent(),
        viewport,
      });
      layer.style.width = viewport.rawDims.pageWidth * scale + "px";
      layer.style.height = viewport.rawDims.pageHeight * scale + "px";
      const textRender = textLayer.render().catch(() => layer.replaceChildren());
      await Promise.all([canvasTask.promise, textRender]);
      if (request !== revision) return;
      canvasTask = textLayer = undefined;
    }

    const spans = [];
    const text = readText(layer, spans);
    const message = text.trim() ? "" : "Page sans texte sélectionnable. Vous pouvez commenter la page entière.";
    removeDetail(shown);
    shown = {
      number: requested, width, zoom: requestedZoom, preferReading: requestedReading,
      reading, element, layer, marks, spans, text, message, page, viewport, canvas,
    };
    viewer.replaceChildren(element);
    status.textContent = message;
    updateViewControls();
    paintMarks();
    scheduleDetail();
    if (!document.getElementById("pdf-comment-widget")) {
      const script = document.createElement("script");
      script.id = "pdf-comment-widget";
      script.src = "/_commentaires/widget.js";
      document.body.append(script);
    }
  } catch (error) {
    if (request !== revision) return;
    console.error(error);
    textLayer?.cancel();
    canvasTask = textLayer = undefined;
    status.textContent = "Impossible d’afficher la page " + requested + ".";
    removeDetail(shown);
    viewer.replaceChildren();
    shown = undefined;
    updateViewControls();
  }
}

// Keep explicit line breaks so that a multi-line quote is readable in the export.
function readText(root, spans) {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT);
  let text = "";
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    if (node.nodeName === "BR") text += "\n";
    if (node.nodeType === Node.TEXT_NODE && node.length) {
      spans?.push({ node, start: text.length, end: text.length + node.length });
      text += node.data;
    }
  }
  return text;
}

function offsetInLayer(container, offset) {
  const before = document.createRange();
  before.selectNodeContents(shown.layer);
  before.setEnd(container, offset);
  return readText(before.cloneContents()).length;
}

function quoteAnchor(selection) {
  const anchor = { page: shown?.number ?? pageNumber };
  const range = selection?.range;
  if (!shown || !range || !shown.layer.contains(range.startContainer) || !shown.layer.contains(range.endContainer)) {
    return { anchor, passage: "" };
  }
  const start = offsetInLayer(range.startContainer, range.startOffset);
  const end = offsetInLayer(range.endContainer, range.endOffset);
  const selected = shown.text.slice(start, end);
  const passage = selected.trim();
  if (!passage) return { anchor, passage: "" };
  anchor.start = start + selected.length - selected.trimStart().length;
  anchor.end = anchor.start + passage.length;
  anchor.prefix = Array.from(shown.text.slice(Math.max(0, anchor.start - 64), anchor.start)).slice(-32).join("");
  anchor.suffix = Array.from(shown.text.slice(anchor.end, anchor.end + 64)).slice(0, 32).join("");
  return { anchor, passage };
}

function findQuote(note) {
  const { passage, pdf: anchor } = note;
  if (!passage) return -1;
  const { text } = shown;
  const { start = 0, end, prefix = "", suffix = "" } = anchor;
  if (text.slice(start, end) === passage &&
      text.endsWith(prefix, start) && text.startsWith(suffix, end)) {
    return start;
  }
  const found = text.indexOf(passage);
  if (found < 0 || text.indexOf(passage, found + 1) < 0) return found;
  let match = -1;
  for (let i = found; i >= 0; i = text.indexOf(passage, i + 1)) {
    if (!text.endsWith(prefix, i) || !text.startsWith(suffix, i + passage.length)) continue;
    if (match >= 0) return -1;
    match = i;
  }
  return match;
}

function paintMarks() {
  if (!shown) return;
  shown.marks.replaceChildren();
  const box = shown.element.getBoundingClientRect();
  for (const note of comments) {
    if (note.pdf?.page !== shown.number) continue;
    const start = findQuote(note);
    if (start < 0) continue;
    const end = start + note.passage.length;
    const range = document.createRange();
    for (const span of shown.spans) {
      if (span.end <= start) continue;
      if (span.start >= end) break;
      range.setStart(span.node, Math.max(0, start - span.start));
      range.setEnd(span.node, Math.min(span.end, end) - span.start);
      for (const rect of range.getClientRects()) {
        if (rect.width < 1 || rect.height < 1) continue;
        const mark = document.createElement("span");
        if (note.id === activeNote) mark.className = "active";
        mark.style.left = rect.left - box.left + "px";
        mark.style.top = rect.top - box.top + "px";
        mark.style.width = rect.width + "px";
        mark.style.height = rect.height + "px";
        shown.marks.append(mark);
      }
    }
  }
  const active = shown.marks.querySelector(".active");
  if (active && pendingScroll) {
    pendingScroll = false;
    active.scrollIntoView({ block: "center", inline: "nearest" });
  }
}

window.commentContext = (selection) => {
  const { anchor, passage } = quoteAnchor(selection);
  return { pdf: anchor, passage, label: "Page " + anchor.page };
};
window.commentHint = "Sélectionnez du texte avant de toucher 💬 pour commenter le passage. Sinon, la remarque porte sur la page affichée.";
window.commentList = (items) => {
  comments = items;
  paintMarks();
};
window.commentJump = (note) => navigate(note.pdf.page, note.id);

previous.addEventListener("click", () => navigate(pageNumber - 1));
next.addEventListener("click", () => navigate(pageNumber + 1));
pageInput.addEventListener("input", () => {
  pageSubmit.hidden = pageInput.value === String(pageNumber);
});
document.getElementById("page-form").addEventListener("submit", (event) => {
  event.preventDefault();
  const page = Number(pageInput.value);
  if (Number.isInteger(page) && page >= 1 && page <= pdf.numPages) {
    pageInput.blur();
    navigate(page);
  } else {
    pageInput.value = pageNumber;
    pageSubmit.hidden = true;
  }
});
zoomButton.addEventListener("click", () => {
  if (shown.reading) {
    largeText = !largeText;
    shown.element.classList.toggle("large", largeText);
    updateViewControls();
    paintMarks();
    return;
  }
  zoom = zoom === 1 ? 1.7 : 1;
  showPage(pageNumber, false);
});
readingButton.addEventListener("click", () => {
  preferReading = !shown.reading;
  pendingScroll = !!activeNote;
  showPage(pageNumber, true);
});
window.addEventListener("hashchange", showLocation);
let resizeTimer;
let lastWidth = displayWidth();
window.addEventListener("resize", () => {
  scheduleDetail();
  const width = displayWidth();
  if (width === lastWidth) return;
  lastWidth = width;
  clearTimeout(resizeTimer);
  resizeTimer = setTimeout(() => showPage(pageNumber, false), 120);
});
window.addEventListener("scroll", scheduleDetail, { passive: true });
viewer.addEventListener("scroll", scheduleDetail, { passive: true });
window.visualViewport?.addEventListener("resize", scheduleDetail);
window.visualViewport?.addEventListener("scroll", scheduleDetail, { passive: true });

const loading = getDocument({
  url: original.href,
  cMapUrl: asset("cmaps/"),
  iccUrl: asset("iccs/"),
  standardFontDataUrl: asset("standard_fonts/"),
  wasmUrl: asset("wasm/"),
});
loading.onPassword = (unlock, reason) => {
  status.textContent = reason === PasswordResponses.INCORRECT_PASSWORD ? "Mot de passe incorrect." : "Ce PDF est protégé.";
  passwordForm.hidden = false;
  passwordInput.focus();
  passwordForm.onsubmit = (event) => {
    event.preventDefault();
    const password = passwordInput.value;
    passwordInput.value = "";
    passwordForm.hidden = true;
    status.textContent = "Ouverture du PDF…";
    unlock(password);
  };
};
try {
  pdf = await loading.promise;
  document.getElementById("page-count").textContent = "/ " + pdf.numPages;
  pageInput.disabled = false;
  showLocation();
} catch (error) {
  console.error(error);
  status.textContent = "Impossible d’ouvrir ce PDF. Essayez le lien « PDF original ».";
}

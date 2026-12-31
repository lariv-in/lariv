const encoder = new TextEncoder();

const CRC32_TABLE = (() => {
  const table = new Uint32Array(256);
  for (let i = 0; i < 256; i++) {
    let c = i;
    for (let j = 0; j < 8; j++) {
      c = (c & 1) ? (0xedb88320 ^ (c >>> 1)) : (c >>> 1);
    }
    table[i] = c >>> 0;
  }
  return table;
})();

function crc32(bytes) {
  let crc = 0xffffffff;
  for (let i = 0; i < bytes.length; i++) {
    crc = CRC32_TABLE[(crc ^ bytes[i]) & 0xff] ^ (crc >>> 8);
  }
  return (crc ^ 0xffffffff) >>> 0;
}

// buildZip packs [{ name, data: Uint8Array }] into an uncompressed (STORE) ZIP archive.
function buildZip(entries) {
  const locals = [];
  const centrals = [];
  let offset = 0;

  for (const entry of entries) {
    const nameBytes = encoder.encode(entry.name);
    const data = entry.data instanceof Uint8Array ? entry.data : new Uint8Array(entry.data);
    const crc = crc32(data);

    const local = new Uint8Array(30 + nameBytes.length);
    const lv = new DataView(local.buffer);
    lv.setUint32(0, 0x04034b50, true);
    lv.setUint16(4, 20, true);
    lv.setUint16(6, 0x0800, true);
    lv.setUint16(8, 0, true);
    lv.setUint32(14, crc, true);
    lv.setUint32(18, data.length, true);
    lv.setUint32(22, data.length, true);
    lv.setUint16(26, nameBytes.length, true);
    local.set(nameBytes, 30);

    const central = new Uint8Array(46 + nameBytes.length);
    const cv = new DataView(central.buffer);
    cv.setUint32(0, 0x02014b50, true);
    cv.setUint16(4, 20, true);
    cv.setUint16(6, 20, true);
    cv.setUint16(8, 0x0800, true);
    cv.setUint16(10, 0, true);
    cv.setUint32(16, crc, true);
    cv.setUint32(20, data.length, true);
    cv.setUint32(24, data.length, true);
    cv.setUint16(28, nameBytes.length, true);
    cv.setUint32(42, offset, true);
    central.set(nameBytes, 46);

    locals.push(local, data);
    centrals.push(central);
    offset += local.length + data.length;
  }

  let cdSize = 0;
  for (const c of centrals) cdSize += c.length;

  const eocd = new Uint8Array(22);
  const ev = new DataView(eocd.buffer);
  ev.setUint32(0, 0x06054b50, true);
  ev.setUint16(8, entries.length, true);
  ev.setUint16(10, entries.length, true);
  ev.setUint32(12, cdSize, true);
  ev.setUint32(16, offset, true);

  const out = new Uint8Array(offset + cdSize + eocd.length);
  let pos = 0;
  for (const part of locals) {
    out.set(part, pos);
    pos += part.length;
  }
  for (const part of centrals) {
    out.set(part, pos);
    pos += part.length;
  }
  out.set(eocd, pos);
  return out;
}

function sanitizeFilename(raw) {
  return String(raw || "")
    .trim()
    .replace(/[^a-zA-Z0-9._-]+/g, "-")
    .replace(/^-+|-+$/g, "");
}

function uniquePdfFilename(card, usedNames) {
  const code = sanitizeFilename(card.employee_code) || `employee-${card.id}`;
  const empName = sanitizeFilename(card.name);
  const base = empName ? `${code}-${empName}` : code;
  let name = `${base}-id-card.pdf`;
  if (usedNames.has(name)) {
    name = `${base}-${card.id}-id-card.pdf`;
  }
  let counter = 2;
  while (usedNames.has(name)) {
    name = `${base}-${card.id}-${counter++}-id-card.pdf`;
  }
  usedNames.add(name);
  return name;
}

function encodeBase64Utf8(str) {
  const bytes = encoder.encode(str);
  let binary = "";
  const chunk = 0x8000;
  for (let i = 0; i < bytes.length; i += chunk) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunk));
  }
  return btoa(binary);
}

function splitSvgPages(svgText) {
  const doc = new DOMParser().parseFromString(svgText, "text/html");
  const root = doc.body.querySelector("svg");
  if (!root) return [svgText];
  const serializer = new XMLSerializer();
  const pages = Array.from(root.querySelectorAll(":scope > g.typst-page"));
  if (pages.length <= 1) {
    if (!root.getAttribute("xmlns")) {
      root.setAttribute("xmlns", "http://www.w3.org/2000/svg");
    }
    return [serializer.serializeToString(root)];
  }
  const defs = Array.from(root.children).filter(
    (el) => el.tagName.toLowerCase() === "defs" || el.tagName.toLowerCase() === "style",
  );
  return pages.map((page) => {
    const clone = root.cloneNode(false);
    if (!clone.getAttribute("xmlns")) {
      clone.setAttribute("xmlns", "http://www.w3.org/2000/svg");
    }
    const w = page.getAttribute("data-page-width");
    const h = page.getAttribute("data-page-height");
    if (w && h) {
      clone.setAttribute("viewBox", `0 0 ${w} ${h}`);
      clone.setAttribute("width", `${w}pt`);
      clone.setAttribute("height", `${h}pt`);
    }
    for (const d of defs) clone.appendChild(d.cloneNode(true));
    const pageClone = page.cloneNode(true);
    pageClone.removeAttribute("transform");
    clone.appendChild(pageClone);
    return serializer.serializeToString(clone);
  });
}

function pasetoToBinaryString(token) {
  const payload = token.startsWith("v4.public.") ? token.slice("v4.public.".length) : token;
  let b64 = payload.replace(/-/g, "+").replace(/_/g, "/");
  while (b64.length % 4) b64 += "=";
  return atob(b64);
}

async function attachQrAsset(assetsObj, qrJwt, qrName = "id-card-aztec.svg") {
  if (!qrJwt) return assetsObj;
  await customElements.whenDefined("lariv-aztec");
  const LarivAztec = customElements.get("lariv-aztec");
  const binary = pasetoToBinaryString(qrJwt);
  const svg = LarivAztec?.toSvg ? LarivAztec.toSvg(binary, { binary: true }) : "";
  if (svg) {
    assetsObj[qrName] = encodeBase64Utf8(svg);
  }
  return assetsObj;
}

class LarivHrIdCardPreview extends HTMLElement {
  async connectedCallback() {
    const typstEl = this.querySelector("lariv-typst");
    if (!typstEl) return;
    const rawAssets = this.getAttribute("assets") || "{}";
    let assetsObj = {};
    try {
      assetsObj = rawAssets.trim() ? JSON.parse(rawAssets) : {};
    } catch {
      assetsObj = {};
    }
    const qrJwt = this.getAttribute("qr-jwt") || "";
    const qrName = this.getAttribute("qr-name") || "id-card-aztec.svg";
    await attachQrAsset(assetsObj, qrJwt, qrName);
    typstEl.setAttribute("assets", JSON.stringify(assetsObj));
  }
}

class LarivHrIdCardsSheet extends HTMLElement {
  #svgCache = new Map();
  #cardCache = new Map();
  #generation = 0;
  #debounce = null;
  #m2m = null;
  #pageSize = null;
  #cardMargin = null;
  #pageMargin = null;
  #toolbar = null;
  #status = null;
  #zipButton = null;
  #zipBusy = false;

  connectedCallback() {
    if (!this.#toolbar) {
      this.#toolbar = document.createElement("div");
      this.#toolbar.style.cssText =
        "display:flex;align-items:center;justify-content:space-between;gap:0.5rem;margin-bottom:0.5rem;";

      this.#status = document.createElement("div");
      this.#status.style.cssText = "font-size:0.875rem;opacity:0.75;";
      this.#status.hidden = true;

      this.#zipButton = document.createElement("button");
      this.#zipButton.type = "button";
      this.#zipButton.textContent = "Download ZIP";
      this.#zipButton.style.cssText =
        "margin-left:auto;font:inherit;font-size:0.875rem;font-weight:700;padding:0.375rem 0.75rem;border-radius:0.25rem;border:1px solid var(--lariv-color-3);background:var(--lariv-color-0);color:var(--lariv-color-0-text);";
      this.#setZipDisabled(true);
      this.#zipButton.addEventListener("click", () => this.#downloadZip());

      this.#toolbar.append(this.#status, this.#zipButton);
      this.prepend(this.#toolbar);
    }

    const m2mId = this.getAttribute("m2m");
    const pageSizeId = this.getAttribute("page-size-input");
    const cardMarginId = this.getAttribute("card-margin-input");
    const pageMarginId = this.getAttribute("page-margin-input");

    this.#m2m = m2mId ? document.getElementById(m2mId) : null;
    this.#pageSize = pageSizeId ? document.getElementById(pageSizeId) : null;
    this.#cardMargin = cardMarginId ? document.getElementById(cardMarginId) : null;
    this.#pageMargin = pageMarginId ? document.getElementById(pageMarginId) : null;

    this.#m2m?.addEventListener("lariv-selection-changed", this.#onInput);
    this.#pageSize?.addEventListener("lariv-selection-changed", this.#onInput);
    this.#pageSize?.addEventListener("input", this.#onInput);
    this.#pageSize?.addEventListener("change", this.#onInput);
    this.#cardMargin?.addEventListener("input", this.#onInput);
    this.#cardMargin?.addEventListener("change", this.#onInput);
    this.#pageMargin?.addEventListener("input", this.#onInput);
    this.#pageMargin?.addEventListener("change", this.#onInput);

    this.#schedule(0);
  }

  disconnectedCallback() {
    this.#m2m?.removeEventListener("lariv-selection-changed", this.#onInput);
    this.#pageSize?.removeEventListener("lariv-selection-changed", this.#onInput);
    this.#pageSize?.removeEventListener("input", this.#onInput);
    this.#pageSize?.removeEventListener("change", this.#onInput);
    this.#cardMargin?.removeEventListener("input", this.#onInput);
    this.#cardMargin?.removeEventListener("change", this.#onInput);
    this.#pageMargin?.removeEventListener("input", this.#onInput);
    this.#pageMargin?.removeEventListener("change", this.#onInput);
    clearTimeout(this.#debounce);
    this.#generation++;
  }

  #onInput = () => {
    this.#schedule(200);
  };

  #schedule(delay) {
    clearTimeout(this.#debounce);
    this.#debounce = setTimeout(() => {
      this.#debounce = null;
      this.#render();
    }, delay);
  }

  #selectedIds() {
    const val = this.#m2m?.value;
    if (Array.isArray(val)) return val.map(String).filter(Boolean);
    if (typeof val === "string" && val.trim() !== "") {
      return val.split(",").map((s) => s.trim()).filter(Boolean);
    }
    return [];
  }

  #inputValue(el, fallback) {
    const v = el?.value;
    if (typeof v === "string" && v.trim() !== "") return v.trim();
    const attr = el?.getAttribute("value");
    if (typeof attr === "string" && attr.trim() !== "") return attr.trim();
    return fallback;
  }

  async #render() {
    const gen = ++this.#generation;
    const isCurrent = () => gen === this.#generation && this.isConnected;
    const typstEl = this.querySelector("lariv-typst");
    if (!typstEl) return;

    const ids = this.#selectedIds();
    const pageSize = this.#inputValue(this.#pageSize, "a4");
    const cardMargin = this.#inputValue(this.#cardMargin, "4mm");
    const pageMargin = this.#inputValue(this.#pageMargin, "10mm");
    const layoutTemplate = this.getAttribute("layout-template") || "";

    if (ids.length === 0) {
      this.#setStatus("");
      this.#setZipDisabled(true);
      typstEl.setAttribute("assets", "{}");
      typstEl.setAttribute("args", JSON.stringify({ cards: [], page_size: pageSize, card_margin: cardMargin, page_margin: pageMargin }));
      typstEl.textContent = layoutTemplate;
      return;
    }

    if (!this.#zipBusy) {
      this.#setZipDisabled(true);
    }
    const ok = await this.#ensureCardsLoaded(ids, isCurrent);
    if (!ok || !isCurrent()) return;

    const cardNames = [];
    const sheetAssets = {};
    ids.forEach((id, empIdx) => {
      const pages = this.#svgCache.get(id) || [];
      pages.forEach((pageSvg, pageIdx) => {
        const name = `card-${empIdx}-p${pageIdx}.svg`;
        cardNames.push(name);
        sheetAssets[name] = encodeBase64Utf8(pageSvg);
      });
    });

    this.#setStatus("");
    if (!this.#zipBusy) {
      this.#setZipDisabled(false);
    }
    typstEl.setAttribute("assets", JSON.stringify(sheetAssets));
    typstEl.setAttribute(
      "args",
      JSON.stringify({
        cards: cardNames,
        page_size: pageSize,
        card_margin: cardMargin,
        page_margin: pageMargin,
      }),
    );
    typstEl.textContent = layoutTemplate;
  }

  async #ensureCardsLoaded(ids, isCurrent) {
    const missing = ids.filter((id) => !this.#cardCache.has(id) || !this.#svgCache.has(id));
    if (missing.length === 0) return true;

    this.#setStatus(`Loading ${missing.length} ID card(s)...`);
    const endpoint = this.getAttribute("data-endpoint");
    const url = new URL(endpoint, location.href);
    for (const id of missing) url.searchParams.append("id", id);

    let payload;
    try {
      const res = await fetch(url.toString(), { credentials: "same-origin" });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      payload = await res.json();
    } catch (err) {
      if (isCurrent()) {
        this.#setStatus(`Failed to load ID cards: ${err.message}`);
      }
      return false;
    }
    if (!isCurrent()) return false;

    await customElements.whenDefined("lariv-typst");
    const LarivTypst = customElements.get("lariv-typst");

    for (const card of payload.cards || []) {
      if (!isCurrent()) return false;
      this.#setStatus(`Compiling ID card for ${card.name || card.id}...`);
      const assetsObj = card.assets ? JSON.parse(card.assets) : {};
      await attachQrAsset(assetsObj, card.qr_jwt || "");
      const idKey = String(card.id);
      this.#cardCache.set(idKey, {
        id: card.id,
        employee_code: card.employee_code || "",
        name: card.name || "",
        source: card.source,
        assetsObj,
      });
      const svgText = await LarivTypst.renderSvg(card.source, {}, assetsObj);
      const pages = splitSvgPages(svgText);
      this.#svgCache.set(idKey, pages);
    }
    return isCurrent();
  }

  async #downloadZip() {
    if (this.#zipBusy) return;
    const ids = this.#selectedIds();
    if (ids.length === 0) return;

    this.#zipBusy = true;
    this.#setZipDisabled(true);
    try {
      const ok = await this.#ensureCardsLoaded(ids, () => this.isConnected);
      if (!ok || !this.isConnected) return;

      await customElements.whenDefined("lariv-typst");
      const LarivTypst = customElements.get("lariv-typst");

      const entries = [];
      const usedNames = new Set();
      for (let i = 0; i < ids.length; i++) {
        if (!this.isConnected) return;
        const card = this.#cardCache.get(ids[i]);
        if (!card) continue;
        this.#setStatus(`Compiling PDF (${i + 1}/${ids.length}) for ${card.name || card.id}...`);
        const pdfBytes = await LarivTypst.renderPdf(card.source, {}, card.assetsObj);
        entries.push({
          name: uniquePdfFilename(card, usedNames),
          data: pdfBytes,
        });
      }
      if (entries.length === 0) {
        this.#setStatus("");
        return;
      }

      this.#setStatus("Creating ZIP archive...");
      const zipBytes = buildZip(entries);
      const url = URL.createObjectURL(new Blob([zipBytes], { type: "application/zip" }));
      const link = document.createElement("a");
      link.href = url;
      link.download = "id-cards.zip";
      document.body.appendChild(link);
      link.click();
      link.remove();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
      this.#setStatus("");
    } catch (err) {
      if (this.isConnected) {
        this.#setStatus(`Failed to create ZIP: ${err.message}`);
      }
    } finally {
      this.#zipBusy = false;
      this.#setZipDisabled(this.#selectedIds().length === 0);
    }
  }

  #setZipDisabled(disabled) {
    if (!this.#zipButton) return;
    this.#zipButton.disabled = disabled;
    this.#zipButton.style.opacity = disabled ? "0.5" : "1";
    this.#zipButton.style.cursor = disabled ? "default" : "pointer";
  }

  #setStatus(msg) {
    if (!this.#status) return;
    this.#status.textContent = msg;
    this.#status.hidden = msg === "";
  }
}

if (!customElements.get("lariv-hr-id-card-preview")) {
  customElements.define("lariv-hr-id-card-preview", LarivHrIdCardPreview);
}

if (!customElements.get("lariv-hr-id-cards-sheet")) {
  customElements.define("lariv-hr-id-cards-sheet", LarivHrIdCardsSheet);
}

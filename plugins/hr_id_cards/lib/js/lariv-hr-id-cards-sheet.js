const encoder = new TextEncoder();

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
  #generation = 0;
  #debounce = null;
  #m2m = null;
  #pageSize = null;
  #cardMargin = null;
  #pageMargin = null;
  #status = null;

  connectedCallback() {
    if (!this.#status) {
      this.#status = document.createElement("div");
      this.#status.style.cssText = "font-size:0.875rem;opacity:0.75;margin-bottom:0.5rem;";
      this.prepend(this.#status);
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
      typstEl.setAttribute("assets", "{}");
      typstEl.setAttribute("args", JSON.stringify({ cards: [], page_size: pageSize, card_margin: cardMargin, page_margin: pageMargin }));
      typstEl.textContent = layoutTemplate;
      return;
    }

    const missing = ids.filter((id) => !this.#svgCache.has(id));
    if (missing.length > 0) {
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
        if (!isCurrent()) return;
        this.#setStatus(`Failed to load ID cards: ${err.message}`);
        return;
      }
      if (!isCurrent()) return;

      await customElements.whenDefined("lariv-typst");
      const LarivTypst = customElements.get("lariv-typst");

      for (const card of payload.cards || []) {
        if (!isCurrent()) return;
        this.#setStatus(`Compiling ID card for ${card.name || card.id}...`);
        const assetsObj = card.assets ? JSON.parse(card.assets) : {};
        await attachQrAsset(assetsObj, card.qr_jwt || "");
        const svgText = await LarivTypst.renderSvg(card.source, {}, assetsObj);
        const pages = splitSvgPages(svgText);
        this.#svgCache.set(String(card.id), pages);
      }
    }

    if (!isCurrent()) return;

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

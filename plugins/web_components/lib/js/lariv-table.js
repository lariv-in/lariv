import "./lariv-icon.js";
import "./lariv-input-select.js";
import "./lariv-table-row.js";
import "./lariv-table-grid-content.js";
import { fetchFragment } from "./lariv-runtime.js";

export function tableStorageKey(table) {
  if (!table) return "";
  const explicit = (table.getAttribute("storage-key") || table.getAttribute("id") || "").trim();
  if (explicit) return explicit;
  const title = (table.getAttribute("title") || "").trim();
  if (title) return `${location.pathname}#${title}`;
  const tables = [...document.querySelectorAll("lariv-table")];
  const idx = tables.indexOf(table);
  return idx > 0 ? `${location.pathname}#${idx}` : location.pathname;
}

export function tableDefaultColumns(table) {
  const raw = (table?.getAttribute("default-columns") || "").trim();
  if (!raw) return null;
  const cols = raw.split(",").map((s) => s.trim()).filter(Boolean);
  return cols.length > 0 ? cols : null;
}

function readStorage(key) {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

const pendingPageSizeRestore = new Set();
const pendingSortRestore = new Set();
const pendingPageRestore = new Set();
const persistedSelections = new Map();
let activeContextMenuTable = null;

function parsePage(raw) {
  const n = Number.parseInt(String(raw ?? "").trim(), 10);
  return Number.isInteger(n) && n > 0 ? String(n) : "";
}

function removeStorage(key) {
  try {
    localStorage.removeItem(key);
  } catch {
    /* ignore storage failures */
  }
}

function writeStorage(key, value) {
  try {
    localStorage.setItem(key, value);
  } catch {
    /* ignore storage failures */
  }
}

function readSessionStorage(key) {
  try {
    return sessionStorage.getItem(key);
  } catch {
    return null;
  }
}

function writeSessionStorage(key, value) {
  try {
    sessionStorage.setItem(key, value);
  } catch {
    /* ignore storage failures */
  }
}

function removeSessionStorage(key) {
  try {
    sessionStorage.removeItem(key);
  } catch {
    /* ignore storage failures */
  }
}

function loadPersistedSelection(storageKey) {
  if (!storageKey) return [];
  if (persistedSelections.has(storageKey)) {
    return persistedSelections.get(storageKey);
  }
  const raw = readSessionStorage(`lariv-table-selection:${storageKey}`);
  if (!raw) return [];
  try {
    const parsed = JSON.parse(raw);
    if (Array.isArray(parsed)) {
      persistedSelections.set(storageKey, parsed);
      return parsed;
    }
  } catch {
    /* ignore invalid JSON */
  }
  return [];
}

function savePersistedSelection(storageKey, items) {
  if (!storageKey) return;
  const list = Array.isArray(items) ? items : [];
  if (list.length === 0) {
    persistedSelections.delete(storageKey);
    removeSessionStorage(`lariv-table-selection:${storageKey}`);
    return;
  }
  persistedSelections.set(storageKey, list);
  writeSessionStorage(`lariv-table-selection:${storageKey}`, JSON.stringify(list));
}

{
  const href = "https://api.fontshare.com/v2/css?f[]=satoshi@400,500,700&display=swap";
  if (!document.querySelector("link[data-lariv-font='satoshi']")) {
    const link = document.createElement("link");
    link.rel = "stylesheet";
    link.href = href;
    link.dataset.larivFont = "satoshi";
    document.head.appendChild(link);
  }
}


const MIN_COLUMN_WIDTH = 48;
const KEYBOARD_RESIZE_STEP = 16;

function rowCells(row) {
  return [...row.children].filter((el) => !el.getAttribute("slot"));
}

function columnKeyForCell(cell, index, usedKeys) {
  const explicit = (cell.getAttribute("data-column") || cell.dataset?.column || "").trim();
  const label = (cell.textContent || "").replace(/[↑↓▲▼]/g, "").replace(/\s+/g, " ").trim();
  let base = explicit || label.toLowerCase();
  if (!base) base = `col-${index}`;
  let key = base;
  let n = 2;
  while (usedKeys.has(key)) {
    key = `${base}#${n++}`;
  }
  usedKeys.add(key);
  return { key, label };
}

function loadColumnWidths(storageKey) {
  if (!storageKey) return {};
  const raw = readStorage(`lariv-table-column-widths:${storageKey}`);
  if (!raw) return {};
  try {
    const parsed = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return {};
    const out = {};
    for (const [k, v] of Object.entries(parsed)) {
      const n = Number(v);
      if (Number.isFinite(n) && n >= MIN_COLUMN_WIDTH) {
        out[k] = Math.round(n);
      }
    }
    return out;
  } catch {
    return {};
  }
}

function saveColumnWidths(storageKey, widths) {
  if (!storageKey) return;
  const entries = Object.entries(widths || {}).filter(([, v]) => Number.isFinite(v) && v >= MIN_COLUMN_WIDTH);
  if (entries.length === 0) {
    removeStorage(`lariv-table-column-widths:${storageKey}`);
    return;
  }
  const clean = {};
  for (const [k, v] of entries) clean[k] = Math.round(v);
  writeStorage(`lariv-table-column-widths:${storageKey}`, JSON.stringify(clean));
}

function setCellWidth(cell, width) {
  if (Number.isFinite(width) && width >= MIN_COLUMN_WIDTH) {
    const px = `${Math.round(width)}px`;
    cell.style.flex = `0 0 ${px}`;
    cell.style.width = px;
    cell.style.minWidth = px;
    cell.style.maxWidth = px;
  } else {
    cell.style.flex = "";
    cell.style.width = "";
    cell.style.minWidth = "";
    cell.style.maxWidth = "";
  }
}

class LarivTable extends HTMLElement {
  #contextMenuRow = null;
  #contextMenuSeq = 0;
  #lastContextMenuEvent = null;
  #columnWidths = {};
  #resizeObserver = null;
  #resizeScrollEl = null;
  #resizeHandles = [];
  #resizeGuide = null;
  #activeResizeCleanup = null;
  #resizeInitPending = false;

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  get defaultColumns() {
    return tableDefaultColumns(this) || [];
  }

  connectedCallback() {
    document.addEventListener("click", this.#closeOverlaysOnOutsideClick);
    document.addEventListener("contextmenu", this.#closeContextMenuOnOutsideContextMenu);
    document.addEventListener("keydown", this.#closeOverlaysOnEscape);
    window.addEventListener("resize", this.#closeContextMenuOnResize);
    if (this.shadowRoot.childElementCount > 0) {
      this.#initColumnResizing();
      return;
    }
    this.shadowRoot.innerHTML = `<style>
:host { display: block; width: 100%; color: var(--lariv-color-0-text); font: inherit; font-family: Satoshi, sans-serif; }
[part="header"] { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 0.5rem; margin: 0.5rem 0; }
[part="title"] { font-size: 1.25rem; font-weight: 600; }
[part="title"]:empty, [part="subtitle"]:empty { display: none; }
[part="subtitle"] { font-size: 0.875rem; color: inherit; font-style: italic; }
[part="actions"] { display: flex; flex-wrap: wrap; gap: 0.5rem; align-items: center; max-width: 100%; }
[part="view"] { flex: none; width: 8rem; margin: 0; }
[part="view"]::part(label) { display: none; }
[part="search-menu"] { display: inline-block; flex: none; }
[part="search-menu"][hidden] { display: none; }
[part="search-button"] { display: inline-flex; align-items: center; justify-content: center; width: 2rem; height: 2rem; padding: 0; list-style: none; cursor: pointer; border-radius: 0.25rem; border: 1px solid var(--lariv-color-2); background: var(--lariv-color-0); color: var(--lariv-color-0-text); }
[part="search-button"]::-webkit-details-marker { display: none; }
[part="search-button"]::marker { content: ""; }
[part="search-button"]:hover { background: var(--lariv-color-1); }
[part="search-panel"] { display: none; position: fixed; z-index: 50; width: min(24rem, calc(100vw - 2rem)); box-sizing: border-box; background: var(--lariv-color-0); border: 1px solid var(--lariv-color-2); border-radius: 0.5rem; padding: 0.75rem; }
[part="search-menu"][open] [part="search-panel"] { display: block; }
[part="search-row"] { display: flex; align-items: center; gap: 0.5rem; }
[part="search-input"] { flex: 1 1 auto; min-width: 0; }
[part="search-submit"] { display: inline-flex; align-items: center; justify-content: center; flex: none; width: 2.5rem; height: 2.5rem; padding: 0; cursor: pointer; border-radius: 0.25rem; border: 1px solid var(--lariv-selection-4); background: var(--lariv-selection-4); color: var(--lariv-selection-4-text); }
[part="search-submit"]:hover { filter: brightness(0.95); }
[part="body"] { position: relative; }
[part="resize-layer"] { position: absolute; overflow: hidden; pointer-events: none; z-index: 5; }
[part="resize-layer"][hidden] { display: none; }
[part="col-resizer"] { position: absolute; top: 0; width: 12px; transform: translateX(-50%); pointer-events: auto; cursor: col-resize; touch-action: none; display: flex; justify-content: center; outline: none; }
[part="col-resizer"][data-last] { transform: translateX(-100%); justify-content: flex-end; }
[part="col-resizer"]::after { content: ""; width: 1px; height: 100%; background: var(--lariv-color-4); opacity: 0; transition: opacity 0.12s ease, background 0.12s ease, width 0.12s ease; }
[part="body"]:hover [part="col-resizer"]::after { opacity: 0.45; }
[part="col-resizer"]:hover::after,
[part="col-resizer"]:focus-visible::after,
[part="col-resizer"][data-active]::after { opacity: 1; width: 2px; background: var(--lariv-selection-4); }
[part="col-resize-guide"] { position: absolute; top: 0; bottom: 0; width: 2px; transform: translateX(-50%); background: var(--lariv-selection-4); pointer-events: none; display: none; }
[part="col-resize-guide"][data-active] { display: block; }
:host([data-resizing]) { user-select: none; cursor: col-resize; }
[part="pagination"] { display: flex; align-items: center; justify-content: space-between; gap: 0.75rem; flex-wrap: nowrap; margin-top: 0.5rem; }
::slotted([slot="pagination"]) { flex: 1 1 auto; min-width: 0; }
[part="page-size"] { flex: 0 0 auto; width: 7rem; margin: 0; margin-left: auto; }
[part="page-size"]::part(label) { display: none; }
[part="context-menu"] { display: none; position: fixed; z-index: 60; margin: 0; min-width: 12rem; max-width: min(20rem, calc(100vw - 1rem)); max-height: min(24rem, calc(100dvh - 1rem)); overflow: auto; box-sizing: border-box; flex-direction: column; gap: 0.25rem; background: var(--lariv-color-0); border: 1px solid var(--lariv-color-2); border-radius: 0.5rem; padding: 0.375rem; color: var(--lariv-color-0-text); }
[part="context-menu"][open] { display: flex; }
::slotted([slot="context-menu-active"]) { display: flex; flex-direction: column; gap: 0.25rem; }
</style>
<div part="header">
  <div>
    <div part="title"></div>
    <div part="subtitle"></div>
  </div>
  <div part="actions">
    <lariv-input-select part="view" aria-label="View"></lariv-input-select>
    <details part="search-menu">
      <summary part="search-button" aria-label="Search"><lariv-icon name="search"></lariv-icon></summary>
      <div part="search-panel">
        <div part="search-row">
          <div part="search-input"><slot name="search"></slot></div>
          <button type="button" part="search-submit" aria-label="Search"><lariv-icon name="search"></lariv-icon></button>
        </div>
      </div>
    </details>
    <slot name="actions"></slot>
  </div>
</div>
<div part="body">
  <slot name="displays"></slot>
  <div part="resize-layer" hidden><div part="col-resize-guide"></div></div>
  <div part="pagination">
    <slot name="pagination"></slot>
    <lariv-input-select part="page-size" aria-label="Page size"></lariv-input-select>
  </div>
</div>
<dialog part="context-menu" role="menu"><slot name="context-menu-active"></slot></dialog>`;

    this.shadowRoot.querySelector('[part="title"]').textContent = this.getAttribute("title") || "";
    this.shadowRoot.querySelector('[part="subtitle"]').textContent = this.getAttribute("subtitle") || "";

    const viewSelect = this.shadowRoot.querySelector('[part="view"]');
    const views = (this.getAttribute("views") || "list,grid").split(",").map((s) => s.trim()).filter(Boolean);
    const key = tableStorageKey(this);
    const viewKey = key ? `lariv-table-view:${key}` : "";
    const savedView = viewKey ? readStorage(viewKey) : null;
    let current = (savedView && views.includes(savedView)) ? savedView : (this.getAttribute("view") || views[0] || "list");
    const labelFor = (name) => name ? name.charAt(0).toUpperCase() + name.slice(1) : name;
    const applyView = () => {
      if (viewSelect.value) current = viewSelect.value;
      this.setAttribute("view", current);
      for (const el of this.querySelectorAll("[slot=displays], [data-view]")) {
        const name = el.getAttribute("data-view") || el.getAttribute("name");
        if (name) el.toggleAttribute("hidden", name !== current);
      }
      this.#syncColumnResizeLayout();
    };
    const initChildren = () => {
      this.#restoreSelection();
      this.#buildGridView(views);
      applyView();
      this.#initColumnResizing();
    };
    this.addEventListener("lariv-selection-changed", (e) => {
      if (e.target?.localName !== "lariv-selection") return;
      if (e.detail?.restored) return;
      savePersistedSelection(this.#selectionStorageKey(), e.detail?.items || []);
    });
    this.addEventListener("lariv-columns-changed", async (e) => {
      const form = this.#formHost();
      if (form) {
        if (!form.shadowRoot?.querySelector("form")) {
          await customElements.whenDefined("lariv-form");
          await Promise.resolve();
        }
        form.shadowRoot?.querySelector("form")?.requestSubmit();
        return;
      }
      const url = new URL(this.getAttribute("action") || location.href, location.href);
      const val = e.detail?.value ?? this.querySelector("lariv-table-enabled-columns")?.value ?? "";
      if (val) url.searchParams.set("columns", val);
      else url.searchParams.delete("columns");
      this.#reload(url.toString());
    });
    for (const name of views) {
      const option = document.createElement("option");
      option.value = name;
      option.textContent = labelFor(name);
      viewSelect.append(option);
    }
    if (current) viewSelect.value = current;
    if (views.length < 2) viewSelect.hidden = true;
    if (this.querySelector("[slot=displays]") || document.readyState !== "loading") {
      initChildren();
    } else {
      document.addEventListener("DOMContentLoaded", initChildren, { once: true });
    }
    viewSelect.addEventListener("lariv-selection-changed", () => {
      applyView();
      if (views.length > 1 && current && viewKey) {
        writeStorage(viewKey, current);
      }
    });

    const pageSizeSelect = this.shadowRoot.querySelector('[part="page-size"]');
    const pageSizeKey = key ? `lariv-table-page-size:${key}` : "";
    const pageSizes = (this.getAttribute("page-sizes") || "12,25,50,100")
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    for (const sz of pageSizes) {
      const option = document.createElement("option");
      option.value = sz;
      option.textContent = `${sz} / page`;
      pageSizeSelect.append(option);
    }
    const syncFormInput = (name, val) => {
      const form = this.#formHost();
      if (!form) return null;
      let input = form.querySelector(`lariv-input-text[name="${name}"]`);
      if (!val) {
        input?.remove();
        return form;
      }
      if (!input) {
        input = document.createElement("lariv-input-text");
        input.setAttribute("slot", "inputs");
        input.setAttribute("name", name);
        input.setAttribute("hidden", "");
        input.setAttribute("value", val);
        form.append(input);
      }
      input.setAttribute("value", val);
      input.value = val;
      return form;
    };
    const syncFormPageSize = (val) => (val ? syncFormInput("page_size", val) : null);
    const pageKey = key ? `lariv-table-page:${key}` : "";
    const savePage = (val) => {
      if (!pageKey) return;
      const parsed = parsePage(val);
      if (!parsed || parsed === "1") removeStorage(pageKey);
      else writeStorage(pageKey, parsed);
    };
    const resetSavedPage = () => {
      if (pageKey) {
        removeStorage(pageKey);
        pendingPageRestore.add(pageKey);
      }
      syncFormInput("page", "");
    };
    const pageFromLink = (a) => {
      if (!a) return "";
      try {
        const href = a.getAttribute("href");
        if (href) {
          const fromUrl = parsePage(new URL(href, location.href).searchParams.get("page"));
          if (fromUrl) return fromUrl;
        }
      } catch {
        /* ignore invalid URL */
      }
      return parsePage(a.textContent);
    };
    const detectServerPage = () => {
      const current = this.querySelector("lariv-table-pagination [data-current]");
      const fromCurrent = pageFromLink(current);
      if (fromCurrent) return fromCurrent;
      const locP = parsePage(new URLSearchParams(location.search).get("page"));
      if (locP) return locP;
      const formP = parsePage(this.#formHost()?.querySelector('lariv-input-text[name="page"], input[name="page"]')?.value);
      if (formP) return formP;
      return "1";
    };
    const detectMaxPage = () => {
      const pag = this.querySelector("lariv-table-pagination");
      if (!pag) return 0;
      let max = 0;
      for (const a of pag.querySelectorAll("a[href]")) {
        const p = Number(pageFromLink(a));
        if (p > max) max = p;
      }
      return max;
    };
    const applyPage = async (newPage) => {
      if (!newPage) return;
      const form = syncFormInput("page", newPage === "1" ? "" : newPage);
      if (form) {
        if (!form.shadowRoot?.querySelector("form")) {
          await customElements.whenDefined("lariv-form");
          await Promise.resolve();
        }
        form.shadowRoot?.querySelector("form")?.requestSubmit();
        return;
      }
      const base = this.getAttribute("action") || this.querySelector("lariv-table-pagination a[href]")?.getAttribute("href") || location.href;
      const url = new URL(base, location.href);
      url.searchParams.set("page", newPage);
      this.#reload(url.toString());
    };
    const hasExplicitPageParam = new URLSearchParams(location.search).has("page");
    const serverPage = detectServerPage();
    const savedPage = pageKey ? parsePage(readStorage(pageKey)) : "";
    const pageRestoredJustNow = pageKey ? pendingPageRestore.delete(pageKey) : false;
    const canRestorePage = !pageRestoredJustNow && !hasExplicitPageParam && Boolean(savedPage) && savedPage !== "1" && savedPage !== serverPage;
    if (serverPage && serverPage !== "1") {
      syncFormInput("page", serverPage);
    }

    const defaultPageSize = pageSizes[0] || "12";
    const detectServerPageSize = () => {
      const attr = (this.getAttribute("page-size") || "").trim();
      if (attr && pageSizes.includes(attr)) return attr;
      const pagLink = this.querySelector("lariv-table-pagination a[href]");
      if (pagLink) {
        const ps = new URL(pagLink.getAttribute("href"), location.href).searchParams.get("page_size");
        if (ps && pageSizes.includes(ps)) return ps;
      }
      const locPS = new URLSearchParams(location.search).get("page_size");
      if (locPS && pageSizes.includes(locPS)) return locPS;
      const formPS = this.#formHost()?.querySelector('lariv-input-text[name="page_size"], input[name="page_size"]')?.value;
      if (formPS && pageSizes.includes(formPS)) return formPS;
      return defaultPageSize;
    };
    const applyPageSize = async (newSize, targetPage = "1") => {
      if (!newSize) return;
      const form = syncFormPageSize(newSize);
      if (form) {
        syncFormInput("page", targetPage && targetPage !== "1" ? targetPage : "");
        if (!form.shadowRoot?.querySelector("form")) {
          await customElements.whenDefined("lariv-form");
          await Promise.resolve();
        }
        form.shadowRoot?.querySelector("form")?.requestSubmit();
        return;
      }
      const base = this.getAttribute("action") || this.querySelector("lariv-table-pagination a[href]")?.getAttribute("href") || location.href;
      const url = new URL(base, location.href);
      url.searchParams.set("page_size", newSize);
      url.searchParams.set("page", targetPage || "1");
      this.#reload(url.toString());
    };
    const serverPageSize = detectServerPageSize();
    const savedPageSize = pageSizeKey ? readStorage(pageSizeKey) : null;
    const restoredJustNow = pageSizeKey ? pendingPageSizeRestore.delete(pageSizeKey) : false;
    const initialPageSize = (savedPageSize && pageSizes.includes(savedPageSize)) ? savedPageSize : serverPageSize;
    pageSizeSelect.value = initialPageSize;
    if (initialPageSize !== defaultPageSize) {
      syncFormPageSize(initialPageSize);
    }
    const willRestorePageSize = !restoredJustNow && savedPageSize && pageSizes.includes(savedPageSize) && savedPageSize !== serverPageSize;
    pageSizeSelect.addEventListener("lariv-selection-changed", async () => {
      const newSize = pageSizeSelect.value;
      if (!newSize) return;
      if (pageSizeKey) {
        if (newSize === defaultPageSize) {
          removeStorage(pageSizeKey);
        } else {
          writeStorage(pageSizeKey, newSize);
        }
        pendingPageSizeRestore.add(pageSizeKey);
      }
      resetSavedPage();
      await applyPageSize(newSize, "1");
    });

    const sortKey = key ? `lariv-table-sort:${key}` : "";
    const detectServerSort = () => {
      const attr = (this.getAttribute("sort") || "").trim();
      if (attr) return attr;
      const pagLink = this.querySelector("lariv-table-pagination a[href]");
      if (pagLink) {
        const s = (new URL(pagLink.getAttribute("href"), location.href).searchParams.get("sort") || "").trim();
        if (s) return s;
      }
      const locS = (new URLSearchParams(location.search).get("sort") || "").trim();
      if (locS) return locS;
      const formS = (this.#formHost()?.querySelector('lariv-input-text[name="sort"], input[name="sort"]')?.value || "").trim();
      if (formS) return formS;
      return "";
    };
    const applySort = async (newSort, targetPage = "1") => {
      if (!newSort) return;
      const form = syncFormInput("sort", newSort);
      if (form) {
        syncFormInput("page", targetPage && targetPage !== "1" ? targetPage : "");
        if (!form.shadowRoot?.querySelector("form")) {
          await customElements.whenDefined("lariv-form");
          await Promise.resolve();
        }
        form.shadowRoot?.querySelector("form")?.requestSubmit();
        return;
      }
      const base = this.getAttribute("action") || this.querySelector("lariv-table-pagination a[href]")?.getAttribute("href") || location.href;
      const url = new URL(base, location.href);
      url.searchParams.set("sort", newSort);
      url.searchParams.set("page", targetPage || "1");
      this.#reload(url.toString());
    };
    const serverSort = detectServerSort();
    const hasActiveSortHeader = Boolean(this.querySelector("a[data-lariv-sort][aria-sort]"));
    const savedSort = sortKey ? (readStorage(sortKey) || "").trim() : "";
    const sortRestoredJustNow = sortKey ? pendingSortRestore.delete(sortKey) : false;
    const willRestoreSort = !serverSort && !sortRestoredJustNow && Boolean(savedSort) && !hasActiveSortHeader;
    if (serverSort) {
      syncFormInput("sort", serverSort);
    } else if (willRestoreSort) {
      syncFormInput("sort", savedSort);
    }

    const restorePageTarget = canRestorePage ? savedPage : "1";
    if (willRestorePageSize) {
      if (pageSizeKey) pendingPageSizeRestore.add(pageSizeKey);
      if (willRestoreSort && sortKey) pendingSortRestore.add(sortKey);
      if (canRestorePage && pageKey) {
        syncFormInput("page", savedPage);
        pendingPageRestore.add(pageKey);
      }
      queueMicrotask(() => applyPageSize(savedPageSize, restorePageTarget));
    } else if (willRestoreSort) {
      if (sortKey) pendingSortRestore.add(sortKey);
      if (canRestorePage && pageKey) {
        syncFormInput("page", savedPage);
        pendingPageRestore.add(pageKey);
      }
      queueMicrotask(() => applySort(savedSort, restorePageTarget));
    } else if (canRestorePage) {
      const restorePage = () => {
        const maxPage = detectMaxPage();
        if (!maxPage) return;
        const target = Number(savedPage) > maxPage ? String(maxPage) : savedPage;
        if (target !== savedPage) savePage(target);
        const current = detectServerPage();
        if (target === current) return;
        syncFormInput("page", target === "1" ? "" : target);
        if (pageKey) pendingPageRestore.add(pageKey);
        applyPage(target);
      };
      if (this.querySelector("lariv-table-pagination") || document.readyState !== "loading") {
        queueMicrotask(restorePage);
      } else {
        document.addEventListener("DOMContentLoaded", restorePage, { once: true });
      }
    }

    const searchMenu = this.shadowRoot.querySelector('[part="search-menu"]');
    const searchButton = this.shadowRoot.querySelector('[part="search-button"]');
    // A table with no search field has nothing for the button to open.
    if (!this.querySelector('[slot="search"]')) searchMenu.hidden = true;
    const searchPanel = this.shadowRoot.querySelector('[part="search-panel"]');
    const searchSubmit = this.shadowRoot.querySelector('[part="search-submit"]');
    this.addEventListener("lariv-codemirror-singleline-submit", () => {
      resetSavedPage();
    });
    searchSubmit?.addEventListener("click", async (e) => {
      e.preventDefault();
      e.stopPropagation();
      resetSavedPage();
      const form = this.#formHost();
      if (form) {
        if (!form.shadowRoot?.querySelector("form")) {
          await customElements.whenDefined("lariv-form");
          await Promise.resolve();
        }
        form.shadowRoot?.querySelector("form")?.requestSubmit();
        return;
      }
      const cm = this.querySelector('lariv-codemirror-singleline[slot="search"]');
      if (cm) {
        cm.dispatchEvent(new CustomEvent("lariv-codemirror-singleline-submit", { bubbles: true, detail: cm.value }));
      }
    });
    searchMenu.addEventListener("toggle", () => {
      if (!searchMenu.open) return;
      const rect = searchButton.getBoundingClientRect();
      const width = searchPanel.offsetWidth;
      const left = Math.min(rect.right - width, window.innerWidth - width - 8);
      searchPanel.style.top = `${Math.round(rect.bottom + 8)}px`;
      searchPanel.style.left = `${Math.round(Math.max(8, left))}px`;
    });

    this.addEventListener("lariv-table-reload", (e) => {
      if (e.detail?.href) this.#reload(e.detail.href);
    });
    this.addEventListener("contextmenu", (e) => {
      this.#onContextMenu(e);
    });
    this.addEventListener("click", (e) => {
      const inContextMenu = e.target.closest('[slot="context-menu-active"]');
      if (inContextMenu && this.contains(inContextMenu)) {
        if (e.target.closest("a[href], button, lariv-button, lariv-button-link, lariv-button-modal, lariv-button-post, lariv-button-submit, lariv-button-delete, lariv-selection-action, [data-close-context-menu]")) {
          queueMicrotask(() => this.closeContextMenu());
        }
      }
      const multiRow = e.target.closest?.("lariv-table-row[multi]:not([header]):not([static]):not([for])[value]");
      if (multiRow && this.contains(multiRow)) {
        queueMicrotask(() => {
          const storageKey = this.#selectionStorageKey();
          const current = new Set(loadPersistedSelection(storageKey).map((item) => String(item?.Key ?? item?.key ?? item?.value ?? item)));
          const val = String(multiRow.getAttribute("value"));
          if (multiRow.hasAttribute("data-selected")) current.add(val);
          else current.delete(val);
          savePersistedSelection(storageKey, Array.from(current, (Key) => ({ Key, Value: Key })));
        });
      }
      const a = e.target.closest("a[href]");
      if (!a || !this.contains(a)) return;
      if (a.hasAttribute("data-lariv-sort") || a.hasAttribute("data-lariv-reload") || a.closest("lariv-table-pagination")) {
        e.preventDefault();
        const href = a.getAttribute("href");
        const hrefUrl = new URL(href, location.href);
        if (a.hasAttribute("data-lariv-sort") && sortKey) {
          const nextSort = (hrefUrl.searchParams.get("sort") || "").trim();
          if (nextSort) writeStorage(sortKey, nextSort);
          else removeStorage(sortKey);
          syncFormInput("sort", nextSort);
          if (hrefUrl.searchParams.has("page")) {
            const nextPage = parsePage(hrefUrl.searchParams.get("page"));
            savePage(nextPage);
            syncFormInput("page", nextPage === "1" ? "" : nextPage);
          }
        } else if (a.closest("lariv-table-pagination")) {
          const nextPage = pageFromLink(a);
          if (nextPage) {
            savePage(nextPage);
            syncFormInput("page", nextPage === "1" ? "" : nextPage);
          }
        }
        this.#reload(href);
      }
    });
  }

  openContextMenu(content, clientX, clientY, row = null) {
    const dialog = this.shadowRoot?.querySelector('[part="context-menu"]');
    if (!dialog) return;
    if (activeContextMenuTable && activeContextMenuTable !== this) {
      activeContextMenuTable.closeContextMenu();
    }
    this.#clearContextMenuContent();
    const host = document.createElement("div");
    host.setAttribute("slot", "context-menu-active");
    if (typeof content === "string") {
      const tpl = document.createElement("template");
      tpl.innerHTML = content;
      host.append(tpl.content);
    } else if (content instanceof Node) {
      host.append(content);
    } else if (content && typeof content[Symbol.iterator] === "function") {
      for (const node of content) {
        if (node instanceof Node) host.append(node);
      }
    }
    if (!host.hasChildNodes()) return;
    this.append(host);
    this.#contextMenuRow = row;
    this.#contextMenuRow?.setAttribute("data-context-active", "");
    activeContextMenuTable = this;
    dialog.style.left = `${Math.round(clientX)}px`;
    dialog.style.top = `${Math.round(clientY)}px`;
    if (!dialog.open) dialog.show();
    const rect = dialog.getBoundingClientRect();
    const margin = 8;
    let left = clientX;
    let top = clientY;
    if (left + rect.width > window.innerWidth - margin) {
      left = Math.max(margin, clientX - rect.width);
    }
    if (top + rect.height > window.innerHeight - margin) {
      top = Math.max(margin, clientY - rect.height);
    }
    left = Math.min(Math.max(margin, left), Math.max(margin, window.innerWidth - rect.width - margin));
    top = Math.min(Math.max(margin, top), Math.max(margin, window.innerHeight - rect.height - margin));
    dialog.style.left = `${Math.round(left)}px`;
    dialog.style.top = `${Math.round(top)}px`;
  }

  closeContextMenu() {
    this.#contextMenuSeq++;
    const dialog = this.shadowRoot?.querySelector('[part="context-menu"]');
    if (dialog?.open) dialog.close();
    this.#clearContextMenuContent();
    if (activeContextMenuTable === this) activeContextMenuTable = null;
  }

  #clearContextMenuContent() {
    this.querySelector(':scope > [slot="context-menu-active"]')?.remove();
    this.#contextMenuRow?.removeAttribute("data-context-active");
    this.#contextMenuRow = null;
  }

  async #onContextMenu(e) {
    const inActiveMenu = e.target.closest?.('[slot="context-menu-active"]');
    if (inActiveMenu && this.contains(inActiveMenu)) return;
    const row = e.target.closest?.("lariv-table-row");
    if (!row || !this.contains(row) || row.hasAttribute("header")) return;

    const inlineMenu = row.querySelector(':scope > [slot="context-menu"]');
    const menuHref = (row.getAttribute("context-menu-href") || "").trim();
    const { clientX, clientY } = e;

    const event = new CustomEvent("lariv-row-contextmenu", {
      bubbles: true,
      composed: true,
      cancelable: true,
      detail: {
        row,
        clientX,
        clientY,
        originalEvent: e,
        open: (content) => this.openContextMenu(content, clientX, clientY, row),
      },
    });
    const proceed = this.dispatchEvent(event);
    if (!proceed) {
      e.preventDefault();
      this.#lastContextMenuEvent = e;
      return;
    }
    if (!inlineMenu && !menuHref) return;

    e.preventDefault();
    this.#lastContextMenuEvent = e;
    const seq = ++this.#contextMenuSeq;

    if (inlineMenu) {
      const frag = document.createDocumentFragment();
      for (const child of inlineMenu.childNodes) {
        frag.append(child.cloneNode(true));
      }
      this.openContextMenu(frag, clientX, clientY, row);
      return;
    }

    const result = await fetchFragment(menuHref, { method: "GET" });
    if (!result || seq !== this.#contextMenuSeq || !this.isConnected) return;
    const modal = result.nodes.find((n) => n.nodeType === 1 && n.localName === "lariv-modal");
    if (modal) {
      this.closeContextMenu();
      for (const node of result.nodes) document.body.appendChild(node);
      return;
    }
    this.openContextMenu(result.nodes, clientX, clientY, row);
  }

  #selectionStorageKey() {
    return tableStorageKey(this);
  }

  #selectionHost() {
    const inside = this.querySelector("lariv-selection");
    if (inside) return inside;
    const forId = this.querySelector("lariv-table-row[multi][for]")?.getAttribute("for");
    return forId ? document.getElementById(forId) : null;
  }

  #restoreSelection() {
    const saved = loadPersistedSelection(this.#selectionStorageKey());
    if (!saved.length) return;
    const sel = this.#selectionHost();
    if (sel) {
      if (typeof sel.restore !== "function") {
        if (customElements.get("lariv-selection")) {
          customElements.upgrade(sel);
        } else {
          customElements.whenDefined("lariv-selection").then(() => {
            if (this.isConnected) this.#restoreSelection();
          });
          return;
        }
      }
      if (typeof sel.restore === "function" && (!sel.value || sel.value.length === 0)) {
        sel.restore(saved);
      }
      return;
    }
    const selectedKeys = new Set(saved.map((item) => String(item?.Key ?? item?.key ?? item?.value ?? item)));
    for (const row of this.querySelectorAll("lariv-table-row[multi]:not([header]):not([static]):not([for])[value]")) {
      if (selectedKeys.has(String(row.getAttribute("value")))) {
        row.setAttribute("data-selected", "");
      }
    }
  }

  // The lariv-form whose submit drives this table's paging, or null. A table with the `managed`
  // attribute sits inside someone else's form (a many-to-many input inside an edit form) and
  // must never submit it: its host handles lariv-table-navigate instead.
  #formHost() {
    return this.hasAttribute("managed") ? null : this.closest("lariv-form");
  }

  disconnectedCallback() {
    document.removeEventListener("click", this.#closeOverlaysOnOutsideClick);
    document.removeEventListener("contextmenu", this.#closeContextMenuOnOutsideContextMenu);
    document.removeEventListener("keydown", this.#closeOverlaysOnEscape);
    window.removeEventListener("resize", this.#closeContextMenuOnResize);
    this.#activeResizeCleanup?.();
    this.#detachResizeObservers();
    this.closeContextMenu();
  }

  #onResizeScroll = () => {
    this.#positionColumnResizers();
  };

  #columnWidthsStorageKey() {
    return tableStorageKey(this);
  }

  #listContent() {
    return this.querySelector('[slot="displays"]:not([data-view="Grid"]) lariv-table-list-content');
  }

  #listHeaderRow(listContent = this.#listContent()) {
    return listContent?.querySelector("lariv-table-row[header]") || null;
  }

  #listRows(listContent = this.#listContent()) {
    return listContent ? [...listContent.querySelectorAll("lariv-table-row")] : [];
  }

  #columnMeta(headerRow = this.#listHeaderRow()) {
    if (!headerRow) return [];
    const usedKeys = new Set();
    return rowCells(headerRow).map((cell, index) => {
      const { key, label } = columnKeyForCell(cell, index, usedKeys);
      return { cell, key, index, label };
    });
  }

  #initColumnResizing() {
    const listContent = this.#listContent();
    const headerRow = this.#listHeaderRow(listContent);
    const layer = this.shadowRoot?.querySelector('[part="resize-layer"]');
    if (!listContent || !headerRow || !layer) {
      if (layer) layer.hidden = true;
      return;
    }
    this.#resizeGuide = layer.querySelector('[part="col-resize-guide"]');
    this.#columnWidths = loadColumnWidths(this.#columnWidthsStorageKey());
    this.#applyColumnWidths(listContent, headerRow);

    const scrollEl = listContent.shadowRoot?.querySelector('[part="body"]');
    if (!scrollEl) {
      if (!this.#resizeInitPending) {
        this.#resizeInitPending = true;
        customElements.whenDefined("lariv-table-list-content").then(() => {
          queueMicrotask(() => {
            this.#resizeInitPending = false;
            if (this.isConnected) this.#initColumnResizing();
          });
        });
      }
      return;
    }
    this.#attachResizeObservers(listContent, scrollEl, headerRow);
    this.#syncColumnResizeLayout();
  }

  #attachResizeObservers(listContent, scrollEl, headerRow) {
    this.#detachResizeObservers();
    this.#resizeScrollEl = scrollEl;
    scrollEl.addEventListener("scroll", this.#onResizeScroll, { passive: true });
    if (typeof ResizeObserver !== "undefined") {
      this.#resizeObserver = new ResizeObserver(() => {
        this.#positionColumnResizers();
      });
      this.#resizeObserver.observe(listContent);
      this.#resizeObserver.observe(scrollEl);
      this.#resizeObserver.observe(headerRow);
    }
  }

  #detachResizeObservers() {
    if (this.#resizeScrollEl) {
      this.#resizeScrollEl.removeEventListener("scroll", this.#onResizeScroll);
      this.#resizeScrollEl = null;
    }
    if (this.#resizeObserver) {
      this.#resizeObserver.disconnect();
      this.#resizeObserver = null;
    }
  }

  #applyColumnWidths(listContent = this.#listContent(), headerRow = this.#listHeaderRow(listContent)) {
    if (!listContent || !headerRow) return;
    const cols = this.#columnMeta(headerRow);
    if (cols.length === 0) return;
    for (const row of this.#listRows(listContent)) {
      const cells = rowCells(row);
      for (const col of cols) {
        if (col.index >= cells.length) continue;
        setCellWidth(cells[col.index], this.#columnWidths[col.key]);
      }
    }
  }

  #syncColumnResizeLayout() {
    const layer = this.shadowRoot?.querySelector('[part="resize-layer"]');
    const listContent = this.#listContent();
    const headerRow = this.#listHeaderRow(listContent);
    if (!layer || !listContent || !headerRow || !this.#resizeScrollEl) {
      if (layer) layer.hidden = true;
      return;
    }
    const cols = this.#columnMeta(headerRow).filter((c) => !c.cell.hidden);
    for (const entry of this.#resizeHandles) entry.handle.remove();
    this.#resizeHandles = [];

    for (let i = 0; i < cols.length; i++) {
      const col = cols[i];
      const handle = document.createElement("div");
      handle.setAttribute("part", "col-resizer");
      handle.setAttribute("role", "separator");
      handle.setAttribute("aria-orientation", "vertical");
      handle.setAttribute("tabindex", "0");
      handle.setAttribute("aria-valuemin", String(MIN_COLUMN_WIDTH));
      handle.setAttribute("aria-label", col.label ? `Resize ${col.label} column` : `Resize column ${i + 1}`);
      if (i === cols.length - 1) handle.setAttribute("data-last", "");
      handle.addEventListener("pointerdown", (e) => this.#startColumnResize(e, col, handle));
      handle.addEventListener("dblclick", (e) => {
        e.preventDefault();
        e.stopPropagation();
        this.#resetColumnWidth(col);
      });
      handle.addEventListener("keydown", (e) => this.#resizeColumnByKeyboard(e, col, handle));
      layer.append(handle);
      this.#resizeHandles.push({ handle, col });
    }
    this.#positionColumnResizers();
  }

  #positionColumnResizers() {
    const bodyEl = this.shadowRoot?.querySelector('[part="body"]');
    const layer = this.shadowRoot?.querySelector('[part="resize-layer"]');
    const listContent = this.#listContent();
    const scrollEl = this.#resizeScrollEl;
    const headerRow = this.#listHeaderRow(listContent);
    if (!bodyEl || !layer || !listContent || !scrollEl || !headerRow || this.#resizeHandles.length === 0) {
      if (layer) layer.hidden = true;
      return;
    }
    const displayHost = listContent.closest('[slot="displays"]');
    if (displayHost?.hidden) {
      layer.hidden = true;
      return;
    }
    const bodyRect = bodyEl.getBoundingClientRect();
    const scrollRect = scrollEl.getBoundingClientRect();
    const headerRect = headerRow.getBoundingClientRect();
    const clipWidth = scrollEl.clientWidth;
    const clipHeight = scrollEl.clientHeight;
    if (clipWidth <= 0 || clipHeight <= 0 || headerRect.height <= 0) {
      layer.hidden = true;
      return;
    }
    const clipLeft = scrollRect.left + scrollEl.clientLeft;
    const clipTop = scrollRect.top + scrollEl.clientTop;
    layer.hidden = false;
    layer.style.left = `${clipLeft - bodyRect.left}px`;
    layer.style.top = `${clipTop - bodyRect.top}px`;
    layer.style.width = `${clipWidth}px`;
    layer.style.height = `${clipHeight}px`;

    const top = headerRect.top - clipTop;
    const height = headerRect.height;
    for (const { handle, col } of this.#resizeHandles) {
      const rect = col.cell.getBoundingClientRect();
      if (rect.width === 0 && rect.height === 0) {
        handle.hidden = true;
        continue;
      }
      handle.hidden = false;
      const x = rect.right - clipLeft;
      handle.style.left = `${x}px`;
      handle.style.top = `${top}px`;
      handle.style.height = `${height}px`;
      handle.setAttribute("aria-valuenow", String(Math.round(rect.width)));
    }
    if (this.#resizeGuide?.hasAttribute("data-active")) {
      const activeEntry = this.#resizeHandles.find((entry) => entry.handle.hasAttribute("data-active"));
      if (activeEntry) {
        const rect = activeEntry.col.cell.getBoundingClientRect();
        this.#resizeGuide.style.left = `${rect.right - clipLeft}px`;
      }
    }
  }

  #snapshotVisibleWidths() {
    const headerRow = this.#listHeaderRow();
    if (!headerRow) return;
    const cols = this.#columnMeta(headerRow).filter((c) => !c.cell.hidden);
    for (const col of cols) {
      const rect = col.cell.getBoundingClientRect();
      if (rect.width > 0) {
        this.#columnWidths[col.key] = Math.max(MIN_COLUMN_WIDTH, Math.round(rect.width));
      }
    }
  }

  #startColumnResize(e, col, handle) {
    if (e.button !== 0 && e.pointerType === "mouse") return;
    const scrollEl = this.#resizeScrollEl;
    if (!scrollEl) return;
    e.preventDefault();
    e.stopPropagation();

    this.#activeResizeCleanup?.();

    const startX = e.clientX;
    const startScrollLeft = scrollEl.scrollLeft;
    const startWidth = col.cell.getBoundingClientRect().width;
    let moved = false;

    handle.setPointerCapture(e.pointerId);
    handle.setAttribute("data-active", "");
    this.#resizeGuide?.setAttribute("data-active", "");
    this.setAttribute("data-resizing", "");
    this.#positionColumnResizers();

    const onMove = (ev) => {
      const dx = ev.clientX - startX + (scrollEl.scrollLeft - startScrollLeft);
      if (!moved && Math.abs(dx) < 1) return;
      if (!moved) {
        moved = true;
        this.#snapshotVisibleWidths();
      }
      const nextWidth = Math.max(MIN_COLUMN_WIDTH, Math.round(startWidth + dx));
      this.#columnWidths[col.key] = nextWidth;
      this.#applyColumnWidths();
      this.#positionColumnResizers();
    };

    const cleanup = (ev) => {
      handle.removeEventListener("pointermove", onMove);
      handle.removeEventListener("pointerup", onUp);
      handle.removeEventListener("pointercancel", onUp);
      if (ev) {
        try {
          if (handle.hasPointerCapture(ev.pointerId)) {
            handle.releasePointerCapture(ev.pointerId);
          }
        } catch {
          /* ignore release errors */
        }
      }
      handle.removeAttribute("data-active");
      this.#resizeGuide?.removeAttribute("data-active");
      this.removeAttribute("data-resizing");
      if (this.#activeResizeCleanup === cleanup) {
        this.#activeResizeCleanup = null;
      }
    };

    const onUp = (ev) => {
      cleanup(ev);
      if (moved) {
        saveColumnWidths(this.#columnWidthsStorageKey(), this.#columnWidths);
      }
      this.#positionColumnResizers();
    };

    this.#activeResizeCleanup = cleanup;
    handle.addEventListener("pointermove", onMove);
    handle.addEventListener("pointerup", onUp);
    handle.addEventListener("pointercancel", onUp);
  }

  #resizeColumnByKeyboard(e, col, handle) {
    if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
    e.preventDefault();
    e.stopPropagation();
    this.#snapshotVisibleWidths();
    const step = e.shiftKey ? KEYBOARD_RESIZE_STEP * 3 : KEYBOARD_RESIZE_STEP;
    const currentWidth = this.#columnWidths[col.key] ?? col.cell.getBoundingClientRect().width;
    const delta = e.key === "ArrowRight" ? step : -step;
    this.#columnWidths[col.key] = Math.max(MIN_COLUMN_WIDTH, Math.round(currentWidth + delta));
    this.#applyColumnWidths();
    saveColumnWidths(this.#columnWidthsStorageKey(), this.#columnWidths);
    this.#positionColumnResizers();
    handle.focus();
  }

  #resetColumnWidth(col) {
    if (!(col.key in this.#columnWidths)) return;
    delete this.#columnWidths[col.key];
    this.#applyColumnWidths();
    saveColumnWidths(this.#columnWidthsStorageKey(), this.#columnWidths);
    this.#positionColumnResizers();
  }

  #closeOverlaysOnOutsideClick = (e) => {
    const searchMenu = this.shadowRoot?.querySelector('[part="search-menu"]');
    if (searchMenu?.open && !e.composedPath().includes(searchMenu)) searchMenu.removeAttribute("open");
    const contextMenu = this.shadowRoot?.querySelector('[part="context-menu"]');
    if (contextMenu?.open && !e.composedPath().includes(contextMenu)) this.closeContextMenu();
  };

  #closeContextMenuOnOutsideContextMenu = (e) => {
    if (e === this.#lastContextMenuEvent) return;
    const contextMenu = this.shadowRoot?.querySelector('[part="context-menu"]');
    if (contextMenu?.open && !e.composedPath().includes(contextMenu)) this.closeContextMenu();
  };

  #closeContextMenuOnResize = () => {
    const contextMenu = this.shadowRoot?.querySelector('[part="context-menu"]');
    if (contextMenu?.open) this.closeContextMenu();
  };

  #closeOverlaysOnEscape = (e) => {
    if (e.key !== "Escape") return;
    const contextMenu = this.shadowRoot?.querySelector('[part="context-menu"]');
    if (contextMenu?.open) {
      e.preventDefault();
      e.stopPropagation();
      this.closeContextMenu();
      return;
    }
    const menu = this.shadowRoot?.querySelector('[part="search-menu"]');
    if (!menu?.open) return;
    menu.removeAttribute("open");
    this.shadowRoot.querySelector('[part="search-button"]').focus();
  };

  /**
   * Builds the Grid view as cards, one per row that links somewhere, so every table gets a card view
   * from the rows it already renders. Each card links to the row's href and shows every enabled column,
   * labelled with its header. The first enabled column is the card's title. Hidden cells are disabled columns.
   */
  #buildGridView(views) {
    this.querySelector(':scope > [data-view="Grid"]')?.remove();
    if (!views.includes("Grid")) return;
    const headerRow = this.querySelector("lariv-table-row[header]");
    const labels = headerRow ? [...headerRow.children].map((cell) => cell.textContent.trim()) : [];
    const content = document.createElement("lariv-table-grid-content");
    const rows = this.querySelectorAll('[slot="displays"]:not([data-view="Grid"]) lariv-table-row:not([header])');
    for (const row of rows) {
      const link = [...row.querySelectorAll("a[href]:not([data-lariv-sort])")].find((a) => !a.closest('[slot="context-menu"]'));
      const href = row.getAttribute("href") || link?.getAttribute("href");
      const forId = row.getAttribute("for");
      if (!href && !forId) continue;
      // A card is a row, so it gets the row's click, double-click and selection behaviour.
      const card = document.createElement("lariv-table-row");
      card.setAttribute("card", "");
      for (const attr of row.attributes) {
        if (attr.name !== "header" && attr.name !== "slot") card.setAttribute(attr.name, attr.value);
      }
      if (href) card.setAttribute("href", href);
      // The first enabled column is the title. It links to the detail page, like the name link in a list row.
      let titled = false;
      let cellIndex = 0;
      for (const cell of row.children) {
        if (cell.getAttribute("slot") === "context-menu") continue;
        const index = cellIndex++;
        if (cell.hidden) continue;
        const value = cell.textContent.trim();
        if (titled && cell.localName === "lariv-field-checkbox" && !value) {
          const field = document.createElement("div");
          field.style.cssText = "min-width: 0;";
          const name = document.createElement("span");
          name.style.cssText = "display: block; font-size: 0.75rem; opacity: 0.6;";
          name.textContent = labels[index] || "";
          field.append(name, cell.cloneNode(true));
          card.append(field);
        } else {
          card.append(titled ? gridField(labels[index] || "", value) : gridTitle(value, href, link));
        }
        titled = true;
      }
      const inlineMenu = row.querySelector(':scope > [slot="context-menu"]');
      if (inlineMenu) card.append(inlineMenu.cloneNode(true));
      content.append(card);
    }
    const display = document.createElement("div");
    display.setAttribute("slot", "displays");
    display.dataset.view = "Grid";
    display.append(content);
    this.append(display);
  }

  async #reload(href) {
    if (!href) return;
    // A host that owns the table's data (for example lariv-input-many-to-many, which sends its selected
    // ids with every request) cancels this event and fetches the next page itself.
    const navigate = new CustomEvent("lariv-table-navigate", {
      bubbles: true,
      composed: true,
      cancelable: true,
      detail: { href },
    });
    if (!this.dispatchEvent(navigate)) return;
    const url = new URL(href, location.href);
    const cols = this.querySelector("lariv-table-enabled-columns")?.value || (tableDefaultColumns(this)?.join(",") ?? "");
    if (cols && !url.searchParams.has("columns")) {
      url.searchParams.set("columns", cols);
    }
    const pageSize = this.shadowRoot.querySelector('[part="page-size"]')?.value;
    if (pageSize && !url.searchParams.has("page_size")) {
      url.searchParams.set("page_size", pageSize);
    }
    const key = tableStorageKey(this);
    if (key) {
      const savedSort = (readStorage(`lariv-table-sort:${key}`) || "").trim();
      if (savedSort && !url.searchParams.has("sort")) {
        url.searchParams.set("sort", savedSort);
      }
      const savedPage = parsePage(readStorage(`lariv-table-page:${key}`));
      if (savedPage && savedPage !== "1" && !url.searchParams.has("page")) {
        url.searchParams.set("page", savedPage);
      }
      pendingPageSizeRestore.add(`lariv-table-page-size:${key}`);
      pendingSortRestore.add(`lariv-table-sort:${key}`);
      pendingPageRestore.add(`lariv-table-page:${key}`);
    }
    href = url.toString();
    const result = await fetchFragment(href, { method: "GET" });
    if (!result) return;
    const next = tableFromFragment(result.nodes);
    if (!next) return;
    const slot = this.getAttribute("slot");
    if (slot) next.setAttribute("slot", slot);
    this.replaceWith(next);
  }
}

// The grid card's title: a link to the detail page (or a plain span for picker rows without an href).
function gridTitle(value, href, sourceLink) {
  const title = document.createElement(href ? "a" : "span");
  if (href) {
    title.setAttribute("href", href);
    if (sourceLink?.hasAttribute("data-lariv-reload")) title.setAttribute("data-lariv-reload", "");
  }
  title.style.cssText = "display: block; font-weight: 600; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;";
  title.textContent = value;
  return title;
}

// One other column of a grid card: its header above its value.
function gridField(label, value) {
  const field = document.createElement("div");
  field.style.cssText = "min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;";
  const name = document.createElement("span");
  name.style.cssText = "display: block; font-size: 0.75rem; opacity: 0.6;";
  name.textContent = label;
  const text = document.createElement("span");
  text.style.cssText = "display: block; font-size: 0.875rem; font-weight: 400;";
  text.textContent = value;
  field.append(name, text);
  return field;
}

export function tableFromFragment(nodes) {
  for (const node of nodes) {
    if (node.nodeType !== 1) continue;
    if (node.localName === "lariv-table") return node;
    const nested = node.querySelector("lariv-table");
    if (nested) return nested;
  }
  return null;
}

if (!customElements.get("lariv-table")) customElements.define("lariv-table", LarivTable);

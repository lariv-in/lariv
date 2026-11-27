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

function readStorage(key) {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function writeStorage(key, value) {
  try {
    localStorage.setItem(key, value);
  } catch {
    /* ignore storage failures */
  }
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


class LarivTable extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    document.addEventListener("click", this.#closeSearchOnOutsideClick);
    document.addEventListener("keydown", this.#closeSearchOnEscape);
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; width: 100%; color: var(--lariv-base-content, #1f2937); font: inherit; font-family: Satoshi, sans-serif; }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }
[part="header"] { display: flex; justify-content: space-between; align-items: center; margin: 0.5rem 0; }
[part="title"] { font-size: 1.25rem; font-weight: 600; }
[part="title"]:empty, [part="subtitle"]:empty { display: none; }
[part="subtitle"] { font-size: 0.875rem; color: color-mix(in srgb, var(--lariv-base-content, #1f2937) 60%, transparent); }
:host-context([data-theme="dark"]) [part="subtitle"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent); }
[part="actions"] { display: flex; gap: 0.5rem; align-items: center; }
[part="view"] { flex: none; width: 8rem; margin: 0; }
[part="view"]::part(label) { display: none; }
[part="search-menu"] { display: inline-block; flex: none; }
[part="search-button"] { display: inline-flex; align-items: center; justify-content: center; width: 2rem; height: 2rem; padding: 0; list-style: none; cursor: pointer; border-radius: 0.25rem; border: 1px solid var(--lariv-base-300, #eeeeee); background: var(--lariv-base-100, #fff); color: var(--lariv-base-content, #18181b); }
:host-context([data-theme="dark"]) [part="search-button"] { border-color: var(--lariv-base-300, #15191e); background: var(--lariv-base-100, #1d232a); color: var(--lariv-base-content, #a6adbb); }
[part="search-button"]::-webkit-details-marker { display: none; }
[part="search-button"]::marker { content: ""; }
[part="search-button"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #18181b) 8%, transparent); }
[part="search-panel"] { display: none; position: fixed; z-index: 50; width: min(24rem, calc(100vw - 2rem)); box-sizing: border-box; background: var(--lariv-base-100, #fff); border: 1px solid var(--lariv-base-300, #eeeeee); border-radius: 0.5rem; padding: 0.75rem; box-shadow: 0 20px 25px -5px rgb(0 0 0 / 0.1), 0 8px 10px -6px rgb(0 0 0 / 0.1); }
[part="search-menu"][open] [part="search-panel"] { display: block; }
:host-context([data-theme="dark"]) [part="search-panel"] { background: var(--lariv-base-100, #1d232a); border-color: var(--lariv-base-300, #15191e); }
[part="body"] { position: relative; }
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
      <div part="search-panel"><slot name="search"></slot></div>
    </details>
    <slot name="actions"></slot>
  </div>
</div>
<div part="body">
  <slot name="displays"></slot>
  <slot name="pagination"></slot>
</div>`;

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
    };
    const initChildren = () => {
      this.#buildGridView(views);
      applyView();
    };
    this.addEventListener("lariv-columns-changed", async (e) => {
      const form = this.closest("lariv-form");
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

    const searchMenu = this.shadowRoot.querySelector('[part="search-menu"]');
    const searchButton = this.shadowRoot.querySelector('[part="search-button"]');
    const searchPanel = this.shadowRoot.querySelector('[part="search-panel"]');
    searchMenu.addEventListener("toggle", () => {
      if (!searchMenu.open) return;
      const rect = searchButton.getBoundingClientRect();
      const width = searchPanel.offsetWidth;
      const left = Math.min(rect.right - width, window.innerWidth - width - 8);
      searchPanel.style.top = `${Math.round(rect.bottom + 8)}px`;
      searchPanel.style.left = `${Math.round(Math.max(8, left))}px`;
    });

    this.addEventListener("click", (e) => {
      const a = e.target.closest("a[href]");
      if (!a || !this.contains(a)) return;
      if (a.hasAttribute("data-lariv-sort") || a.closest("lariv-table-pagination")) {
        e.preventDefault();
        this.#reload(a.getAttribute("href"));
      }
    });
  }

  disconnectedCallback() {
    document.removeEventListener("click", this.#closeSearchOnOutsideClick);
    document.removeEventListener("keydown", this.#closeSearchOnEscape);
  }

  #closeSearchOnOutsideClick = (e) => {
    const menu = this.shadowRoot?.querySelector('[part="search-menu"]');
    if (menu?.open && !e.composedPath().includes(menu)) menu.removeAttribute("open");
  };

  #closeSearchOnEscape = (e) => {
    if (e.key !== "Escape") return;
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
      const link = row.querySelector("a[href]:not([data-lariv-sort])");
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
      [...row.children].forEach((cell, index) => {
        if (cell.hidden) return;
        const value = cell.textContent.trim();
        card.append(titled ? gridField(labels[index] || "", value) : gridTitle(value, href, link));
        titled = true;
      });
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
    const cols = this.querySelector("lariv-table-enabled-columns")?.value;
    if (cols) {
      const url = new URL(href, location.href);
      if (!url.searchParams.has("columns")) {
        url.searchParams.set("columns", cols);
        href = url.toString();
      }
    }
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

function tableFromFragment(nodes) {
  for (const node of nodes) {
    if (node.nodeType !== 1) continue;
    if (node.localName === "lariv-table") return node;
    const nested = node.querySelector("lariv-table");
    if (nested) return nested;
  }
  return null;
}

if (!customElements.get("lariv-table")) customElements.define("lariv-table", LarivTable);

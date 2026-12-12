import "./lariv-modal.js";
import "./lariv-table-enabled-columns.js";
import { fetchFragment } from "./lariv-runtime.js";
import { tableFromFragment } from "./lariv-table.js";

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

// The default page size of the selected-lines table, as the server's first page-size choice.
const DEFAULT_PAGE_SIZE = 12;

/**
 * A many-to-many input: the keys of the records picked from a picker modal.
 *
 * Attributes:
 *   name, label, placeholder  as for any input.
 *   items       JSON [{Key, Value, Color?}] of the initial selection. `value` (comma separated keys)
 *               with an optional `displays` (comma separated names) is read when `items` is absent.
 *   href        the picker modal. Its rows send lariv-toggle / lariv-select back to this element.
 *   create-href optional. When set, shows a "+ Create" button that opens the create modal with
 *               `for` set to this element's id so created items are selected automatically.
 *   table-href  optional. The selected-lines endpoint. When set, the selection is shown as a table of
 *               the selected records, one row per record, with a header, sortable columns, paging and a
 *               remove button on every row. Without it the selection is shown as removable chips.
 *   page-size   optional. The table's initial page size.
 *
 * With table-href the input holds only the keys. After each change, and for each sort, page or
 * page-size change, it QUERYs table-href with `ids` (the keys), `for` (its id), `sort`, `page` and `page_size`.
 * The endpoint answers with a <lariv-table managed> holding that page, which is shown in the
 * "table" slot. The form value is always the full list of keys, whichever page is showing.
 */
class LarivInputManyToMany extends HTMLElement {
  static formAssociated = true;

  constructor() {
    super();
    this.internals_ = this.attachInternals();
    this.attachShadow({ mode: "open" });
    this.#items = [];
  }

  #items;
  // Table mode state, sent with every request to table-href.
  #sort = "";
  #columns = "";
  #page = 1;
  #pageSize = "";
  // Counts requests, so a slow response cannot replace the result of a newer one.
  #seq = 0;

  get #tableHref() {
    return this.getAttribute("table-href") || "";
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.#items = this.#readItems();
    if (this.#tableHref) {
      this.#pageSize = this.getAttribute("page-size") || "";
      this.#connectTable();
    } else {
      this.#connectChips();
    }

    this.addEventListener("lariv-toggle", (e) => {
      const { value, display } = e.detail || {};
      this.#toggle(value, display, e.detail?.color, e.detail);
    });
    this.addEventListener("lariv-select", (e) => {
      const { value, display } = e.detail || {};
      if (value == null || value === "") return;
      const idx = this.#items.findIndex((i) => String(i.Key ?? i.value) === String(value));
      if (idx >= 0) return;
      this.#items.push(this.#item(value, display, e.detail?.color, e.detail));
      this.#commitSelection();
    });
  }

  // items is the current selection, including any percentage and tax type the picker sent.
  get items() {
    return this.#items;
  }

  set items(next) {
    this.#items = Array.isArray(next)
      ? next.map((i) => this.#item(i.Key ?? i.value, i.Value ?? i.display, i.Color ?? i.color, i))
      : [];
    this.#page = 1;
    this.#commitSelection();
  }

  #readItems() {
    try {
      const parsed = JSON.parse(this.getAttribute("items") || "[]");
      if (Array.isArray(parsed) && parsed.length) return parsed;
    } catch {
      /* fall through to value */
    }
    const keys = (this.getAttribute("value") || "").split(",").map((s) => s.trim()).filter(Boolean);
    const names = (this.getAttribute("displays") || "").split(",").map((s) => s.trim());
    return keys.map((key, i) => this.#item(key, names[i] || key));
  }

  #connectChips() {
    this.shadowRoot.innerHTML = `<style>
:host { display: block; position: relative; color: var(--lariv-base-content, #1f2937); font: inherit; font-family: Satoshi, sans-serif; }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }
[part="field"] { display: flex; flex-direction: column; align-items: flex-start; gap: 0.25rem; font-size: 0.875rem; font-weight: 700; color: color-mix(in srgb, var(--lariv-base-content, #1f2937) 70%, transparent); }
:host-context([data-theme="dark"]) [part="field"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 70%, transparent); }
[part="display"] { width: 100%; cursor: pointer; flex-wrap: wrap; gap: 0.375rem; box-sizing: border-box; min-height: 2.5rem; padding: 0.375rem 0.75rem; display: flex; align-items: center; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #1f2937) 20%, transparent); border-radius: 0.25rem; background: var(--lariv-base-100, #fff); color: var(--lariv-base-content, #1f2937); height: auto; }
:host-context([data-theme="dark"]) [part="display"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); background: var(--lariv-base-100, #1d232a); color: var(--lariv-base-content, #a6adbb); }
[part="chip"] { display: flex; align-items: center; gap: 0.25rem; max-width: 100%; padding: 0.125rem 0.5rem; background: var(--lariv-base-200, #f2f2f2); color: var(--lariv-base-content, #1f2937); border-radius: 0.375rem; }
:host-context([data-theme="dark"]) [part="chip"] { background: var(--lariv-base-200, #191e24); color: var(--lariv-base-content, #a6adbb); }
[part="add"], [part="remove"], [part="clear"] { display: inline-flex; align-items: center; justify-content: center; height: 2rem; padding-inline: 0.75rem; border-radius: 0.5rem; border: 1px solid transparent; background: transparent; color: var(--lariv-base-content, #1f2937); font: inherit; font-weight: 600; font-size: 0.875rem; cursor: pointer; }
:host-context([data-theme="dark"]) [part="add"], :host-context([data-theme="dark"]) [part="remove"], :host-context([data-theme="dark"]) [part="clear"] { color: var(--lariv-base-content, #a6adbb); }
[part="add"]:hover, [part="remove"]:hover, [part="clear"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #1f2937) 10%, transparent); }
:host-context([data-theme="dark"]) [part="add"]:hover, :host-context([data-theme="dark"]) [part="remove"]:hover, :host-context([data-theme="dark"]) [part="clear"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 10%, transparent); }
[part="clear"] { width: 2rem; padding: 0; }
[part="chip"] [part="remove"] { width: 1.5rem; height: 1.5rem; padding: 0; }
[part="placeholder"] { opacity: 0.5; }
[part="label-row"] { display: flex; align-items: center; justify-content: space-between; gap: 0.5rem; width: 100%; }
[part="create"] { display: inline-flex; align-items: center; justify-content: center; height: 1.375rem; padding-inline: 0.45rem; border-radius: 0.25rem; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #1f2937) 20%, transparent); background: transparent; color: var(--lariv-base-content, #1f2937); font: inherit; font-weight: 600; font-size: 0.75rem; cursor: pointer; line-height: 1; }
:host-context([data-theme="dark"]) [part="create"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); color: var(--lariv-base-content, #a6adbb); }
[part="create"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #1f2937) 10%, transparent); }
:host-context([data-theme="dark"]) [part="create"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 10%, transparent); }
[part="create"][hidden] { display: none; }
</style>
<div part="field">
  <div part="label-row">
    <label part="label"></label>
    <button part="create" type="button" hidden>+ Create</button>
  </div>
  <div part="display"></div>
</div>`;

    this.shadowRoot.querySelector('[part="label"]').textContent = this.getAttribute("label") || "";
    const createBtn = this.shadowRoot.querySelector('[part="create"]');
    createBtn.hidden = !this.getAttribute("create-href");
    createBtn.addEventListener("click", (e) => {
      e.stopPropagation();
      this.#openCreate();
    });
    this.#render();

    this.shadowRoot.querySelector('[part="display"]').addEventListener("click", (e) => {
      if (e.target.closest('[part="remove"]')) return;
      this.#openPicker();
    });
  }

  #connectTable() {
    this.shadowRoot.innerHTML = `<style>
:host { display: block; position: relative; color: var(--lariv-base-content, #1f2937); font: inherit; font-family: Satoshi, sans-serif; }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }
[part="label"] { font-size: 0.875rem; font-weight: 700; color: color-mix(in srgb, var(--lariv-base-content, #1f2937) 70%, transparent); }
:host-context([data-theme="dark"]) [part="label"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 70%, transparent); }
[part="label"]:empty { display: none; }
[part="toolbar"] { display: flex; align-items: center; justify-content: space-between; gap: 0.5rem; margin-block: 0.25rem; }
[part="actions"] { display: flex; align-items: center; gap: 0.25rem; margin-left: auto; }
[part="add"], [part="create"], [part="clear"] { display: inline-flex; align-items: center; justify-content: center; height: 2rem; padding-inline: 0.75rem; border-radius: 0.5rem; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #1f2937) 20%, transparent); background: transparent; color: var(--lariv-base-content, #1f2937); font: inherit; font-weight: 600; font-size: 0.875rem; cursor: pointer; }
:host-context([data-theme="dark"]) [part="add"], :host-context([data-theme="dark"]) [part="create"], :host-context([data-theme="dark"]) [part="clear"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); color: var(--lariv-base-content, #a6adbb); }
[part="add"]:hover, [part="create"]:hover, [part="clear"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #1f2937) 10%, transparent); }
:host-context([data-theme="dark"]) [part="add"]:hover, :host-context([data-theme="dark"]) [part="create"]:hover, :host-context([data-theme="dark"]) [part="clear"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 10%, transparent); }
[part="clear"] { border-color: transparent; }
[part="clear"][hidden], [part="create"][hidden] { display: none; }
[part="empty"] { box-sizing: border-box; min-height: 3rem; padding: 0.75rem; display: flex; align-items: center; border: 1px dashed color-mix(in srgb, var(--lariv-base-content, #1f2937) 20%, transparent); border-radius: 0.5rem; opacity: 0.6; cursor: pointer; }
:host-context([data-theme="dark"]) [part="empty"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); }
[part="empty"][hidden], [part="status"][hidden] { display: none; }
[part="status"] { margin-top: 0.25rem; font-size: 0.8125rem; color: var(--lariv-error, #dc2626); }
</style>
<div part="toolbar">
  <span part="label"></span>
  <div part="actions">
    <button part="clear" type="button" aria-label="Remove all" hidden>Clear</button>
    <button part="create" type="button" hidden>+ Create</button>
    <button part="add" type="button">+ Add</button>
  </div>
</div>
<div part="empty"></div>
<slot name="table"></slot>
<div part="status" role="status" hidden></div>`;

    const root = this.shadowRoot;
    root.querySelector('[part="label"]').textContent = this.getAttribute("label") || "";
    root.querySelector('[part="empty"]').textContent = this.getAttribute("placeholder") || "Nothing selected.";
    const createBtn = root.querySelector('[part="create"]');
    createBtn.hidden = !this.getAttribute("create-href");
    createBtn.addEventListener("click", () => this.#openCreate());
    root.querySelector('[part="add"]').addEventListener("click", () => this.#openPicker());
    root.querySelector('[part="empty"]').addEventListener("click", () => this.#openPicker());
    root.querySelector('[part="clear"]').addEventListener("click", () => {
      this.#items = [];
      this.#page = 1;
      this.#commitSelection();
    });

    // The table asks to navigate (sort, page, page size). The keys live here, so this element fetches the page.
    this.addEventListener("lariv-table-navigate", (e) => {
      if (e.target?.closest?.("lariv-input-many-to-many") !== this) return;
      e.preventDefault();
      e.stopPropagation();
      this.#navigate(e.detail?.href);
    });
    this.addEventListener("click", (e) => {
      const button = e.target.closest?.("[data-m2m-remove]");
      if (!button || !this.contains(button)) return;
      e.stopPropagation();
      this.#remove(button.value);
    });

    this.#render();
  }

  #navigate(href) {
    if (!href) return;
    const params = new URL(href, location.href).searchParams;
    if (params.has("sort")) this.#sort = params.get("sort") || "";
    if (params.has("columns")) this.#columns = params.get("columns") || "";
    else if (!params.has("sort") && !params.has("page_size") && !params.has("page")) this.#columns = "";
    if (params.has("page_size")) this.#pageSize = params.get("page_size") || "";
    this.#page = Math.max(Number.parseInt(params.get("page") || "1", 10) || 1, 1);
    this.#refresh();
  }

  #remove(key) {
    this.#items = this.#items.filter((i) => String(i.Key ?? i.value) !== String(key));
    // Removing the last row of a page leaves that page empty, so show the one before it.
    const size = Number.parseInt(this.#pageSize, 10) || DEFAULT_PAGE_SIZE;
    this.#page = Math.min(this.#page, Math.max(Math.ceil(this.#items.length / size), 1));
    this.#commitSelection();
  }

  #item(value, display, color, meta) {
    const item = { Key: value, Value: display ?? value };
    if (color) item.Color = color;
    const percentage = meta?.percentage;
    if (percentage != null && String(percentage).trim() !== "") item.Percentage = String(percentage).trim();
    if (meta?.tax_type) item.TaxType = String(meta.tax_type);
    return item;
  }

  #toggle(value, display, color, meta) {
    const idx = this.#items.findIndex((i) => String(i.Key ?? i.value) === String(value));
    if (idx >= 0) this.#items.splice(idx, 1);
    else this.#items.push(this.#item(value, display, color, meta));
    this.#commitSelection();
  }

  #commitSelection() {
    this.#render();
    this.dispatchEvent(new CustomEvent("lariv-selection-changed", {
      bubbles: true,
      detail: { name: this.getAttribute("name"), items: this.#items },
    }));
  }

  get value() {
    return this.#items.map((i) => i.Key ?? i.value);
  }

  #render() {
    const fd = new FormData();
    const name = this.getAttribute("name") || "ids";
    for (const item of this.#items) fd.append(name, item.Key ?? item.value);
    this.internals_.setFormValue(fd);

    if (this.#tableHref) {
      this.#renderTable();
      return;
    }

    const display = this.shadowRoot.querySelector('[part="display"]');
    display.innerHTML = "";
    if (!this.#items.length) {
      const ph = document.createElement("span");
      ph.setAttribute("part", "placeholder");
      ph.textContent = this.getAttribute("placeholder") || "";
      display.appendChild(ph);
    } else {
      for (const item of this.#items) {
        const chip = document.createElement("div");
        chip.setAttribute("part", "chip");
        const label = document.createElement("span");
        label.textContent = item.Value ?? item.display ?? item.Key ?? "";
        if (item.Color && /^#[0-9a-fA-F]{6}$/.test(item.Color)) {
          const swatch = document.createElement("span");
          swatch.setAttribute("part", "swatch");
          swatch.style.cssText = "width:0.75rem;height:0.75rem;border-radius:9999px;flex:none;background:" + item.Color;
          chip.append(swatch);
        }
        chip.append(label);
        const remove = document.createElement("button");
        remove.setAttribute("part", "remove");
        remove.type = "button";
        remove.setAttribute("aria-label", "Remove");
        remove.textContent = "×";
        chip.append(remove);
        chip.querySelector('[part="remove"]').addEventListener("click", (e) => {
          e.stopPropagation();
          this.#items = this.#items.filter((i) => i !== item);
          this.#commitSelection();
        });
        display.appendChild(chip);
      }
    }
  }

  // Table mode: the toolbar and the empty state follow the selection, and the table is fetched for it.
  #renderTable() {
    const empty = !this.#items.length;
    this.shadowRoot.querySelector('[part="clear"]').hidden = empty;
    this.shadowRoot.querySelector('[part="empty"]').hidden = !empty;
    this.#refresh();
  }

  async #refresh() {
    const seq = ++this.#seq;
    const table = () => this.querySelector(":scope > lariv-table[slot='table']");
    const status = this.shadowRoot.querySelector('[part="status"]');
    if (!this.#items.length) {
      table()?.remove();
      status.hidden = true;
      return;
    }
    const body = new URLSearchParams();
    for (const item of this.#items) body.append("ids", String(item.Key ?? item.value));
    if (this.#sort) body.set("sort", this.#sort);
    if (this.#columns) body.set("columns", this.#columns);
    if (this.id) body.set("for", this.id);
    body.set("page", String(this.#page));
    if (this.#pageSize) body.set("page_size", this.#pageSize);

    let result = null;
    try {
      result = await fetchFragment(this.#tableHref, { method: "QUERY", body });
    } catch {
      result = null;
    }
    if (seq !== this.#seq) return;
    const next = result && result.status < 400 ? tableFromFragment(result.nodes) : null;
    if (!next) {
      status.textContent = "Could not load the selected items.";
      status.hidden = false;
      return;
    }
    status.hidden = true;
    next.setAttribute("slot", "table");
    const current = table();
    if (current) current.replaceWith(next);
    else this.append(next);
  }

  async #openCreate() {
    const href = this.getAttribute("create-href");
    if (!href) return;
    const url = new URL(href, location.href);
    if (this.id) url.searchParams.set("for", this.id);
    const result = await fetchFragment(url.toString(), { method: "GET" });
    if (!result) return;
    for (const node of result.nodes) {
      if (node.nodeType === 1) {
        if (this.id) node.setAttribute("for", this.id);
        document.body.appendChild(node);
      }
    }
  }

  async #openPicker() {
    const href = this.getAttribute("href");
    if (!href) return;
    const url = new URL(href, location.href);
    if (this.id) url.searchParams.set("for", this.id);
    const result = await fetchFragment(url.toString(), { method: "GET" });
    if (!result) return;
    for (const node of result.nodes) {
      if (node.nodeType === 1) {
        if (this.id) node.setAttribute("for", this.id);
        document.body.appendChild(node);
      }
    }
  }
}

if (!customElements.get("lariv-input-many-to-many")) customElements.define("lariv-input-many-to-many", LarivInputManyToMany);

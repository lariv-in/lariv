import "./lariv-table.js";
import "./lariv-table-enabled-columns.js";
import "./lariv-table-list-content.js";
import "./lariv-table-row.js";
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

/**
 * A read-only many-to-many display field rendered as a table.
 *
 * Attributes:
 *   label       optional field heading.
 *   placeholder shown when there are no items (defaults to "Nothing selected.").
 *   items       JSON [{Key, Value, Color?}] of the items to display. `value` (comma-separated keys)
 *               with optional `displays` (comma-separated names) is read when `items` is absent.
 *   table-href  optional selected-lines endpoint. When set, QUERYs table-href with `ids`, `for`,
 *               `sort`, `page`, `page_size`, `columns`, and `readonly=1` and displays the returned
 *               <lariv-table managed> in the "table" slot. Without table-href, renders a local
 *               <lariv-table managed> from `items`/`value` or slotted child elements with local sorting
 *               and enabled-columns support.
 *   create-href optional create modal endpoint. When set, shows a "+ Create" button in the toolbar.
 *   columns     optional JSON [{Key, Label, Sortable?}] for local mode columns.
 *   page-size   optional initial page size in table-href mode.
 */
class LarivFieldManyToMany extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
    this.#items = [];
  }

  #items;
  #sort = "";
  #columns = "";
  #page = 1;
  #pageSize = "";
  #seq = 0;

  get #tableHref() {
    return this.getAttribute("table-href") || "";
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; position: relative; padding-bottom: 0.5rem; color: var(--lariv-base-content, #1f2937); font: inherit; font-family: Satoshi, sans-serif; }
:host([hidden]) { display: none; }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }
[part="toolbar"] { display: flex; align-items: center; justify-content: space-between; gap: 0.5rem; margin-block: 0.25rem; }
[part="actions"] { display: flex; align-items: center; gap: 0.25rem; margin-left: auto; }
[part="create"] { display: inline-flex; align-items: center; justify-content: center; height: 2rem; padding-inline: 0.75rem; border-radius: 0.5rem; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #1f2937) 20%, transparent); background: transparent; color: var(--lariv-base-content, #1f2937); font: inherit; font-weight: 600; font-size: 0.875rem; cursor: pointer; }
:host-context([data-theme="dark"]) [part="create"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); color: var(--lariv-base-content, #a6adbb); }
[part="create"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #1f2937) 10%, transparent); }
:host-context([data-theme="dark"]) [part="create"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 10%, transparent); }
[part="create"][hidden] { display: none; }
[part="label"] { font-size: 0.875rem; font-weight: 700; color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent); }
:host-context([data-theme="dark"]) [part="label"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent); }
[part="label"][hidden], [part="toolbar"][hidden] { display: none; }
[part="label"]:empty { display: none; }
[part="empty"] { box-sizing: border-box; min-height: 3rem; padding: 0.75rem; display: flex; align-items: center; border: 1px dashed color-mix(in srgb, var(--lariv-base-content, #1f2937) 20%, transparent); border-radius: 0.5rem; opacity: 0.6; }
:host-context([data-theme="dark"]) [part="empty"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); }
[part="empty"][hidden], [part="status"][hidden] { display: none; }
[part="status"] { margin-top: 0.25rem; font-size: 0.8125rem; color: var(--lariv-error, #dc2626); }
</style>
<div part="toolbar">
  <span part="label"></span>
  <div part="actions">
    <button part="create" type="button" hidden>+ Create</button>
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

    this.#items = this.#readItems();
    this.#pageSize = this.getAttribute("page-size") || "";

    this.addEventListener("lariv-table-navigate", (e) => {
      if (e.target?.closest?.("lariv-field-many-to-many") !== this) return;
      e.preventDefault();
      e.stopPropagation();
      this.#navigate(e.detail?.href);
    });
    this.addEventListener("lariv-select", (e) => {
      const { value, display } = e.detail || {};
      if (value == null || value === "") return;
      const idx = this.#items.findIndex((i) => String(i.Key ?? i.value) === String(value));
      if (idx >= 0) return;
      this.#items.push({ Key: value, Value: display ?? value });
      this.#render();
    });

    this.#render();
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
    if (keys.length) {
      return keys.map((key, i) => ({ Key: key, Value: names[i] || key }));
    }
    const slotted = Array.from(this.children).filter((el) => el.getAttribute("slot") !== "table");
    return slotted.map((el, i) => ({
      Key: el.getAttribute("value") || String(i),
      Value: (el.textContent || "").trim(),
      element: el,
    }));
  }

  #navigate(href) {
    if (!href) return;
    const params = new URL(href, location.href).searchParams;
    if (params.has("sort")) this.#sort = params.get("sort") || "";
    if (params.has("columns")) this.#columns = params.get("columns") || "";
    else if (!params.has("sort") && !params.has("page_size") && !params.has("page")) this.#columns = "";
    if (params.has("page_size")) this.#pageSize = params.get("page_size") || "";
    this.#page = Math.max(Number.parseInt(params.get("page") || "1", 10) || 1, 1);
    if (this.#tableHref) this.#refresh();
    else this.#renderLocalTable();
  }

  #render() {
    if (this.querySelector(":scope > lariv-table[slot='table']") && !this.#tableHref && !this.#items.length) {
      this.shadowRoot.querySelector('[part="empty"]').hidden = true;
      return;
    }
    const empty = !this.#items.length;
    const label = this.getAttribute("label") || "";
    const labelEl = this.shadowRoot.querySelector('[part="label"]');
    const toolbarEl = this.shadowRoot.querySelector('[part="toolbar"]');
    labelEl.hidden = !empty;
    toolbarEl.hidden = !empty && !this.getAttribute("create-href");
    this.shadowRoot.querySelector('[part="empty"]').hidden = !empty;
    if (this.#tableHref) {
      this.#refresh();
      return;
    }
    this.#renderLocalTable();
  }

  #localColumns() {
    try {
      const parsed = JSON.parse(this.getAttribute("columns") || "[]");
      if (Array.isArray(parsed) && parsed.length) {
        return parsed.map((c) => ({
          Key: String(c.Key || c.key || ""),
          Label: String(c.Label || c.label || c.Key || c.key || ""),
          Sortable: c.Sortable !== false && c.sortable !== false,
        })).filter((c) => c.Key);
      }
    } catch {
      /* fall through to single default column */
    }
    const colLabel = this.getAttribute("column-label") || this.getAttribute("label") || "Item";
    return [{ Key: "item", Label: colLabel, Sortable: true }];
  }

  #localCellValue(item, key) {
    if (key === "item") return String(item.Value ?? item.display ?? item.Key ?? "");
    return String(item[key] ?? item[key.toLowerCase()] ?? "");
  }

  #localHref(sort, cols) {
    const u = new URL(location.href);
    u.search = "";
    if (sort) u.searchParams.set("sort", sort);
    if (cols) u.searchParams.set("columns", cols);
    return u.toString();
  }

  #renderLocalTable() {
    const existing = this.querySelector(":scope > lariv-table[slot='table']");
    if (!this.#items.length) {
      existing?.remove();
      return;
    }
    const cols = this.#localColumns();
    const requested = new Set(this.#columns.split(",").map((s) => s.trim()).filter(Boolean));
    const enabledColsList = requested.size ? cols.filter((c) => requested.has(c.Key)) : cols;
    const activeCols = enabledColsList.length ? enabledColsList : cols;
    const enabledSet = new Set(activeCols.map((c) => c.Key));
    const encodedCols = enabledSet.size === cols.length ? "" : activeCols.map((c) => c.Key).join(",");

    const table = document.createElement("lariv-table");
    table.setAttribute("slot", "table");
    table.setAttribute("managed", "");
    table.setAttribute("views", "list");
    table.setAttribute("view", "list");
    table.setAttribute("storage-key", `m2m-field:${this.id || this.getAttribute("label") || "local"}`);
    const label = this.getAttribute("label") || "";
    if (label) table.setAttribute("title", label);

    const enabledCols = document.createElement("lariv-table-enabled-columns");
    enabledCols.setAttribute("slot", "actions");
    for (const c of cols) {
      const colOpt = document.createElement("label");
      const colCheck = document.createElement("input");
      colCheck.type = "checkbox";
      colCheck.dataset.column = c.Key;
      colCheck.checked = enabledSet.has(c.Key);
      colOpt.append(colCheck, " " + c.Label);
      enabledCols.append(colOpt);
    }
    const resetBtn = document.createElement("button");
    resetBtn.type = "button";
    resetBtn.setAttribute("data-reset", "");
    resetBtn.textContent = "Reset";
    enabledCols.append(resetBtn);
    table.append(enabledCols);

    const displays = document.createElement("div");
    displays.setAttribute("slot", "displays");
    displays.setAttribute("data-view", "list");

    const list = document.createElement("lariv-table-list-content");
    const header = document.createElement("lariv-table-row");
    header.setAttribute("header", "");
    const sortDesc = this.#sort.startsWith("-");
    const sortKey = sortDesc ? this.#sort.slice(1) : this.#sort;
    for (const c of activeCols) {
      if (!c.Sortable) {
        const headerCol = document.createElement("span");
        headerCol.textContent = c.Label;
        header.append(headerCol);
        continue;
      }
      let next = c.Key;
      let arrow = "";
      if (sortKey === c.Key) {
        if (sortDesc) arrow = " \u2193";
        else {
          next = "-" + c.Key;
          arrow = " \u2191";
        }
      }
      const a = document.createElement("a");
      a.setAttribute("data-lariv-sort", "");
      a.setAttribute("href", this.#localHref(next, encodedCols));
      a.textContent = c.Label + arrow;
      header.append(a);
    }
    list.append(header);

    const sorted = [...this.#items];
    if (sortKey && cols.some((c) => c.Sortable && c.Key === sortKey)) {
      sorted.sort((a, b) => {
        const cmp = this.#localCellValue(a, sortKey).localeCompare(this.#localCellValue(b, sortKey), undefined, { sensitivity: "base", numeric: true });
        return sortDesc ? -cmp : cmp;
      });
    }

    for (const item of sorted) {
      const row = document.createElement("lariv-table-row");
      row.setAttribute("static", "");
      if (item.element && cols.length === 1) {
        item.element.removeAttribute("slot");
        row.append(item.element);
      } else {
        for (const c of activeCols) {
          const cell = document.createElement("span");
          cell.textContent = this.#localCellValue(item, c.Key);
          row.append(cell);
        }
      }
      list.append(row);
    }

    displays.append(list);
    table.append(displays);
    if (existing) existing.replaceWith(table);
    else this.append(table);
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
    body.set("readonly", "1");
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
    const label = this.getAttribute("label") || "";
    if (label) next.setAttribute("title", label);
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
}

if (!customElements.get("lariv-field-many-to-many")) customElements.define("lariv-field-many-to-many", LarivFieldManyToMany);

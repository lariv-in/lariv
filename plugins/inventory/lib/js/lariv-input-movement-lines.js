import "./lariv-icon.js";
import "./lariv-input-foreign-key.js";
import "./lariv-input-number.js";
import "./lariv-input-select.js";
import "./lariv-input-text.js";

const UNITS_BY_TYPE = {
  length: ["mm", "cm", "m", "km", "in", "ft", "yd"],
  weight: ["mg", "g", "kg", "t", "oz", "lb"],
};

class LarivInputMovementLines extends HTMLElement {
  static formAssociated = true;

  #rowSeq = 0;

  constructor() {
    super();
    this.internals_ = this.attachInternals();
    this.attachShadow({ mode: "open" });
    this.rows = [];
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; margin-block: 0.25rem; color: var(--lariv-base-content, #18181b); font: inherit; font-family: Satoshi, sans-serif; }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }
label[part="label"] { display: block; font-size: 0.875rem; font-weight: 700; margin-bottom: 0.25rem; color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent); }
:host-context([data-theme="dark"]) label[part="label"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent); }
[part="rows"] { display: flex; flex-direction: column; gap: 0.75rem; }
::slotted([data-row]) { display: flex; flex-wrap: wrap; gap: 0.5rem; align-items: flex-end; padding: 0.5rem; border: 1px solid color-mix(in srgb, currentColor 15%, transparent); border-radius: 0.375rem; }
[part="add"] { display: inline-flex; align-items: center; height: 2rem; margin-top: 0.5rem; padding-inline: 0.75rem; border-radius: 0.25rem; border: 1px solid color-mix(in srgb, currentColor 20%, transparent); background: transparent; color: inherit; font: inherit; font-weight: 600; cursor: pointer; }
[part="add"]:hover { background: color-mix(in srgb, currentColor 10%, transparent); }
</style>
<label part="label"></label>
<div part="rows"><slot></slot></div>
<button part="add" type="button">+ Add line</button>`;
    this.shadowRoot.querySelector('[part="label"]').textContent = this.getAttribute("label") || "Lines";
    this.shadowRoot.querySelector('[part="add"]').addEventListener("click", () => {
      const row = blank();
      this.rows.push(row);
      this.#appendRow(row);
      this.#commit();
    });
    this.rows = parseRows(this.getAttribute("value"));
    if (this.rows.length === 0) this.rows.push(blank());
    this.#paint();
  }

  get value() {
    return JSON.stringify(this.rows);
  }

  #paint() {
    for (const el of this.querySelectorAll(":scope > [data-row]")) el.remove();
    for (const row of this.rows) {
      this.#appendRow(row);
    }
    this.#commit();
  }

  #appendRow(row) {
    const href = this.getAttribute("stock-href") || "";
    const wrap = document.createElement("div");
    wrap.setAttribute("data-row", "");
    const stock = document.createElement("lariv-input-foreign-key");
    const stockId = `${this.id || this.getAttribute("name") || "movement-lines"}_stock_${++this.#rowSeq}`;
    stock.id = stockId;
    stock.setAttribute("label", "Stock");
    stock.setAttribute("href", stockHref(href, stockId));
    stock.setAttribute("value", row.stock_id > 0 ? String(row.stock_id) : "");
    if (row.stock_label) stock.setAttribute("display", row.stock_label);
    stock.style.flex = "1 1 12rem";
    stock.style.minWidth = "0";
    const qty = document.createElement("lariv-input-number");
    qty.setAttribute("label", "Qty");
    qty.setAttribute("value", row.qty || "");
    qty.style.flex = "0 1 7rem";
    qty.style.minWidth = "0";
    qty.addEventListener("input", () => {
      row.qty = qty.value || "";
      this.#commit();
    });
    const unit = document.createElement("lariv-input-select");
    unit.setAttribute("data-field", "unit");
    unit.setAttribute("label", "Unit");
    unit.style.flex = "0 1 7rem";
    unit.style.minWidth = "0";
    const syncUnit = () => {
      const units = UNITS_BY_TYPE[(row.qty_type || "").toLowerCase()] || [];
      unit.hidden = units.length === 0;
      unit.replaceChildren();
      if (units.length === 0) {
        row.qty_unit = "";
        unit.value = "";
        return;
      }
      if (!units.includes(row.qty_unit)) {
        row.qty_unit = units[0];
      }
      for (const u of units) {
        const opt = document.createElement("option");
        opt.value = u;
        opt.textContent = u;
        if (u === row.qty_unit) opt.selected = true;
        unit.appendChild(opt);
      }
      unit.value = row.qty_unit;
    };
    syncUnit();
    unit.addEventListener("lariv-selection-changed", () => {
      row.qty_unit = unit.value || "";
      this.#commit();
    });
    stock.addEventListener("lariv-select", (e) => {
      const id = parseInt(String(e.detail?.value || ""), 10) || 0;
      row.stock_id = id;
      row.stock_label = e.detail?.display || "";
      if (e.detail && Object.prototype.hasOwnProperty.call(e.detail, "qty_type")) {
        row.qty_type = e.detail.qty_type == null ? "" : String(e.detail.qty_type).toLowerCase();
      }
      if (e.detail && Object.prototype.hasOwnProperty.call(e.detail, "qty_unit")) {
        row.qty_unit = e.detail.qty_unit == null ? "" : String(e.detail.qty_unit);
      }
      syncUnit();
      this.#commit();
    });
    const remove = document.createElement("button");
    remove.type = "button";
    remove.setAttribute("aria-label", "Remove line");
    remove.style.cssText = "display:inline-flex;align-items:center;justify-content:center;flex:none;width:2.5rem;height:2.5rem;margin-block:0.25rem;padding:0;border-radius:0.25rem;border:1px solid color-mix(in srgb, currentColor 20%, transparent);background:transparent;color:inherit;cursor:pointer;";
    const icon = document.createElement("lariv-icon");
    icon.setAttribute("name", "x");
    icon.style.cssText = "width:1.25rem;height:1.25rem;";
    remove.append(icon);
    remove.addEventListener("click", () => {
      const idx = this.rows.indexOf(row);
      if (idx >= 0) this.rows.splice(idx, 1);
      wrap.remove();
      if (this.rows.length === 0) {
        const next = blank();
        this.rows.push(next);
        this.#appendRow(next);
      }
      this.#commit();
    });
    wrap.append(stock, qty, unit, remove);
    this.appendChild(wrap);
  }

  #commit() {
    const encoded = JSON.stringify(this.rows);
    this.internals_.setFormValue(encoded);
    this.setAttribute("value", encoded);
  }
}

function stockHref(href, stockId) {
  if (!href || !stockId) return href || "";
  const url = new URL(href, location.href);
  url.searchParams.set("for", stockId);
  return url.pathname + url.search + url.hash;
}

function blank() {
  return { stock_id: 0, stock_label: "", qty: "", qty_unit: "", qty_type: "" };
}

function parseRows(raw) {
  if (!raw) return [];
  try {
    const rows = JSON.parse(raw);
    return Array.isArray(rows) ? rows.map((row) => ({
      stock_id: Number(row.stock_id) || 0,
      stock_label: row.stock_label || "",
      qty: row.qty || "",
      qty_unit: row.qty_unit || "",
      qty_type: row.qty_type || "",
    })) : [];
  } catch {
    return [];
  }
}

if (!customElements.get("lariv-input-movement-lines")) {
  customElements.define("lariv-input-movement-lines", LarivInputMovementLines);
}

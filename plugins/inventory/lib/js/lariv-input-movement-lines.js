import "./lariv-icon.js";
import "./lariv-input-foreign-key.js";
import "./lariv-input-number.js";
import "./lariv-input-text.js";

class LarivInputMovementLines extends HTMLElement {
  static formAssociated = true;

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
[part="rows"] { display: flex; flex-direction: column; gap: 0.75rem; }
[part="row"] { display: flex; flex-wrap: wrap; gap: 0.5rem; align-items: flex-end; padding: 0.5rem; border: 1px solid color-mix(in srgb, currentColor 15%, transparent); border-radius: 0.375rem; }
[part="row"] lariv-input-foreign-key { flex: 1 1 12rem; }
[part="add"] { display: inline-flex; align-items: center; height: 2rem; margin-top: 0.5rem; padding-inline: 0.75rem; border-radius: 0.25rem; border: 1px solid color-mix(in srgb, currentColor 20%, transparent); background: transparent; color: inherit; font: inherit; font-weight: 600; cursor: pointer; }
</style>
<label part="label"></label>
<div part="rows"></div>
<button part="add" type="button">+ Add line</button>`;
    this.shadowRoot.querySelector('[part="label"]').textContent = this.getAttribute("label") || "Lines";
    this.shadowRoot.querySelector('[part="add"]').addEventListener("click", () => {
      this.rows.push(blank());
      this.#paint();
    });
    this.rows = parseRows(this.getAttribute("value"));
    if (this.rows.length === 0) this.rows.push(blank());
    this.#paint();
  }

  #paint() {
    const host = this.shadowRoot.querySelector('[part="rows"]');
    host.replaceChildren();
    const href = this.getAttribute("stock-href") || "";
    this.rows.forEach((row, index) => {
      const wrap = document.createElement("div");
      wrap.setAttribute("part", "row");
      const stock = document.createElement("lariv-input-foreign-key");
      const stockId = `${this.id || this.getAttribute("name") || "movement-lines"}_stock_${index}`;
      stock.id = stockId;
      stock.setAttribute("label", "Stock");
      stock.setAttribute("href", stockHref(href, stockId));
      stock.setAttribute("value", row.stock_id > 0 ? String(row.stock_id) : "");
      if (row.stock_label) stock.setAttribute("display", row.stock_label);
      stock.addEventListener("lariv-select", (e) => {
        const id = parseInt(String(e.detail?.value || ""), 10) || 0;
        this.rows[index].stock_id = id;
        this.rows[index].stock_label = e.detail?.display || "";
        if (e.detail && Object.prototype.hasOwnProperty.call(e.detail, "qty_unit")) {
          this.rows[index].qty_unit = e.detail.qty_unit == null ? "" : String(e.detail.qty_unit);
          const unitEl = wrap.querySelector('[data-field="unit"]');
          if (unitEl) unitEl.value = this.rows[index].qty_unit;
        }
        if (e.detail && Object.prototype.hasOwnProperty.call(e.detail, "qty_type")) {
          this.rows[index].qty_type = e.detail.qty_type == null ? "" : String(e.detail.qty_type);
        }
        this.#commit();
      });
      const qty = document.createElement("lariv-input-number");
      qty.setAttribute("label", "Qty");
      qty.setAttribute("value", row.qty || "");
      qty.addEventListener("input", () => {
        this.rows[index].qty = qty.value || "";
        this.#commit();
      });
      const unit = document.createElement("lariv-input-text");
      unit.setAttribute("data-field", "unit");
      unit.setAttribute("label", "Unit");
      unit.setAttribute("value", row.qty_unit || "");
      unit.addEventListener("input", () => {
        this.rows[index].qty_unit = unit.value || "";
        this.#commit();
      });
      const remove = document.createElement("button");
      remove.type = "button";
      remove.textContent = "Remove";
      remove.addEventListener("click", () => {
        this.rows.splice(index, 1);
        if (this.rows.length === 0) this.rows.push(blank());
        this.#paint();
      });
      wrap.append(stock, qty, unit, remove);
      host.append(wrap);
    });
    this.#commit();
  }

  #commit() {
    const fd = new FormData();
    fd.set(this.getAttribute("name") || "lines", JSON.stringify(this.rows));
    this.internals_.setFormValue(fd);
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

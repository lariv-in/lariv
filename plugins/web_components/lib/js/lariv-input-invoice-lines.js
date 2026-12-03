import "./lariv-icon.js";
import "./lariv-input-foreign-key.js";
import "./lariv-input-many-to-many.js";
import "./lariv-input-number.js";
import "./lariv-input-select.js";
import "./lariv-input-text.js";

class LarivInputInvoiceLines extends HTMLElement {
  static formAssociated = true;

  #rowSeq = 0;
  // Quantity measure kinds with their units. Empty unless the host sets `qty-measures`,
  // in which case each row gets a kind and a unit next to the quantity.
  #measures = [];

  constructor() {
    super();
    this.internals_ = this.attachInternals();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; margin-block: 0.25rem; color: var(--lariv-base-content, #18181b); font: inherit; font-family: Satoshi, sans-serif; }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }
label[part="label"] { display: flex; flex-direction: column; align-items: flex-start; gap: 0.25rem; font-size: 0.875rem; font-weight: 700; padding: 0; margin-bottom: 0.25rem; color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent); }
:host-context([data-theme="dark"]) label[part="label"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent); }
[part="rows"] { display: flex; flex-direction: column; gap: 0.75rem; }
::slotted([data-row]) { display: flex; flex-direction: column; gap: 0.5rem; padding: 0.75rem; border: 1px solid color-mix(in srgb, currentColor 15%, transparent); border-radius: 0.375rem; }
[part="footer"] { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0.75rem; margin-top: 0.5rem; }
[part="add"] { display: inline-flex; align-items: center; justify-content: center; gap: 0.25rem; height: 2rem; padding-inline: 0.75rem; border-radius: 0.25rem; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 20%, transparent); background: transparent; color: var(--lariv-base-content, #18181b); font: inherit; font-weight: 600; font-size: 0.875rem; cursor: pointer; }
:host-context([data-theme="dark"]) [part="add"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); color: var(--lariv-base-content, #a6adbb); }
[part="add"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #18181b) 10%, transparent); }
[part="summary"] { font-size: 0.8125rem; font-weight: 600; opacity: 0.85; }
</style>
<label part="label"></label>
<div part="rows"><slot></slot></div>
<div part="footer">
  <button part="add" type="button">+ Add line</button>
  <span part="summary"></span>
</div>`;

    this.shadowRoot.querySelector('[part="label"]').textContent = this.getAttribute("label") || "Line Items";
    this.shadowRoot.querySelector('[part="add"]').addEventListener("click", () => {
      this.#addRow();
      this.#sync();
    });

    try {
      const parsedMeasures = JSON.parse(this.getAttribute("qty-measures") || "[]");
      if (Array.isArray(parsedMeasures)) this.#measures = parsedMeasures;
    } catch {
      this.#measures = [];
    }

    const syncHandler = (e) => {
      const targetRow = e.target?.closest?.("[data-row]");
      if (targetRow && (e.target.closest('[data-field="quantity"]') || e.target.closest('[data-field="variables"]'))) {
        this.#schedulePrice(targetRow);
      }
      this.#sync();
    };
    this.addEventListener("input", syncHandler);
    this.addEventListener("change", syncHandler);
    this.addEventListener("lariv-selection-changed", syncHandler);
    this.addEventListener("lariv-select", syncHandler);

    let items = [];
    try {
      const parsed = JSON.parse(this.getAttribute("value") || "[]");
      if (Array.isArray(parsed)) items = parsed;
    } catch {
      items = [];
    }

    if (items.length > 0) {
      for (const item of items) {
        this.#addRow(item);
      }
    } else {
      this.#addRow();
    }
    this.#sync();
  }

  get value() {
    const out = [];
    for (const row of this.querySelectorAll(":scope > [data-row]")) {
      const prodEl = row.querySelector('[data-field="product"]');
      const qtyEl = row.querySelector('[data-field="quantity"]');
      const kindEl = row.querySelector('[data-field="qty_kind"]');
      const unitEl = row.querySelector('[data-field="qty_unit"]');
      const rateEl = row.querySelector('[data-field="rate"]');
      const taxEl = row.querySelector('[data-field="taxes"]');
      const remEl = row.querySelector('[data-field="remarks"]');
      const nameEl = row.querySelector('[data-field="product_name"]');
      const hsnEl = row.querySelector('[data-field="hsn_code"]');
      const varsWrap = row.querySelector('[data-field="variables"]');
      const rawProd = (prodEl?.value || "").trim();
      const rawName = (nameEl?.value || "").trim();
      const rawHsn = (hsnEl?.value || "").trim();
      const hsnVal = /^[1-9]\d*$/.test(rawHsn) ? Number.parseInt(rawHsn, 10) : null;
      const qty = (qtyEl?.value || "1").trim() || "1";
      const rate = (rateEl?.value || "0").trim() || "0";
      const varValues = this.#readVarValues(row);
      // A row needs a product, or a typed name for a line without one.
      if (!rawProd && !rawName) continue;
      const productId = Number.parseInt(rawProd, 10);
      const hasProduct = Number.isFinite(productId) && productId > 0;
      const rawTaxes = taxEl?.value;
      const taxParts = Array.isArray(rawTaxes) ? rawTaxes : String(rawTaxes || "").split(",");
      const taxIds = taxParts
        .map((s) => Number.parseInt(String(s).trim(), 10))
        .filter((n) => Number.isFinite(n) && n > 0);
      const taxLabels = {};
      const taxRates = {};
      for (const it of taxEl?.items || []) {
        const id = Number.parseInt(String(it.Key ?? it.value ?? ""), 10);
        if (!Number.isFinite(id) || id <= 0) continue;
        const label = it.Value ?? it.display;
        if (label) taxLabels[id] = String(label);
        if (it.Percentage != null && String(it.Percentage).trim() !== "") {
          taxRates[id] = { percentage: String(it.Percentage).trim(), tax_type: it.TaxType || "levied" };
        }
      }
      out.push({
        product_id: hasProduct ? productId : 0,
        ...(rawName ? { product_name: rawName } : {}),
        ...(hsnVal != null ? { hsn_code: hsnVal } : {}),
        // Round-trips through a failed submit so the re-rendered form still shows the name.
        ...(prodEl?.getAttribute("display") ? { product_display: prodEl.getAttribute("display") } : {}),
        quantity: qty,
        ...(this.#measures.length > 0
          ? { qty_kind: kindEl?.value || "quantity", qty_unit: unitEl?.value || "" }
          : {}),
        rate,
        variable_values: JSON.stringify(varValues),
        ...(row._varSchema && Object.keys(row._varSchema).length ? { variable_types: JSON.stringify(row._varSchema) } : {}),
        ...(row._salesPriceFormula ? { sales_price_formula: row._salesPriceFormula } : {}),
        tax_ids: taxIds,
        ...(Object.keys(taxLabels).length ? { tax_labels: taxLabels } : {}),
        ...(Object.keys(taxRates).length ? { tax_rates: taxRates } : {}),
        remarks: (remEl?.value || "").trim(),
      });
    }
    return JSON.stringify(out);
  }

  #addRow(item = {}) {
    const seq = ++this.#rowSeq;
    const baseId = this.id || this.getAttribute("name") || "invoice-lines";
    const prodId = `${baseId}_prod_${seq}`;
    const taxId = `${baseId}_taxes_${seq}`;
    const prodHref = this.getAttribute("product-href") || "/dashboard/finance-products/pick-product";
    const taxHref = this.getAttribute("tax-href") || "/dashboard/finance-taxes/multi-select?multi=1";

    const row = document.createElement("div");
    row.setAttribute("data-row", "");
    row._varSchema = this.#parseSchema(item?.variable_types);
    row._salesPriceFormula = String(item?.sales_price_formula || "");
    const initialVars = this.#parseValues(item?.variable_values);

    const prod = document.createElement("lariv-input-foreign-key");
    prod.id = prodId;
    prod.setAttribute("data-field", "product");
    prod.setAttribute("label", "Product");
    prod.setAttribute("placeholder", "Select product…");
    prod.setAttribute("href", `${prodHref}${prodHref.includes("?") ? "&" : "?"}for=${encodeURIComponent(prodId)}`);
    if (item?.product_id) prod.setAttribute("value", String(item.product_id));
    if (item?.product_display) prod.setAttribute("display", item.product_display);
    prod.style.flex = "1 1 13rem";
    prod.style.minWidth = "0";
    // Always visible so the user can enter a name without a product, or override the
    // selected product's name after picking one.
    const name = document.createElement("lariv-input-text");
    name.setAttribute("data-field", "product_name");
    name.setAttribute("label", "Product name");
    name.setAttribute("placeholder", "Product name");
    if (item?.product_name) name.setAttribute("value", item.product_name);
    name.style.flex = "1 1 13rem";
    name.style.minWidth = "0";

    const hsn = document.createElement("lariv-input-text");
    hsn.setAttribute("data-field", "hsn_code");
    hsn.setAttribute("label", "HSN/SAC");
    hsn.setAttribute("placeholder", "HSN/SAC");
    hsn.setAttribute("inputmode", "numeric");
    if (item?.hsn_code != null && String(item.hsn_code).trim() !== "") {
      hsn.setAttribute("value", String(item.hsn_code).trim());
    }
    hsn.style.flex = "0 1 7rem";
    hsn.style.minWidth = "0";

    prod.addEventListener("lariv-select", (e) => {
      const detail = e.detail || {};
      if (detail.display != null) name.value = String(detail.display);
      if (Object.prototype.hasOwnProperty.call(detail, "hsn_code")) {
        hsn.value = detail.hsn_code == null ? "" : String(detail.hsn_code).trim();
      }
      if (detail.sales_price != null && String(detail.sales_price).trim() !== "") {
        const rateEl = row.querySelector('[data-field="rate"]');
        if (rateEl) rateEl.value = String(detail.sales_price).trim();
      }
      if (Object.prototype.hasOwnProperty.call(detail, "sales_price_formula")) {
        row._salesPriceFormula = String(detail.sales_price_formula || "");
      }
      if (Object.prototype.hasOwnProperty.call(detail, "variables")) {
        row._varSchema = this.#parseSchema(detail.variables);
        this.#renderVariables(row, {});
      }
      if (Object.prototype.hasOwnProperty.call(detail, "remarks")) {
        const remEl = row.querySelector('[data-field="remarks"]');
        if (remEl) remEl.value = detail.remarks == null ? "" : String(detail.remarks);
      }
      if (row._salesPriceFormula) {
        this.#schedulePrice(row);
      }
    });

    const qty = document.createElement("lariv-input-number");
    qty.setAttribute("data-field", "quantity");
    qty.setAttribute("label", "Qty");
    qty.setAttribute("min", "0.0001");
    qty.setAttribute("step", "any");
    qty.setAttribute("value", item?.quantity ? String(item.quantity) : "1");
    qty.style.flex = "0 1 6.5rem";

    const measureEls = [];
    if (this.#measures.length > 0) {
      const unitsFor = (kind) => this.#measures.find((m) => m.kind === kind);
      const startKind = unitsFor(item?.qty_kind) ? item.qty_kind : "quantity";
      const startMeasure = unitsFor(startKind) || this.#measures[0];

      const kind = document.createElement("lariv-input-select");
      kind.setAttribute("data-field", "qty_kind");
      kind.setAttribute("label", "Qty kind");
      kind.setAttribute("aria-label", "Quantity kind");
      kind.setAttribute("choices", JSON.stringify(this.#measures.map((m) => [m.kind, m.label])));
      kind.setAttribute("value", startMeasure.kind);
      kind.style.flex = "0 1 7rem";

      const unit = document.createElement("lariv-input-select");
      unit.setAttribute("data-field", "qty_unit");
      unit.setAttribute("label", "Qty unit");
      unit.setAttribute("aria-label", "Quantity unit");
      const setUnits = (measure, wanted) => {
        unit.setAttribute("choices", JSON.stringify(measure.units.map((u) => [u, u])));
        return measure.units.includes(wanted) ? wanted : measure.default;
      };
      unit.setAttribute("value", setUnits(startMeasure, item?.qty_unit));
      unit.style.flex = "0 1 7.5rem";
      unit.style.minWidth = "6.5rem";

      kind.addEventListener("lariv-selection-changed", (e) => {
        const measure = unitsFor(e.detail?.value);
        if (!measure) return;
        unit.value = setUnits(measure, "");
      });
      measureEls.push(kind, unit);
    }

    const rate = document.createElement("lariv-input-number");
    rate.setAttribute("data-field", "rate");
    rate.setAttribute("label", "Rate");
    rate.setAttribute("min", "0");
    rate.setAttribute("step", "0.01");
    rate.setAttribute("value", item?.rate != null && item?.rate !== "" ? String(item.rate) : "0");
    rate.style.flex = "0 1 7.5rem";

    const taxes = document.createElement("lariv-input-many-to-many");
    taxes.id = taxId;
    taxes.setAttribute("data-field", "taxes");
    taxes.setAttribute("label", "Taxes");
    taxes.setAttribute("placeholder", "Select taxes…");
    taxes.setAttribute("href", `${taxHref}${taxHref.includes("?") ? "&" : "?"}for=${encodeURIComponent(taxId)}`);
    taxes.setAttribute("create-href", "/dashboard/finance-taxes/create");
    if (Array.isArray(item?.tax_ids) && item.tax_ids.length > 0) {
      const chips = item.tax_ids.map((id) => {
        const rate = item.tax_rates && item.tax_rates[id];
        return {
          Key: String(id),
          Value: (item.tax_labels && item.tax_labels[id]) || String(id),
          ...(rate?.percentage != null && String(rate.percentage).trim() !== ""
            ? { Percentage: String(rate.percentage).trim(), TaxType: rate.tax_type || "levied" }
            : {}),
        };
      });
      taxes.setAttribute("items", JSON.stringify(chips));
    }
    taxes.style.flex = "1 1 12rem";
    taxes.style.minWidth = "0";

    const amounts = ["pre_tax", "tax_amount", "post_tax"].map((field, i) => {
      const wrap = document.createElement("div");
      wrap.style.cssText = "flex:0 1 6.5rem;display:flex;flex-direction:column;align-items:flex-start;gap:0.25rem;min-width:0;";
      const lab = document.createElement("span");
      lab.textContent = ["Pre-tax", "Tax", "Post-tax"][i];
      lab.style.cssText = "font-size:0.875rem;font-weight:700;color:color-mix(in srgb, currentColor 60%, transparent);";
      const val = document.createElement("span");
      val.setAttribute("data-field", field);
      val.textContent = "0.00";
      val.style.cssText = "min-height:2.5rem;display:flex;align-items:center;font-weight:600;font-variant-numeric:tabular-nums;";
      wrap.append(lab, val);
      return wrap;
    });

    const remarks = document.createElement("lariv-input-text");
    remarks.setAttribute("data-field", "remarks");
    remarks.setAttribute("label", "Remarks");
    if (item?.remarks) remarks.setAttribute("value", item.remarks);
    remarks.style.flex = "1 1 10rem";
    remarks.style.minWidth = "0";

    const remove = document.createElement("button");
    remove.type = "button";
    remove.setAttribute("aria-label", "Remove line");
    remove.style.cssText = "display:inline-flex;align-items:center;justify-content:center;flex:none;width:2.5rem;height:2.5rem;margin-left:auto;padding:0;border-radius:0.25rem;border:1px solid color-mix(in srgb, currentColor 20%, transparent);background:transparent;color:inherit;cursor:pointer;";
    const icon = document.createElement("lariv-icon");
    icon.setAttribute("name", "x");
    icon.style.cssText = "width:1.25rem;height:1.25rem;";
    remove.append(icon);
    remove.addEventListener("click", () => {
      row.remove();
      if (this.querySelectorAll(":scope > [data-row]").length === 0) {
        this.#addRow();
      }
      this.#sync();
    });

    const topRow = document.createElement("div");
    topRow.setAttribute("data-line-top", "");
    topRow.style.cssText = "display:flex;flex-wrap:wrap;gap:0.5rem;align-items:flex-end;width:100%;";
    topRow.append(prod, name, hsn, qty, ...measureEls, remove);

    const varsWrap = document.createElement("div");
    varsWrap.setAttribute("data-field", "variables");
    varsWrap.style.cssText = "display:flex;flex-wrap:wrap;gap:0.5rem;align-items:flex-end;width:100%;";

    const bottomRow = document.createElement("div");
    bottomRow.setAttribute("data-line-bottom", "");
    bottomRow.style.cssText = "display:flex;flex-wrap:wrap;gap:0.5rem;align-items:flex-end;width:100%;";
    bottomRow.append(rate, taxes, ...amounts, remarks);

    row.append(topRow, varsWrap, bottomRow);
    this.appendChild(row);
    this.#renderVariables(row, initialVars);
  }

  #parseSchema(raw) {
    if (!raw) return {};
    if (typeof raw === "object") return raw;
    try {
      const parsed = JSON.parse(raw);
      return parsed && typeof parsed === "object" && !Array.isArray(parsed) ? parsed : {};
    } catch {
      return {};
    }
  }

  #parseValues(raw) {
    if (!raw) return {};
    if (typeof raw === "object") return raw;
    try {
      const parsed = JSON.parse(raw);
      return parsed && typeof parsed === "object" && !Array.isArray(parsed) ? parsed : {};
    } catch {
      return {};
    }
  }

  #renderVariables(row, values) {
    const wrap = row.querySelector('[data-field="variables"]');
    if (!wrap) return;
    wrap.innerHTML = "";
    const schema = row._varSchema || {};
    const names = Object.keys(schema).sort();
    wrap.hidden = names.length === 0;
    for (const vName of names) {
      const def = schema[vName] || {};
      const existing = values[vName];
      const valInput = document.createElement("lariv-input-number");
      valInput.setAttribute("data-var-name", vName);
      valInput.setAttribute("label", vName);
      valInput.setAttribute("step", "any");
      if (existing?.value != null && String(existing.value).trim() !== "") {
        valInput.setAttribute("value", String(existing.value).trim());
      }
      valInput.style.flex = "0 1 7.5rem";
      wrap.append(valInput);

      const measure = this.#measures.find((m) => m.kind === def.type);
      if (measure && Array.isArray(measure.units) && measure.units.length > 1) {
        const unitSel = document.createElement("lariv-input-select");
        unitSel.setAttribute("data-var-unit", vName);
        unitSel.setAttribute("label", `${vName} unit`);
        unitSel.setAttribute("choices", JSON.stringify(measure.units.map((u) => [u, u])));
        const wantedUnit = existing?.unit || def.accepted_unit || measure.default;
        unitSel.setAttribute("value", measure.units.includes(wantedUnit) ? wantedUnit : measure.default);
        unitSel.style.flex = "0 1 7.5rem";
        unitSel.style.minWidth = "6.5rem";
        wrap.append(unitSel);
      }
    }
  }

  #readVarValues(row) {
    const varsWrap = row.querySelector('[data-field="variables"]');
    const varValues = {};
    if (!varsWrap) return varValues;
    for (const inp of varsWrap.querySelectorAll("[data-var-name]")) {
      const vName = inp.getAttribute("data-var-name");
      const vVal = String(inp.value ?? "").trim();
      if (!vName || vVal === "") continue;
      const def = row._varSchema?.[vName] || {};
      const unitEl = varsWrap.querySelector(`[data-var-unit="${CSS.escape(vName)}"]`);
      const unit = unitEl?.value || def.accepted_unit || "None";
      varValues[vName] = { kind: def.type || "decimal", value: vVal, unit };
    }
    return varValues;
  }

  #schedulePrice(row) {
    if (!row?._salesPriceFormula) return;
    if (row._priceTimer) clearTimeout(row._priceTimer);
    row._priceTimer = setTimeout(() => this.#refreshRowPrice(row), 120);
  }

  async #refreshRowPrice(row) {
    const prodId = Number.parseInt((row.querySelector('[data-field="product"]')?.value || "").trim(), 10);
    if (!Number.isFinite(prodId) || prodId <= 0) return;
    const qty = (row.querySelector('[data-field="quantity"]')?.value || "1").trim() || "1";
    const rateEl = row.querySelector('[data-field="rate"]');
    const rate = (rateEl?.value || "0").trim() || "0";
    const varValues = this.#readVarValues(row);
    const priceHref = this.getAttribute("price-href") || "/dashboard/finance-products/price-line";
    try {
      const res = await fetch(priceHref, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          product_id: prodId,
          quantity: qty,
          rate,
          variable_values: JSON.stringify(varValues),
        }),
      });
      if (!res.ok) return;
      const data = await res.json();
      if (data?.rate != null && rateEl) {
        rateEl.value = String(data.rate);
        this.#sync();
      }
    } catch {
      /* ignore preview errors while typing */
    }
  }

  #sync() {
    const val = this.value;
    this.internals_.setFormValue(val);
    this.setAttribute("value", val);
    const money = (n) => (Number.isFinite(n) ? n : 0).toFixed(2);
    let preTotal = 0;
    let taxTotal = 0;
    for (const row of this.querySelectorAll(":scope > [data-row]")) {
      const figures = this.#lineFigures(row);
      const set = (field, n) => {
        const el = row.querySelector(`[data-field="${field}"]`);
        if (el) el.textContent = money(n);
      };
      set("pre_tax", figures.pre);
      set("tax_amount", figures.tax);
      set("post_tax", figures.post);
      preTotal += figures.pre;
      taxTotal += figures.tax;
    }
    const summary = this.shadowRoot.querySelector('[part="summary"]');
    if (summary) {
      summary.textContent = `Pre-tax ${money(preTotal)} · Tax ${money(taxTotal)} · Post-tax ${money(preTotal + taxTotal)}`;
    }
  }

  // #lineFigures is qty × rate, then each selected tax. A withholding tax reduces the line.
  #lineFigures(row) {
    const q = Number.parseFloat(row.querySelector('[data-field="quantity"]')?.value || "0") || 0;
    const r = Number.parseFloat(row.querySelector('[data-field="rate"]')?.value || "0") || 0;
    const pre = q * r;
    let tax = 0;
    for (const it of row.querySelector('[data-field="taxes"]')?.items || []) {
      const pct = Number.parseFloat(it.Percentage ?? "") || 0;
      const amt = (pre * pct) / 100;
      tax += String(it.TaxType || "levied").toLowerCase() === "withholding" ? -amt : amt;
    }
    return { pre, tax, post: pre + tax };
  }
}

if (!customElements.get("lariv-input-invoice-lines")) {
  customElements.define("lariv-input-invoice-lines", LarivInputInvoiceLines);
}

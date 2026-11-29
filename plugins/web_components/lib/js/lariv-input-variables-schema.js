import "./lariv-icon.js";
import "./lariv-input-select.js";
import "./lariv-input-text.js";

const VARIABLE_UNITS = {
  length: ["m", "mm", "cm", "km", "in", "ft", "yd"],
  weight: ["kg", "mg", "g", "t", "oz", "lb"],
  duration: ["s", "min", "h", "d"],
  quantity: ["Number", "Dozen", "Pair", "Gross"],
  decimal: ["None"],
  percent: ["%"],
};

class LarivInputVariablesSchema extends HTMLElement {
  static formAssociated = true;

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
[part="rows"] { display: flex; flex-direction: column; gap: 0.5rem; }
::slotted([data-row]) { display: flex; flex-wrap: wrap; gap: 0.5rem; align-items: flex-end; }
[part="add"] { display: inline-flex; align-items: center; justify-content: center; gap: 0.25rem; margin-top: 0.5rem; height: 2rem; padding-inline: 0.75rem; border-radius: 0.25rem; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 20%, transparent); background: transparent; color: var(--lariv-base-content, #18181b); font: inherit; font-weight: 600; font-size: 0.875rem; cursor: pointer; }
:host-context([data-theme="dark"]) [part="add"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); color: var(--lariv-base-content, #a6adbb); }
[part="add"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #18181b) 10%, transparent); }
</style>
<label part="label"></label>
<div part="rows"><slot></slot></div>
<button part="add" type="button">+ Add variable</button>`;

    this.shadowRoot.querySelector('[part="label"]').textContent = this.getAttribute("label") || "Variables";
    this.shadowRoot.querySelector('[part="add"]').addEventListener("click", () => {
      this.#addRow();
      this.#sync();
    });

    const syncHandler = () => this.#sync();
    this.addEventListener("input", syncHandler);
    this.addEventListener("change", syncHandler);
    this.addEventListener("lariv-selection-changed", syncHandler);

    let schema = {};
    try {
      const parsed = JSON.parse(this.getAttribute("value") || "{}");
      if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) schema = parsed;
    } catch {
      schema = {};
    }

    const entries = Object.entries(schema);
    if (entries.length > 0) {
      for (const [name, def] of entries) {
        this.#addRow(name, def?.type || "decimal", def?.accepted_unit ?? "");
      }
    }
    this.#sync();
  }

  get value() {
    const out = {};
    for (const row of this.querySelectorAll(":scope > [data-row]")) {
      const name = (row.querySelector('[data-field="name"]')?.value || "").trim();
      if (!name) continue;
      const type = (row.querySelector('[data-field="type"]')?.value || "decimal").trim();
      const unit = (row.querySelector('[data-field="unit"]')?.value || "").trim();
      out[name] = { type, accepted_unit: unit === "None" ? "None" : unit };
    }
    return JSON.stringify(out);
  }

  #addRow(name = "", type = "decimal", unit = "") {
    const row = document.createElement("div");
    row.setAttribute("data-row", "");

    const nameInput = document.createElement("lariv-input-text");
    nameInput.setAttribute("data-field", "name");
    nameInput.setAttribute("label", "Name");
    nameInput.setAttribute("placeholder", "e.g. width");
    if (name) nameInput.setAttribute("value", name);
    nameInput.style.flex = "1 1 10rem";
    nameInput.style.minWidth = "0";

    const normType = VARIABLE_UNITS[type] ? type : "decimal";
    const typeSelect = document.createElement("lariv-input-select");
    typeSelect.setAttribute("data-field", "type");
    typeSelect.setAttribute("label", "Type");
    typeSelect.setAttribute("value", normType);
    for (const t of Object.keys(VARIABLE_UNITS)) {
      const opt = document.createElement("option");
      opt.value = t;
      opt.textContent = t.charAt(0).toUpperCase() + t.slice(1);
      if (t === normType) opt.selected = true;
      typeSelect.append(opt);
    }
    typeSelect.style.flex = "0 1 9rem";

    const unitSelect = document.createElement("lariv-input-select");
    unitSelect.setAttribute("data-field", "unit");
    unitSelect.setAttribute("label", "Unit");
    unitSelect.style.flex = "0 1 8rem";

    const populateUnits = (selectedType, preferredUnit) => {
      const units = VARIABLE_UNITS[selectedType] || ["None"];
      const chosen = units.includes(preferredUnit) ? preferredUnit : units[0];
      unitSelect.innerHTML = "";
      for (const u of units) {
        const opt = document.createElement("option");
        opt.value = u;
        opt.textContent = u;
        if (u === chosen) opt.selected = true;
        unitSelect.append(opt);
      }
      unitSelect.setAttribute("value", chosen);
      if ("value" in unitSelect) unitSelect.value = chosen;
    };
    populateUnits(normType, unit);

    typeSelect.addEventListener("lariv-selection-changed", () => {
      populateUnits(typeSelect.value || "decimal", "");
      this.#sync();
    });

    const mkBtn = (iconName, label, onClick) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.setAttribute("aria-label", label);
      btn.style.cssText = "display:inline-flex;align-items:center;justify-content:center;flex:none;width:2.5rem;height:2.5rem;margin-block:0.25rem;padding:0;border-radius:0.25rem;border:1px solid color-mix(in srgb, currentColor 20%, transparent);background:transparent;color:inherit;cursor:pointer;";
      const icon = document.createElement("lariv-icon");
      icon.setAttribute("name", iconName);
      icon.style.cssText = "width:1.25rem;height:1.25rem;";
      btn.append(icon);
      btn.addEventListener("click", onClick);
      return btn;
    };

    const up = mkBtn("arrow-up", "Move variable up", () => {
      if (row.previousElementSibling) {
        row.parentNode.insertBefore(row, row.previousElementSibling);
        this.#sync();
      }
    });
    const down = mkBtn("arrow-down", "Move variable down", () => {
      if (row.nextElementSibling) {
        row.parentNode.insertBefore(row.nextElementSibling, row);
        this.#sync();
      }
    });
    const remove = mkBtn("x", "Remove variable", () => {
      row.remove();
      this.#sync();
    });

    row.append(nameInput, typeSelect, unitSelect, up, down, remove);
    this.appendChild(row);
  }

  #sync() {
    const val = this.value;
    this.internals_.setFormValue(val);
    this.setAttribute("value", val);
  }
}

if (!customElements.get("lariv-input-variables-schema")) {
  customElements.define("lariv-input-variables-schema", LarivInputVariablesSchema);
}

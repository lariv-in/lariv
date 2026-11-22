class LarivInputKeyValue extends HTMLElement {
  static formAssociated = true;

  constructor() {
    super();
    this.internals_ = this.attachInternals();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; }
label[part="label"] { display: block; font-weight: 700; font-size: 0.875rem; margin-bottom: 0.25rem; }
[part="rows"] { display: flex; flex-direction: column; gap: 0.25rem; }
[part="row"] { display: flex; gap: 0.25rem; }
[part="key"], [part="value"] { flex: 1; }
button[part="add"], button[part="remove"] { cursor: pointer; }
</style>
<label part="label"></label>
<div part="rows"></div>
<button part="add" type="button">Add</button>`;

    this.shadowRoot.querySelector('[part="label"]').textContent = this.getAttribute("label") || "";
    let pairs = [];
    try {
      pairs = JSON.parse(this.getAttribute("items") || "[]");
    } catch {
      pairs = [];
    }
    const rows = this.shadowRoot.querySelector('[part="rows"]');
    const sync = () => {
      const obj = {};
      for (const row of rows.querySelectorAll('[part="row"]')) {
        const k = row.querySelector('[part="key"]').value;
        const v = row.querySelector('[part="value"]').value;
        if (k) obj[k] = v;
      }
      this.internals_.setFormValue(JSON.stringify(obj));
      this.setAttribute("value", JSON.stringify(obj));
    };
    const addRow = (key = "", value = "") => {
      const row = document.createElement("div");
      row.setAttribute("part", "row");
      row.innerHTML = `<input part="key" type="text" placeholder="Key"><input part="value" type="text" placeholder="Value"><button part="remove" type="button">Remove</button>`;
      row.querySelector('[part="key"]').value = key;
      row.querySelector('[part="value"]').value = value;
      row.querySelector('[part="key"]').addEventListener("input", sync);
      row.querySelector('[part="value"]').addEventListener("input", sync);
      row.querySelector('[part="remove"]').addEventListener("click", () => {
        row.remove();
        sync();
      });
      rows.appendChild(row);
      sync();
    };
    this.shadowRoot.querySelector('[part="add"]').addEventListener("click", () => addRow());
    if (Array.isArray(pairs) && pairs.length) {
      for (const p of pairs) addRow(p.key ?? p.Key ?? "", p.value ?? p.Value ?? "");
    } else if (pairs && typeof pairs === "object" && !Array.isArray(pairs)) {
      for (const [k, v] of Object.entries(pairs)) addRow(k, String(v));
    } else {
      addRow();
    }
  }

  get value() {
    return this.getAttribute("value") || "{}";
  }
}

customElements.define("lariv-input-key-value", LarivInputKeyValue);

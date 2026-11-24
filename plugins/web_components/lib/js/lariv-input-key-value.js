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
:host { display: block; color: var(--lariv-base-content, #1f2937); font: inherit; font-family: Satoshi, sans-serif; }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }
label[part="label"] { display: flex; flex-direction: column; align-items: flex-start; gap: 0.25rem; font-size: 0.875rem; font-weight: 700; color: color-mix(in srgb, var(--lariv-base-content, #1f2937) 70%, transparent); }
:host-context([data-theme="dark"]) label[part="label"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 70%, transparent); }
[part="rows"] { display: flex; flex-direction: column; gap: 0.25rem; }
[part="row"] { display: flex; gap: 0.25rem; align-items: center; }
[part="control"], [part="key"], [part="value"] { flex: 1; box-sizing: border-box; height: 3rem; padding: 0.75rem; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #1f2937) 20%, transparent); border-radius: 0.5rem; background: var(--lariv-base-100, #fff); color: var(--lariv-base-content, #1f2937); font: inherit; }
:host-context([data-theme="dark"]) [part="control"], :host-context([data-theme="dark"]) [part="key"], :host-context([data-theme="dark"]) [part="value"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); background: var(--lariv-base-100, #1d232a); color: var(--lariv-base-content, #a6adbb); }
[part="key"]:focus, [part="value"]:focus { outline: 2px solid var(--lariv-primary, #570df8); outline-offset: 2px; }
:host-context([data-theme="dark"]) [part="key"]:focus, :host-context([data-theme="dark"]) [part="value"]:focus { outline-color: var(--lariv-primary, #661ae6); }
[part="add"], [part="remove"], [part="clear"] { display: inline-flex; align-items: center; justify-content: center; height: 2rem; padding-inline: 0.75rem; border-radius: 0.5rem; border: 1px solid transparent; background: transparent; color: var(--lariv-base-content, #1f2937); font: inherit; font-weight: 600; font-size: 0.875rem; cursor: pointer; }
:host-context([data-theme="dark"]) [part="add"], :host-context([data-theme="dark"]) [part="remove"], :host-context([data-theme="dark"]) [part="clear"] { color: var(--lariv-base-content, #a6adbb); }
[part="add"]:hover, [part="remove"]:hover, [part="clear"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #1f2937) 10%, transparent); }
:host-context([data-theme="dark"]) [part="add"]:hover, :host-context([data-theme="dark"]) [part="remove"]:hover, :host-context([data-theme="dark"]) [part="clear"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 10%, transparent); }
[part="clear"] { width: 2rem; padding: 0; }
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

if (!customElements.get("lariv-input-key-value")) customElements.define("lariv-input-key-value", LarivInputKeyValue);

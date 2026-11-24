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

class LarivInputStringList extends HTMLElement {
  static formAssociated = true;

  constructor() {
    super();
    this.internals_ = this.attachInternals();
    this.attachShadow({ mode: "open" });
    this.#items = [];
  }

  #items;

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; color: var(--lariv-base-content, #1f2937); font: inherit; font-family: Satoshi, sans-serif; }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }
label[part="label"] { display: flex; flex-direction: column; align-items: flex-start; gap: 0.25rem; font-size: 0.875rem; font-weight: 700; color: color-mix(in srgb, var(--lariv-base-content, #1f2937) 70%, transparent); }
:host-context([data-theme="dark"]) label[part="label"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 70%, transparent); }
[part="list"] { display: flex; flex-direction: column; gap: 0.25rem; }
[part="row"] { display: flex; gap: 0.25rem; align-items: center; }
[part="control"], [part="key"], [part="value"] { flex: 1; box-sizing: border-box; height: 3rem; padding: 0.75rem; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #1f2937) 20%, transparent); border-radius: 0.5rem; background: var(--lariv-base-100, #fff); color: var(--lariv-base-content, #1f2937); font: inherit; }
:host-context([data-theme="dark"]) [part="control"], :host-context([data-theme="dark"]) [part="key"], :host-context([data-theme="dark"]) [part="value"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); background: var(--lariv-base-100, #1d232a); color: var(--lariv-base-content, #a6adbb); }
[part="control"]:focus, [part="key"]:focus, [part="value"]:focus { outline: 2px solid var(--lariv-primary, #570df8); outline-offset: 2px; }
:host-context([data-theme="dark"]) [part="control"]:focus, :host-context([data-theme="dark"]) [part="key"]:focus, :host-context([data-theme="dark"]) [part="value"]:focus { outline-color: var(--lariv-primary, #661ae6); }
[part="add"], [part="remove"], [part="clear"] { display: inline-flex; align-items: center; justify-content: center; height: 2rem; padding-inline: 0.75rem; border-radius: 0.5rem; border: 1px solid transparent; background: transparent; color: var(--lariv-base-content, #1f2937); font: inherit; font-weight: 600; font-size: 0.875rem; cursor: pointer; }
:host-context([data-theme="dark"]) [part="add"], :host-context([data-theme="dark"]) [part="remove"], :host-context([data-theme="dark"]) [part="clear"] { color: var(--lariv-base-content, #a6adbb); }
[part="add"]:hover, [part="remove"]:hover, [part="clear"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #1f2937) 10%, transparent); }
:host-context([data-theme="dark"]) [part="add"]:hover, :host-context([data-theme="dark"]) [part="remove"]:hover, :host-context([data-theme="dark"]) [part="clear"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 10%, transparent); }
[part="clear"] { width: 2rem; padding: 0; }
</style>
<label part="label"></label>
<div part="list"></div>
<button part="add" type="button">Add option</button>`;

    this.shadowRoot.querySelector('[part="label"]').textContent = this.getAttribute("label") || "";
    try {
      this.#items = JSON.parse(this.getAttribute("items") || "[]");
    } catch {
      this.#items = [""];
    }
    if (!this.#items.length) this.#items = [""];
    this.shadowRoot.querySelector('[part="add"]').addEventListener("click", () => {
      this.#items.push("");
      this.#render();
    });
    this.#render();
  }

  get value() {
    return this.#items.filter((s) => s !== "");
  }

  #render() {
    const list = this.shadowRoot.querySelector('[part="list"]');
    list.innerHTML = "";
    this.#items.forEach((item, i) => {
      const row = document.createElement("div");
      row.setAttribute("part", "row");
      const input = document.createElement("input");
      input.setAttribute("part", "control");
      input.type = "text";
      input.value = item;
      input.placeholder = "Option value";
      input.addEventListener("input", () => {
        this.#items[i] = input.value;
        this.#sync();
      });
      const remove = document.createElement("button");
      remove.type = "button";
      remove.setAttribute("part", "remove");
      remove.textContent = "Remove";
      remove.addEventListener("click", () => {
        this.#items.splice(i, 1);
        if (!this.#items.length) this.#items = [""];
        this.#render();
      });
      row.append(input, remove);
      list.appendChild(row);
    });
    this.#sync();
  }

  #sync() {
    const fd = new FormData();
    const name = this.getAttribute("name") || "items";
    for (const v of this.value) fd.append(name, v);
    this.internals_.setFormValue(fd);
  }
}

if (!customElements.get("lariv-input-string-list")) customElements.define("lariv-input-string-list", LarivInputStringList);

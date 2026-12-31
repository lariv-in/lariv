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
:host { display: block; color: var(--lariv-color-0-text); font: inherit; font-family: Satoshi, sans-serif; }
label[part="label"] { display: flex; flex-direction: column; align-items: flex-start; gap: 0.25rem; font-size: 0.875rem; font-weight: 700; color: inherit; }
[part="list"] { display: flex; flex-direction: column; gap: 0.25rem; }
[part="row"] { display: flex; gap: 0.25rem; align-items: center; }
[part="control"], [part="key"], [part="value"] { flex: 1; box-sizing: border-box; height: 3rem; padding: 0.75rem; border: 1px solid var(--lariv-color-3); border-radius: 0.5rem; background: var(--lariv-color-0); color: var(--lariv-color-0-text); font: inherit; }
[part="control"]:focus, [part="key"]:focus, [part="value"]:focus { outline: 2px solid var(--lariv-selection-4); outline-offset: 2px; }
[part="add"], [part="remove"], [part="clear"] { display: inline-flex; align-items: center; justify-content: center; height: 2rem; padding-inline: 0.75rem; border-radius: 0.5rem; border: 1px solid transparent; background: transparent; color: var(--lariv-color-0-text); font: inherit; font-weight: 600; font-size: 0.875rem; cursor: pointer; }
[part="add"]:hover, [part="remove"]:hover, [part="clear"]:hover { background: var(--lariv-color-1); }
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

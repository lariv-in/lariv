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
:host { display: block; }
label[part="label"] { display: block; font-weight: 700; font-size: 0.875rem; margin-bottom: 0.25rem; }
[part="row"] { display: flex; gap: 0.25rem; margin-bottom: 0.25rem; }
[part="control"] { flex: 1; }
button[part="remove"], button[part="add"] { cursor: pointer; }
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

customElements.define("lariv-input-string-list", LarivInputStringList);

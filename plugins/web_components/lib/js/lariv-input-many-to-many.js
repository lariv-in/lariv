import { fetchFragment } from "./lariv-runtime.js";

class LarivInputManyToMany extends HTMLElement {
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
:host { display: block; position: relative; }
label[part="label"] { display: flex; flex-direction: column; gap: 0.25rem; font-weight: 700; font-size: 0.875rem; }
[part="display"] { width: 100%; min-height: 2.5rem; cursor: pointer; display: flex; flex-wrap: wrap; gap: 0.5rem; align-items: center; padding: 0.5rem; border: 1px solid #ccc; border-radius: 0.25rem; }
[part="chip"] { display: flex; align-items: center; gap: 0.25rem; padding: 0.25rem 0.5rem; background: #f3f4f6; border-radius: 0.375rem; }
button[part="remove"] { cursor: pointer; }
[part="placeholder"] { opacity: 0.5; }
</style>
<label part="label">
  <span part="label-text"></span>
  <div part="display"></div>
</label>`;

    this.shadowRoot.querySelector('[part="label-text"]').textContent = this.getAttribute("label") || "";
    try {
      this.#items = JSON.parse(this.getAttribute("items") || "[]");
    } catch {
      this.#items = [];
    }
    this.#render();

    this.shadowRoot.querySelector('[part="display"]').addEventListener("click", (e) => {
      if (e.target.closest('[part="remove"]')) return;
      this.#openPicker();
    });

    this.addEventListener("lariv-toggle", (e) => {
      const { value, display } = e.detail || {};
      const idx = this.#items.findIndex((i) => String(i.Key ?? i.value) === String(value));
      if (idx >= 0) this.#items.splice(idx, 1);
      else this.#items.push({ Key: value, Value: display ?? value });
      this.#render();
      this.dispatchEvent(new CustomEvent("lariv-selection-changed", {
        bubbles: true,
        detail: { name: this.getAttribute("name"), items: this.#items },
      }));
    });
  }

  get value() {
    return this.#items.map((i) => i.Key ?? i.value);
  }

  #render() {
    const display = this.shadowRoot.querySelector('[part="display"]');
    display.innerHTML = "";
    if (!this.#items.length) {
      const ph = document.createElement("span");
      ph.setAttribute("part", "placeholder");
      ph.textContent = this.getAttribute("placeholder") || "";
      display.appendChild(ph);
    } else {
      for (const item of this.#items) {
        const chip = document.createElement("div");
        chip.setAttribute("part", "chip");
        chip.innerHTML = `<span>${item.Value ?? item.display ?? item.Key}</span><button part="remove" type="button" aria-label="Remove">×</button>`;
        chip.querySelector('[part="remove"]').addEventListener("click", (e) => {
          e.stopPropagation();
          this.#items = this.#items.filter((i) => i !== item);
          this.#render();
        });
        display.appendChild(chip);
      }
    }
    const fd = new FormData();
    const name = this.getAttribute("name") || "ids";
    for (const item of this.#items) fd.append(name, item.Key ?? item.value);
    this.internals_.setFormValue(fd);
  }

  async #openPicker() {
    const href = this.getAttribute("href");
    if (!href) return;
    const result = await fetchFragment(href, { method: "GET" });
    if (!result) return;
    for (const node of result.nodes) {
      if (node.nodeType === 1) {
        if (this.id) node.setAttribute("for", this.id);
        document.body.appendChild(node);
      }
    }
  }
}

customElements.define("lariv-input-many-to-many", LarivInputManyToMany);

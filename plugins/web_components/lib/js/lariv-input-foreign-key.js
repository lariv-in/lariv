import { fetchFragment } from "./lariv-runtime.js";

class LarivInputForeignKey extends HTMLElement {
  static formAssociated = true;

  constructor() {
    super();
    this.internals_ = this.attachInternals();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; position: relative; }
label[part="label"] { display: flex; flex-direction: column; gap: 0.25rem; font-weight: 700; font-size: 0.875rem; }
[part="row"] { display: flex; gap: 0.25rem; width: 100%; }
[part="display"] { flex: 1; cursor: pointer; opacity: 0.5; padding: 0.5rem; border: 1px solid #ccc; border-radius: 0.25rem; }
:host([data-has-value]) [part="display"] { opacity: 1; }
button[part="clear"] { cursor: pointer; }
:host(:not([data-has-value])) button[part="clear"] { display: none; }
</style>
<label part="label">
  <span part="label-text"></span>
  <div part="row">
    <div part="display"></div>
    <button part="clear" type="button" aria-label="Clear">×</button>
  </div>
</label>`;

    const value = this.getAttribute("value") || "";
    const display = this.getAttribute("display") || this.getAttribute("placeholder") || "";
    this.shadowRoot.querySelector('[part="label-text"]').textContent = this.getAttribute("label") || "";
    const displayEl = this.shadowRoot.querySelector('[part="display"]');
    displayEl.textContent = display || this.getAttribute("placeholder") || "";
    this.#setValue(value, display);

    displayEl.addEventListener("click", () => this.#openPicker());
    this.shadowRoot.querySelector('[part="clear"]').addEventListener("click", (e) => {
      e.stopPropagation();
      this.#setValue("", "");
    });

    this.addEventListener("lariv-select", (e) => {
      const { value: v, display: d } = e.detail || {};
      this.#setValue(v ?? "", d ?? "");
      this.dispatchEvent(new CustomEvent("lariv-selection-changed", {
        bubbles: true,
        detail: { name: this.getAttribute("name"), value: v, display: d },
      }));
    });
  }

  get value() {
    return this.getAttribute("value") || "";
  }

  #setValue(value, display) {
    if (value) this.setAttribute("value", value);
    else this.removeAttribute("value");
    this.toggleAttribute("data-has-value", !!value);
    const displayEl = this.shadowRoot.querySelector('[part="display"]');
    if (displayEl) displayEl.textContent = display || this.getAttribute("placeholder") || "";
    this.internals_.setFormValue(value || null);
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

customElements.define("lariv-input-foreign-key", LarivInputForeignKey);

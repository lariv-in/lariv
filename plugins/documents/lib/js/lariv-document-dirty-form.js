export class LarivDocumentDirtyForm extends HTMLElement {
  #onChange = () => this.#sync();

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount === 0) {
      this.shadowRoot.innerHTML = `<style>:host { display: block; }</style><slot></slot>`;
      this.shadowRoot.querySelector("slot")?.addEventListener("slotchange", this.#onChange);
    }
    this.addEventListener("input", this.#onChange);
    this.addEventListener("change", this.#onChange);
    queueMicrotask(() => this.#sync());
  }

  disconnectedCallback() {
    this.removeEventListener("input", this.#onChange);
    this.removeEventListener("change", this.#onChange);
  }

  #sync() {
    const saveBtn = this.querySelector("lariv-button-submit");
    if (!saveBtn) return;
    const fields = this.querySelectorAll("[name]");
    let dirty = false;
    for (const el of fields) {
      const saved = el.hasAttribute("data-saved-value")
        ? (el.getAttribute("data-saved-value") ?? "")
        : (el.getAttribute("value") ?? "");
      const current = typeof el.value === "string"
        ? el.value
        : (el.getAttribute("value") ?? "");
      if (current !== saved) {
        dirty = true;
        break;
      }
    }
    if (dirty) {
      saveBtn.removeAttribute("disabled");
    } else {
      saveBtn.setAttribute("disabled", "");
    }
  }
}

if (!customElements.get("lariv-document-dirty-form")) {
  customElements.define("lariv-document-dirty-form", LarivDocumentDirtyForm);
}

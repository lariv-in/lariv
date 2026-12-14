export class LarivDocumentContentEditor extends HTMLElement {
  #wysiwyg = null;
  #source = null;
  #syncing = false;

  #onWysiwygInput = () => {
    if (this.#syncing || !this.#wysiwyg || !this.#source) return;
    this.#syncing = true;
    try {
      const next = this.#wysiwyg.value ?? "";
      if (this.#source.value !== next) {
        this.#source.value = next;
      }
    } finally {
      this.#syncing = false;
    }
  };

  #onSourceInput = () => {
    if (this.#syncing || !this.#wysiwyg || !this.#source) return;
    this.#syncing = true;
    try {
      const next = this.#source.value ?? "";
      if (this.#wysiwyg.value !== next) {
        this.#wysiwyg.value = next;
      }
    } finally {
      this.#syncing = false;
    }
    this.#wysiwyg.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
    this.#wysiwyg.dispatchEvent(new Event("change", { bubbles: true, composed: true }));
  };

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
    this.shadowRoot.innerHTML = `<style>
:host {
  display: block;
  width: 100%;
}
[part="editors"] {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 0.75rem;
}
</style><div part="editors"><slot></slot></div>`;
  }

  connectedCallback() {
    this.#wysiwyg = this.querySelector("lariv-milkdown-crepe, lariv-milkdown");
    this.#source = this.querySelector('lariv-input-code-textarea[language="markdown"]');
    this.#wysiwyg?.addEventListener("input", this.#onWysiwygInput);
    this.#source?.addEventListener("input", this.#onSourceInput);
  }

  disconnectedCallback() {
    this.#wysiwyg?.removeEventListener("input", this.#onWysiwygInput);
    this.#source?.removeEventListener("input", this.#onSourceInput);
    this.#wysiwyg = null;
    this.#source = null;
  }
}

if (!customElements.get("lariv-document-content-editor")) {
  customElements.define("lariv-document-content-editor", LarivDocumentContentEditor);
}

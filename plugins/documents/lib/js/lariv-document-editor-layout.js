const MOBILE_QUERY = "(max-width: 767px)";

export class LarivDocumentEditorLayout extends HTMLElement {
  #mql = null;
  #previewPane = null;
  #defaultSlot = null;

  #onMediaChange = () => {
    this.#syncLayout();
  };

  #onSlotChange = () => {
    this.#syncLayout();
  };

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount === 0) {
      this.shadowRoot.innerHTML = `<style>
:host {
  display: block;
  width: 100%;
  font-family: Satoshi, sans-serif;
}
:host([hidden]) { display: none; }
[part="layout"] {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 1rem;
  align-items: start;
}
[part="editor-pane"] {
  min-width: 0;
}
[part="preview-pane"] {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  position: sticky;
  top: 0.5rem;
  height: calc(100dvh - 8rem);
  min-height: 24rem;
}
[part="preview-pane"][hidden] {
  display: none;
}
[part="preview-label"] {
  font-size: 0.875rem;
  font-weight: 700;
  line-height: 1.5rem;
  color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent);
}
:host-context([data-theme="dark"]) [part="preview-label"] {
  color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent);
}
[part="preview-card"] {
  flex: 1 1 auto;
  min-height: 0;
  display: flex;
  flex-direction: column;
  border-radius: 0.25rem;
  overflow: hidden;
  border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 15%, transparent);
  background: #ffffff;
}
:host-context([data-theme="dark"]) [part="preview-card"] {
  border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent);
}
::slotted([slot="preview"]) {
  flex: 1 1 auto;
  min-height: 0;
  height: 100%;
}
@media (max-width: 767px) {
  [part="layout"] {
    display: block;
  }
  [part="preview-pane"] {
    display: none;
  }
}
</style>
<div part="layout">
  <div part="editor-pane"><slot></slot></div>
  <div part="preview-pane" hidden>
    <div part="preview-label">Preview</div>
    <div part="preview-card"><slot name="preview"></slot></div>
  </div>
</div>`;
      this.#previewPane = this.shadowRoot.querySelector('[part="preview-pane"]');
      this.#defaultSlot = this.shadowRoot.querySelector("slot:not([name])");
      this.#defaultSlot?.addEventListener("slotchange", this.#onSlotChange);
    }

    this.#mql = window.matchMedia(MOBILE_QUERY);
    this.#mql.addEventListener("change", this.#onMediaChange);
    this.#syncLayout();
  }

  disconnectedCallback() {
    this.#mql?.removeEventListener("change", this.#onMediaChange);
    this.#mql = null;
  }

  #syncLayout() {
    const editor = this.querySelector("lariv-milkdown-crepe");
    const preview = this.querySelector("lariv-document-preview-tab");
    const isMobile = this.#mql ? this.#mql.matches : false;

    if (!editor || !preview) {
      if (this.#previewPane) this.#previewPane.hidden = true;
      return;
    }

    if (isMobile) {
      if (this.#previewPane) this.#previewPane.hidden = true;
      if (preview.parentElement !== editor || preview.getAttribute("slot") !== "tab") {
        preview.setAttribute("slot", "tab");
        editor.appendChild(preview);
      }
    } else {
      if (this.#previewPane) this.#previewPane.hidden = false;
      if (preview.parentElement !== this || preview.getAttribute("slot") !== "preview") {
        preview.setAttribute("slot", "preview");
        preview.removeAttribute("hidden");
        this.appendChild(preview);
      } else if (preview.hasAttribute("hidden")) {
        preview.removeAttribute("hidden");
      }
    }
  }
}

if (!customElements.get("lariv-document-editor-layout")) {
  customElements.define("lariv-document-editor-layout", LarivDocumentEditorLayout);
}

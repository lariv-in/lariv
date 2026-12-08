const STYLE = `
:host {
  display: inline-block;
}
button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 0.375rem;
  height: 2rem;
  padding: 0 0.75rem;
  border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 20%, transparent);
  border-radius: 0.375rem;
  background: var(--lariv-base-100, #fff);
  color: var(--lariv-base-content, #18181b);
  font: inherit;
  font-size: 0.8125rem;
  font-weight: 600;
  cursor: pointer;
}
:host-context([data-theme="dark"]) button {
  border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent);
  background: var(--lariv-base-100, #1d232a);
  color: var(--lariv-base-content, #a6adbb);
}
button:hover:not(:disabled) {
  background: color-mix(in srgb, var(--lariv-base-content, #18181b) 6%, transparent);
}
button:disabled {
  opacity: 0.6;
  cursor: wait;
}
`;

export class LarivDocumentPrintButton extends HTMLElement {
  static observedAttributes = ["label", "src", "disabled"];

  #button = null;
  #iframe = null;

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (!this.#button) {
      this.shadowRoot.innerHTML = `<style>${STYLE}</style><button type="button"></button>`;
      this.#button = this.shadowRoot.querySelector("button");
      this.#button.addEventListener("click", () => this.#print());
    }
    this.#sync();
  }

  disconnectedCallback() {
    if (this.#iframe) {
      this.#iframe.remove();
      this.#iframe = null;
    }
  }

  attributeChangedCallback() {
    this.#sync();
  }

  #sync() {
    if (!this.#button) return;
    this.#button.textContent = this.getAttribute("label") || "Export PDF";
    this.#button.disabled = this.hasAttribute("disabled");
  }

  #print() {
    const src = this.getAttribute("src");
    if (!src || !this.#button) return;

    this.#button.disabled = true;
    if (this.#iframe) {
      this.#iframe.remove();
      this.#iframe = null;
    }

    const iframe = document.createElement("iframe");
    iframe.setAttribute("aria-hidden", "true");
    iframe.style.position = "fixed";
    iframe.style.width = "0";
    iframe.style.height = "0";
    iframe.style.border = "0";
    iframe.style.visibility = "hidden";

    const cleanup = () => {
      if (this.#button) {
        this.#button.disabled = this.hasAttribute("disabled");
      }
    };

    iframe.addEventListener(
      "load",
      () => {
        cleanup();
        try {
          iframe.contentWindow?.focus();
          iframe.contentWindow?.print();
        } catch {
          // Ignore cross-origin or browser print cancellation errors.
        }
      },
      { once: true }
    );
    iframe.addEventListener("error", cleanup, { once: true });

    this.#iframe = iframe;
    iframe.src = src;
    document.body.appendChild(iframe);
  }
}

if (!customElements.get("lariv-document-print-button")) {
  customElements.define("lariv-document-print-button", LarivDocumentPrintButton);
}

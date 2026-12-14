import "./lariv-icon.js";

const styles = `
:host {
  display: inline-flex;
  align-items: center;
  vertical-align: middle;
}
[part="anchor"] {
  position: relative;
  display: inline-flex;
  align-items: center;
}
[part="trigger"] {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 0.125rem;
  border: 0;
  border-radius: 9999px;
  background: transparent;
  color: inherit;
  opacity: 0.65;
  cursor: help;
  line-height: 1;
}
[part="trigger"]:hover,
[part="trigger"]:focus-visible {
  opacity: 1;
  outline: 2px solid color-mix(in srgb, var(--lariv-primary, #422ad5) 45%, transparent);
  outline-offset: 1px;
}
[part="trigger"] lariv-icon {
  width: 1rem;
  height: 1rem;
}
[part="tooltip"] {
  position: absolute;
  left: 0;
  top: calc(100% + 0.375rem);
  z-index: 50;
  width: max-content;
  max-width: min(28rem, 80vw);
  padding: 0.5rem 0.75rem;
  border-radius: 0.375rem;
  border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 18%, transparent);
  background: var(--lariv-base-100, #ffffff);
  color: var(--lariv-base-content, #18181b);
  box-shadow: 0 8px 24px color-mix(in srgb, #000000 14%, transparent);
  font-size: 0.75rem;
  font-weight: 400;
  line-height: 1.45;
  white-space: pre-wrap;
  text-align: left;
  user-select: text;
  opacity: 0;
  visibility: hidden;
  pointer-events: none;
  transition: opacity 0.12s ease;
}
:host-context([data-theme="dark"]) [part="tooltip"] {
  border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 22%, transparent);
  background: var(--lariv-base-200, #191e24);
  color: var(--lariv-base-content, #a6adbb);
  box-shadow: 0 8px 24px color-mix(in srgb, #000000 45%, transparent);
}
[part="anchor"]:hover [part="tooltip"],
[part="anchor"]:focus-within [part="tooltip"] {
  opacity: 1;
  visibility: visible;
  pointer-events: auto;
}
`;

export class LarivDocumentInfoTooltip extends HTMLElement {
  static observedAttributes = ["text", "label"];

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
    this.shadowRoot.innerHTML = `<style>${styles}</style><span part="anchor"><button type="button" part="trigger" aria-label="Info"><lariv-icon name="info-circle"></lariv-icon></button><div part="tooltip" role="tooltip"></div></span>`;
    this.#sync();
    const trigger = this.shadowRoot.querySelector('[part="trigger"]');
    trigger?.addEventListener("click", (e) => {
      e.preventDefault();
      e.stopPropagation();
    });
  }

  attributeChangedCallback() {
    this.#sync();
  }

  #sync() {
    const tooltip = this.shadowRoot.querySelector('[part="tooltip"]');
    const trigger = this.shadowRoot.querySelector('[part="trigger"]');
    if (tooltip) {
      tooltip.textContent = this.getAttribute("text") || "";
    }
    if (trigger) {
      const label = this.getAttribute("label") || "Info";
      trigger.setAttribute("aria-label", label);
    }
  }
}

if (!customElements.get("lariv-document-info-tooltip")) {
  customElements.define("lariv-document-info-tooltip", LarivDocumentInfoTooltip);
}

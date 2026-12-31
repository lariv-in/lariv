import "./lariv-icon.js";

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

export class LarivButton extends HTMLElement {
  static buttonType = "button";
  static defaultLabel = "";
  static defaultVariant = "";
  static observedAttributes = ["disabled"];

  iconHTML() {
    const icon = this.getAttribute("icon") || "";
    if (/^[a-z0-9-]+$/.test(icon)) return `<lariv-icon name="${icon}"></lariv-icon>`;
    return `<slot></slot>`;
  }

  buttonHTML() {
    const type = this.constructor.buttonType || "button";
    return `<button part="button" type="${type}">${this.iconHTML()}<span part="label"></span></button>`;
  }

  prepareButton() {}

  onClick(e) {
    if (this.hasAttribute("disabled")) {
      e.preventDefault();
    }
  }

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.constructor.defaultVariant && !this.hasAttribute("variant")) {
      this.setAttribute("variant", this.constructor.defaultVariant);
    }
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; width: 100%; font-family: Satoshi, sans-serif; }
:host([hidden]) { display: none; }
:host([fit]) { width: auto; }
:host([fit]) [part="button"] { width: auto; }
:host([shape="square"]), :host([shape="circle"]) { width: fit-content; flex: none; }
[part="button"] { display: inline-flex; align-items: center; justify-content: center; gap: 0.375rem; width: 100%; height: 2.5rem; padding-inline: 1rem; box-sizing: border-box; border-radius: 0.25rem; border: 1px solid var(--lariv-color-5); font: inherit; font-weight: 600; font-size: 0.875rem; cursor: pointer; text-decoration: none; background: transparent; color: inherit; box-shadow: none; }
[part="button"]:hover { background: var(--lariv-color-5); color: var(--lariv-color-5-text); }
:host([size="sm"]) [part="button"] { height: 2rem; padding-inline: 0.75rem; }
:host([shape="square"]) [part="button"] { width: 2.5rem; padding: 0; }
:host([size="sm"][shape="square"]) [part="button"] { width: 2rem; }
:host([shape="circle"]) [part="button"] { width: 2.5rem; padding: 0; border-radius: 9999px; }
:host([size="sm"][shape="circle"]) [part="button"] { width: 2rem; }
:host([disabled]) [part="button"], [part="button"]:disabled { opacity: 0.5; pointer-events: none; }
:host([variant="primary"]) [part="button"] { background: var(--lariv-selection-4); color: var(--lariv-selection-4-text); border-color: var(--lariv-selection-6); box-shadow: inset 0 0.5px 0 0.5px color-mix(in oklab, var(--lariv-color-0) 6%, transparent), 0 3px 2px -2px var(--lariv-selection-1), 0 4px 3px -2px var(--lariv-selection-1); }
:host([variant="primary"]) [part="button"]:hover { background: var(--lariv-selection-6); color: var(--lariv-selection-6-text); }
:host([variant="neutral"]) [part="button"] { background: var(--lariv-color-16); color: var(--lariv-color-16-text); border-color: transparent; }
:host([variant="neutral"]) [part="button"]:hover { background: var(--lariv-color-18); color: var(--lariv-color-18-text); }
:host([variant="neutral"]) a[part="button"] { background: var(--lariv-color-1); color: var(--lariv-color-0-text); border-color: var(--lariv-color-2); box-shadow: inset 0 0.5px 0 0.5px color-mix(in oklab, var(--lariv-color-0) 6%, transparent), 0 3px 2px -2px var(--lariv-color-1), 0 4px 3px -2px var(--lariv-color-1); }
:host([variant="neutral"]) a[part="button"]:hover { background: var(--lariv-color-2); color: var(--lariv-color-2-text); }
:host([variant="error"]) [part="button"] { background: var(--lariv-danger-4); color: var(--lariv-danger-4-text); border-color: transparent; }
:host([variant="error"]) [part="button"]:hover { background: var(--lariv-danger-6); color: var(--lariv-danger-6-text); }
:host([variant="ghost"]) [part="button"] { justify-content: flex-start; padding-inline: 0.75rem; background: transparent; color: var(--lariv-color-0-text); border-color: transparent; box-shadow: none; }
:host([variant="ghost"]) [part="button"]:hover { background: var(--lariv-color-1); color: var(--lariv-color-1-text); }
:host([variant="outline"]) [part="button"] { background: transparent; color: inherit; text-decoration: underline; border-color: var(--lariv-selection-4); box-shadow: none; }
:host([variant="outline"]) [part="button"]:hover { background: var(--lariv-color-1); color: var(--lariv-color-1-text); }
:host([variant="plain"]) [part="button"] { background: transparent; color: inherit; border-color: var(--lariv-color-5); box-shadow: none; }
:host([variant="plain"]) [part="button"]:hover { background: var(--lariv-color-5); color: var(--lariv-color-5-text); }
[part="label"]:empty { display: none; }
[part="button"]:focus-visible { outline: 2px solid var(--lariv-selection-4); outline-offset: 2px; }
</style>
${this.buttonHTML()}`;
    const label = this.shadowRoot.querySelector('[part="label"]');
    const fallback = this.constructor.defaultLabel ?? "";
    const attrLabel = this.getAttribute("label");
    if (label) {
      if (attrLabel !== null) {
        label.textContent = attrLabel;
      } else if (!this.hasChildNodes() && fallback) {
        label.textContent = fallback;
      }
    }
    const button = this.shadowRoot.querySelector('[part="button"]');
    if (this.hasAttribute("aria-label")) button.setAttribute("aria-label", this.getAttribute("aria-label"));
    if (this.hasAttribute("title")) button.setAttribute("title", this.getAttribute("title"));
    this.prepareButton(button);
    button.disabled = this.hasAttribute("disabled");
    button.addEventListener("click", (e) => this.onClick(e));
  }

  attributeChangedCallback(name) {
    if (name === "disabled") {
      const button = this.shadowRoot?.querySelector('[part="button"]');
      if (button) button.disabled = this.hasAttribute("disabled");
    }
  }
}

if (!customElements.get("lariv-button")) {
  customElements.define("lariv-button", LarivButton);
}

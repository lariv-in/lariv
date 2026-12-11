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

export class LarivButtonSubmit extends HTMLElement {
  static buttonType = "submit";
  static defaultLabel = "Submit";
  static observedAttributes = ["disabled"];

  iconHTML() {
    const icon = this.getAttribute("icon") || "";
    if (/^[a-z0-9-]+$/.test(icon)) return `<lariv-icon name="${icon}"></lariv-icon>`;
    return `<slot></slot>`;
  }

  buttonHTML() {
    const type = this.constructor.buttonType || "submit";
    return `<button part="button" type="${type}">${this.iconHTML()}<span part="label"></span></button>`;
  }

  prepareButton() {}

  onClick(e) {
    if (this.hasAttribute("disabled")) {
      e.preventDefault();
      return;
    }
    const formId = this.getAttribute("form");
    const form = formId ? document.getElementById(formId) : this.closest("lariv-form");
    if (form) {
      e.preventDefault();
      if (typeof form.submitWith === "function") {
        form.submitWith(this);
      } else {
        form.shadowRoot?.querySelector("form")?.requestSubmit();
      }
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
:host([fit]) { width: auto; }
:host([fit]) [part="button"] { width: auto; }
:host([shape="square"]), :host([shape="circle"]) { width: fit-content; flex: none; }
[part="button"] { display: inline-flex; align-items: center; justify-content: center; gap: 0.375rem; width: 100%; height: 2.5rem; padding-inline: 1rem; box-sizing: border-box; border-radius: 0.25rem; border: 1px solid color-mix(in srgb, var(--lariv-primary, #422ad5) 92%, black); font: inherit; font-weight: 600; font-size: 0.875rem; cursor: pointer; text-decoration: none; background: var(--lariv-primary, #422ad5); color: var(--lariv-primary-content, #e0e7ff); box-shadow: inset 0 0.5px 0 0.5px rgb(255 255 255 / 0.06), 0 3px 2px -2px color-mix(in srgb, var(--lariv-primary, #422ad5) 30%, transparent), 0 4px 3px -2px color-mix(in srgb, var(--lariv-primary, #422ad5) 30%, transparent); }
[part="button"]:hover { background: color-mix(in srgb, var(--lariv-primary, #422ad5) 90%, black); }
:host(:not([variant])):host-context([data-theme="dark"]) [part="button"] { background: var(--lariv-primary, #661ae6); }
:host(:not([variant])):host-context([data-theme="dark"]) [part="button"]:hover { background: color-mix(in srgb, var(--lariv-primary, #661ae6) 90%, black); }
:host([size="sm"]) [part="button"] { height: 2rem; padding-inline: 0.75rem; }
:host([shape="square"]) [part="button"] { width: 2.5rem; padding: 0; }
:host([size="sm"][shape="square"]) [part="button"] { width: 2rem; }
:host([shape="circle"]) [part="button"] { width: 2.5rem; padding: 0; border-radius: 9999px; }
:host([size="sm"][shape="circle"]) [part="button"] { width: 2rem; }
:host([disabled]) [part="button"], [part="button"]:disabled { opacity: 0.5; pointer-events: none; }
:host([variant="primary"]) [part="button"] { background: var(--lariv-primary, #422ad5); color: var(--lariv-primary-content, #e0e7ff); border-color: color-mix(in srgb, var(--lariv-primary, #422ad5) 92%, black); }
:host([variant="primary"]):host-context([data-theme="dark"]) [part="button"] { background: var(--lariv-primary, #661ae6); }
:host([variant="primary"]) [part="button"]:hover { background: color-mix(in srgb, var(--lariv-primary, #422ad5) 90%, black); }
:host([variant="primary"]):host-context([data-theme="dark"]) [part="button"]:hover { background: color-mix(in srgb, var(--lariv-primary, #661ae6) 90%, black); }
:host([variant="neutral"]) [part="button"] { background: var(--lariv-neutral, #3d4451); color: var(--lariv-neutral-content, #d7dde4); border-color: transparent; }
:host([variant="neutral"]) [part="button"]:hover { background: color-mix(in srgb, var(--lariv-neutral, #3d4451) 90%, black); }
:host([variant="neutral"]) a[part="button"] { background: var(--lariv-base-200, #f8f8f8); color: var(--lariv-base-content, #18181b); border-color: #e8e8e8; box-shadow: inset 0 0.5px 0 0.5px rgb(255 255 255 / 0.06), 0 3px 2px -2px color-mix(in srgb, var(--lariv-base-200, #f8f8f8) 30%, transparent), 0 4px 3px -2px color-mix(in srgb, var(--lariv-base-200, #f8f8f8) 30%, transparent); }
:host([variant="neutral"]) a[part="button"]:hover { background: color-mix(in srgb, var(--lariv-base-200, #f8f8f8) 90%, black); }
:host([variant="error"]) [part="button"] { background: var(--lariv-error, #f87272); color: var(--lariv-error-content, #fff); border-color: transparent; }
:host([variant="error"]) [part="button"]:hover { background: color-mix(in srgb, var(--lariv-error, #f87272) 90%, black); }
:host([variant="ghost"]) [part="button"] { justify-content: flex-start; padding-inline: 0.75rem; background: transparent; color: var(--lariv-base-content, #1f2937); border-color: transparent; box-shadow: none; }
:host([variant="ghost"]):host-context([data-theme="dark"]) [part="button"] { color: var(--lariv-base-content, #a6adbb); }
:host([variant="ghost"]) [part="button"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #1f2937) 10%, transparent); }
:host([variant="ghost"]):host-context([data-theme="dark"]) [part="button"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 10%, transparent); }
:host([variant="outline"]) [part="button"] { background: transparent; color: var(--lariv-primary, #422ad5); border-color: var(--lariv-primary, #422ad5); box-shadow: none; }
:host([variant="plain"]) [part="button"] { background: var(--lariv-base-100, #fff); color: var(--lariv-base-content, #18181b); border-color: var(--lariv-base-300, #eeeeee); box-shadow: none; }
:host([variant="plain"]):host-context([data-theme="dark"]) [part="button"] { background: var(--lariv-base-100, #1d232a); color: var(--lariv-base-content, #a6adbb); border-color: var(--lariv-base-300, #15191e); }
:host([variant="plain"]) [part="button"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #18181b) 8%, transparent); }
:host([variant="outline"]):host-context([data-theme="dark"]) [part="button"] { color: var(--lariv-primary, #661ae6); border-color: var(--lariv-primary, #661ae6); }
:host([variant="outline"]) [part="button"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #1f2937) 10%, transparent); }
:host([variant="outline"]):host-context([data-theme="dark"]) [part="button"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 10%, transparent); }
[part="label"]:empty { display: none; }
[part="button"]:focus-visible { outline: 2px solid var(--lariv-primary, #422ad5); outline-offset: 2px; }
:host-context([data-theme="dark"]) [part="button"]:focus-visible { outline-color: var(--lariv-primary, #661ae6); }
</style>
${this.buttonHTML()}`;
    const label = this.shadowRoot.querySelector('[part="label"]');
    const fallback = this.constructor.defaultLabel ?? "";
	if (!this.childNodes) {
		label.textContent = fallback;
	}
	if (label && this.getAttribute("label")) {
		label.textContent = this.getAttribute("label")
	}
    const button = this.shadowRoot.querySelector('[part="button"]');
    if (this.hasAttribute("aria-label")) button.setAttribute("aria-label", this.getAttribute("aria-label"));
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

if (!customElements.get("lariv-button-submit")) {
  customElements.define("lariv-button-submit", LarivButtonSubmit);
}

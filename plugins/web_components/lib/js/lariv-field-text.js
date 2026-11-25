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

export class LarivFieldText extends HTMLElement {
  static labelTag = "div";

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  fieldStyle() {
    return `:host { color: var(--lariv-base-content, #1f2937); }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }`;
  }

  decorateLabel() {}

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    const tag = this.constructor.labelTag;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; font-family: Satoshi, sans-serif; }
:host([hidden]) { display: none; }
[part="label"] { display: flex; flex-direction: column; align-items: flex-start; gap: 0.25rem; font-size: 0.875rem; font-weight: 700; padding: 0; color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent); }
:host-context([data-theme="dark"]) [part="label"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent); }
[part="label"]:empty { display: none; }
${this.fieldStyle()}
</style>
<${tag} part="label"></${tag}>
<div part="body"><slot></slot></div>`;

    const label = this.shadowRoot.querySelector('[part="label"]');
    label.textContent = this.getAttribute("label") || "";
    this.decorateLabel(label);
  }
}

if (!customElements.get("lariv-field-text")) customElements.define("lariv-field-text", LarivFieldText);

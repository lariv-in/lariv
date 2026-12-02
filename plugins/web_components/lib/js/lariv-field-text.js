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
  static bodyTag = "div";

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  fieldStyle() {
    return `:host { color: var(--lariv-base-content, #1f2937); }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }`;
  }

  decorateLabel() {}

  decorateBody() {}

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    const tag = this.constructor.labelTag;
    const bodyTag = this.constructor.bodyTag;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; font-family: Satoshi, sans-serif; padding-bottom: 0.5rem; }
:host([hidden]) { display: none; }
[part="label"] { display: flex; flex-direction: column; align-items: flex-start; gap: 0.25rem; font-size: 0.875rem; font-weight: 700; padding: 0; color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent); }
:host-context([data-theme="dark"]) [part="label"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent); }
[part="label"]:empty { display: none; }
${this.fieldStyle()}
</style>
<${tag} part="label"></${tag}>
<${bodyTag} part="body"><slot></slot></${bodyTag}>`;

    const label = this.shadowRoot.querySelector('[part="label"]');
    label.textContent = this.getAttribute("label") || "";
    this.decorateLabel(label);
    const body = this.shadowRoot.querySelector('[part="body"]');
    this.decorateBody(body);
  }
}

if (!customElements.get("lariv-field-text")) customElements.define("lariv-field-text", LarivFieldText);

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

class LarivClientIf extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: contents; font-family: Satoshi, sans-serif; }
:host([hidden]) { display: none; }
</style>
<slot></slot>`;
    const parent = this.closest("lariv-client-data");
    if (parent) this.applyState({ [this.getAttribute("field")]: parent.get?.(this.getAttribute("field")) });
  }

  applyState(state) {
    const field = this.getAttribute("field");
    if (!field) return;
    let ok = !!state[field];
    if (this.hasAttribute("not")) ok = !ok;
    this.toggleAttribute("hidden", !ok);
  }
}

if (!customElements.get("lariv-client-if")) customElements.define("lariv-client-if", LarivClientIf);

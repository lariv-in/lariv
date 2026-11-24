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

class LarivClientMatchIf extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; font-family: Satoshi, sans-serif; }
</style>
<slot></slot>`;
    const parent = this.closest("lariv-client-data");
    if (parent) {
      const field = this.getAttribute("field");
      this.applyState({ [field]: parent.get?.(field) });
    }
  }

  applyState(state) {
    const field = this.getAttribute("field");
    if (!field) return;
    const current = state[field];
    for (const child of this.children) {
      const match = child.getAttribute("match");
      const show = match === String(current);
      child.toggleAttribute("hidden", !show);
    }
  }
}

if (!customElements.get("lariv-client-match-if")) customElements.define("lariv-client-match-if", LarivClientMatchIf);

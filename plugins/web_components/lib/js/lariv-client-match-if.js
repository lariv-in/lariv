class LarivClientMatchIf extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; }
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

customElements.define("lariv-client-match-if", LarivClientMatchIf);

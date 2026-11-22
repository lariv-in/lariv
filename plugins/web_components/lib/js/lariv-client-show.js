class LarivClientShow extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; }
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

customElements.define("lariv-client-show", LarivClientShow);

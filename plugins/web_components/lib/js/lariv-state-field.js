class LarivStateField extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>:host { display: none; }</style>`;
  }
}

customElements.define("lariv-state-field", LarivStateField);

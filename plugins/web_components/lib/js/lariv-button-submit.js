class LarivButtonSubmit extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: inline-block; }
button[part="button"] { cursor: pointer; }
</style>
<button part="button" type="submit"><slot></slot><span part="label"></span></button>`;
    this.shadowRoot.querySelector('[part="label"]').textContent = this.getAttribute("label") || "Submit";
    // Submit events from shadow need to reach the lariv-form host.
    this.shadowRoot.querySelector('[part="button"]').addEventListener("click", (e) => {
      const form = this.closest("lariv-form");
      if (form) {
        e.preventDefault();
        form.shadowRoot?.querySelector("form")?.requestSubmit();
      }
    });
  }
}

customElements.define("lariv-button-submit", LarivButtonSubmit);

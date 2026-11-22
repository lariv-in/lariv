import { fetchFragment } from "./lariv-runtime.js";

class LarivButtonDelete extends HTMLElement {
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
<button part="button" type="button"><slot></slot><span part="label"></span></button>`;
    this.shadowRoot.querySelector('[part="label"]').textContent = this.getAttribute("label") || "Delete";
    this.shadowRoot.querySelector('[part="button"]').addEventListener("click", () => this.#submit());
  }

  async #submit() {
    const action = this.getAttribute("action") || this.getAttribute("href");
    if (!action) return;
    await fetchFragment(action, { method: "DELETE", body: new FormData() });
  }
}

customElements.define("lariv-button-delete", LarivButtonDelete);

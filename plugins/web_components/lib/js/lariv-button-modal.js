import { fetchFragment } from "./lariv-runtime.js";

class LarivButtonModal extends HTMLElement {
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
    const btn = this.shadowRoot.querySelector('[part="button"]');
    this.shadowRoot.querySelector('[part="label"]').textContent = this.getAttribute("label") || "";
    btn.addEventListener("click", () => this.#open());
  }

  async #open() {
    const href = this.getAttribute("href");
    if (!href) return;
    const result = await fetchFragment(href, { method: "GET" });
    if (!result) return;
    for (const node of result.nodes) {
      document.body.appendChild(node);
    }
  }
}

customElements.define("lariv-button-modal", LarivButtonModal);

import { fetchFragment } from "./lariv-runtime.js";

class LarivHtmxPolling extends HTMLElement {
  #timer;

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
    const ms = Number(this.getAttribute("interval") || "2000");
    this.#timer = setInterval(() => this.#tick(), ms);
  }

  disconnectedCallback() {
    if (this.#timer) clearInterval(this.#timer);
  }

  async #tick() {
    const href = this.getAttribute("href");
    if (!href) return;
    const result = await fetchFragment(href, { method: "GET" });
    if (!result) return;
    if (result.nodes.length) this.replaceWith(...result.nodes);
  }
}

customElements.define("lariv-htmx-polling", LarivHtmxPolling);

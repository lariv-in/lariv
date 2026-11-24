import { fetchFragment } from "./lariv-runtime.js";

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


class LarivHtmxPolling extends HTMLElement {
  #timer;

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

if (!customElements.get("lariv-htmx-polling")) customElements.define("lariv-htmx-polling", LarivHtmxPolling);

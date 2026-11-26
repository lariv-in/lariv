import "./lariv-modal.js";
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

/**
 * A sidebar menu entry that looks exactly like <lariv-sidebar-menu-item>, but opens href as a modal
 * instead of navigating. It fetches href and appends the result to the body, the same way
 * <lariv-button-modal> does.
 */
class LarivSidebarMenuModalItem extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; font-family: Satoshi, sans-serif; }
:host([hidden]) { display: none; }
[part="link"] { box-sizing: border-box; width: 100%; margin: 0; border: 0; background: transparent; font: inherit; text-align: left; }
[part="link"] { display: flex; align-items: center; gap: 0.5rem; padding: 6px 12px; border-radius: 0.25rem; color: var(--lariv-base-content, #18181b); font-size: 0.875rem; text-decoration: none; cursor: pointer; }
:host-context([data-theme="dark"]) [part="link"] { color: var(--lariv-base-content, #a6adbb); }
[part="link"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #18181b) 10%, transparent); }
:host-context([data-theme="dark"]) [part="link"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 10%, transparent); }
[part="title"]:empty { display: none; }
:host([active]) [part="link"] { background: #242424; color: #e8e8e8; }
:host([active]):host-context([data-theme="dark"]) [part="link"] { background: #242424; color: #e8e8e8; }
</style>
<button part="link" type="button"><span part="title"></span><slot></slot></button>`;

    const button = this.shadowRoot.querySelector('[part="link"]');
    button.addEventListener("click", () => this.#open());
  }

  async #open() {
    const href = this.getAttribute("href");
    if (!href) return;
    const result = await fetchFragment(href, { method: "GET" });
    if (!result) return;
    for (const node of result.nodes) document.body.appendChild(node);
  }
}

if (!customElements.get("lariv-sidebar-menu-modal-item")) customElements.define("lariv-sidebar-menu-modal-item", LarivSidebarMenuModalItem);

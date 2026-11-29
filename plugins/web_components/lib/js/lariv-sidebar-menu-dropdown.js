import "./lariv-icon.js";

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

class LarivSidebarMenuDropdown extends HTMLElement {
  static observedAttributes = ["open", "title"];

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount === 0) {
      this.shadowRoot.innerHTML = `<style>
:host { display: block; font-family: Satoshi, sans-serif; }
:host([hidden]) { display: none; }
[part="toggle"] { display: flex; align-items: center; justify-content: space-between; gap: 0.5rem; width: 100%; padding: 6px 12px; border: none; border-radius: 0.25rem; background: transparent; color: var(--lariv-base-content, #18181b); font: inherit; font-size: 0.875rem; font-weight: 500; text-align: left; cursor: pointer; }
:host-context([data-theme="dark"]) [part="toggle"] { color: var(--lariv-base-content, #a6adbb); }
[part="toggle"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #18181b) 10%, transparent); }
:host-context([data-theme="dark"]) [part="toggle"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 10%, transparent); }
[part="chevron"] { width: 1rem; height: 1rem; flex: none; transition: transform 0.15s ease; }
:host([open]) [part="chevron"] { transform: rotate(180deg); }
[part="items"] { display: none; flex-direction: column; gap: 0.125rem; padding-inline-start: 0.75rem; margin-top: 0.125rem; }
:host([open]) [part="items"] { display: flex; }
</style>
<button part="toggle" type="button" aria-expanded="false">
  <span part="title"></span>
  <lariv-icon part="chevron" name="chevron-down"></lariv-icon>
</button>
<div part="items"><slot></slot></div>`;

      this.shadowRoot.querySelector('[part="toggle"]').addEventListener("click", () => {
        if (this.hasAttribute("open")) this.removeAttribute("open");
        else this.setAttribute("open", "");
      });
    }
    this.#sync();
  }

  attributeChangedCallback() {
    this.#sync();
  }

  #sync() {
    const titleEl = this.shadowRoot?.querySelector('[part="title"]');
    if (titleEl) titleEl.textContent = this.getAttribute("title") || "";
    const toggle = this.shadowRoot?.querySelector('[part="toggle"]');
    if (toggle) toggle.setAttribute("aria-expanded", this.hasAttribute("open") ? "true" : "false");
  }
}

if (!customElements.get("lariv-sidebar-menu-dropdown")) {
  customElements.define("lariv-sidebar-menu-dropdown", LarivSidebarMenuDropdown);
}

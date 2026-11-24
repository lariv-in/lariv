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

class LarivBreadcrumbsItem extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: inline-flex; align-items: center; min-width: 0; font-family: Satoshi, sans-serif; font-size: 0.875rem; }
:host([hidden]) { display: none; }
[part="separator"] { display: inline-flex; margin-inline: 0.5rem; user-select: none; color: color-mix(in srgb, var(--lariv-base-content, #18181b) 40%, transparent); }
[part="separator"]::before { content: var(--lariv-breadcrumbs-separator, "/"); }
:host-context([data-theme="dark"]) [part="separator"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 40%, transparent); }
:host(:first-child) [part="separator"] { display: none; }
[part="link"] { min-width: 0; color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent); text-decoration: none; overflow-wrap: anywhere; border-radius: 0.25rem; }
:host-context([data-theme="dark"]) [part="link"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent); }
[part="link"]:hover { color: var(--lariv-base-content, #18181b); text-decoration: underline; }
:host-context([data-theme="dark"]) [part="link"]:hover { color: var(--lariv-base-content, #a6adbb); }
[part="link"]:focus-visible { outline: 2px solid var(--lariv-primary, #422ad5); outline-offset: 2px; }
:host-context([data-theme="dark"]) [part="link"]:focus-visible { outline-color: var(--lariv-primary, #661ae6); }
[part="link"][aria-current="page"] { color: var(--lariv-base-content, #18181b); font-weight: 600; }
:host-context([data-theme="dark"]) [part="link"][aria-current="page"] { color: var(--lariv-base-content, #a6adbb); }
</style>
<span part="separator" aria-hidden="true"></span><a part="link"><slot></slot></a>`;

    const link = this.shadowRoot.querySelector('[part="link"]');
    if (link && this.hasAttribute("href")) link.setAttribute("href", this.getAttribute("href"));
    if (link && this.hasAttribute("current")) link.setAttribute("aria-current", "page");
  }
}

if (!customElements.get("lariv-breadcrumbs-item")) customElements.define("lariv-breadcrumbs-item", LarivBreadcrumbsItem);

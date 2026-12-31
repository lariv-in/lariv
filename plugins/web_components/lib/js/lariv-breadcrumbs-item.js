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
[part="separator"] { display: inline-flex; margin-inline: 0.5rem; user-select: none; color: inherit; }
[part="separator"]::before { content: var(--lariv-breadcrumbs-separator, "/"); }
:host(:first-child) [part="separator"] { display: none; }
[part="link"] { min-width: 0; color: inherit; text-decoration: none; overflow-wrap: anywhere; border-radius: 0.25rem; }
[part="link"]:hover { color: var(--lariv-color-0-text); text-decoration: underline; }
[part="link"]:focus-visible { outline: 2px solid var(--lariv-selection-4); outline-offset: 2px; }
[part="link"][aria-current="page"] { color: var(--lariv-color-0-text); font-weight: 600; }
</style>
<span part="separator" aria-hidden="true"></span><a part="link"><slot></slot></a>`;

    const link = this.shadowRoot.querySelector('[part="link"]');
    if (link && this.hasAttribute("href")) link.setAttribute("href", this.getAttribute("href"));
    if (link && this.hasAttribute("current")) link.setAttribute("aria-current", "page");
  }
}

if (!customElements.get("lariv-breadcrumbs-item")) customElements.define("lariv-breadcrumbs-item", LarivBreadcrumbsItem);

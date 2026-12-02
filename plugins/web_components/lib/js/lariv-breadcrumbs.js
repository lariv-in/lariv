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

class LarivBreadcrumbs extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (!this.querySelector('lariv-breadcrumbs-item[href="/dashboard"]')) {
      const item = document.createElement("lariv-breadcrumbs-item");
      item.setAttribute("href", "/dashboard");
      item.textContent = "Dashboard";
      this.prepend(item);
    }
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; min-width: 0; font-family: Satoshi, sans-serif; --lariv-breadcrumbs-separator: "/"; }
:host([hidden]) { display: none; }
[part="list"] { display: flex; flex-wrap: wrap; align-items: center; min-width: 0; }
</style>
<nav part="nav" aria-label="Breadcrumb"><div part="list"><slot></slot></div></nav>`;
  }
}

if (!customElements.get("lariv-breadcrumbs")) customElements.define("lariv-breadcrumbs", LarivBreadcrumbs);

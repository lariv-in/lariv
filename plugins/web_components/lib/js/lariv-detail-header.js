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

class LarivDetailHeader extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem 1rem; width: 100%; box-sizing: border-box; font-family: Satoshi, sans-serif; }
:host([hidden]) { display: none; }
[part="title"] { min-width: 0; font-size: 1.25rem; font-weight: 600; color: var(--lariv-primary, #422ad5); overflow-wrap: anywhere; }
:host-context([data-theme="dark"]) [part="title"] { color: var(--lariv-primary, #661ae6); }
[part="title"]:empty { display: none; }
[part="actions"] { display: flex; flex-wrap: wrap; justify-content: flex-end; align-items: flex-start; gap: 0.5rem; margin-left: auto; }
@media (max-width: 768px) {
  :host { flex-direction: column; align-items: flex-start; }
  [part="actions"] { justify-content: flex-start; margin-left: 0; }
}
</style>
<div part="title"></div>
<div part="actions"><slot name="actions"></slot><slot></slot></div>`;
    const title = this.shadowRoot.querySelector('[part="title"]');
    if (title) title.textContent = this.getAttribute("title") || "";
  }
}

if (!customElements.get("lariv-detail-header")) customElements.define("lariv-detail-header", LarivDetailHeader);

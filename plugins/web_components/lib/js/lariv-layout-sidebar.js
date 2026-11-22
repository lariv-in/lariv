class LarivLayoutSidebar extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; width: 100%; height: 100%; }
[part="layout"] { display: flex; width: 100%; height: 100%; position: relative; }
[part="backdrop"] { display: none; position: absolute; inset: 0; top: 4rem; background: rgba(0,0,0,0.5); z-index: 20; }
:host([data-show-left]) [part="backdrop"] { display: block; }
[part="sidebar"] { flex: none; }
[part="main"] { flex: 1; min-width: 0; }
button[part="menu"] { cursor: pointer; margin-bottom: 0.5rem; }
@media (max-width: 768px) {
  [part="sidebar"] { display: none; position: absolute; z-index: 30; }
  :host([data-show-left]) [part="sidebar"] { display: block; }
}
</style>
<div part="layout">
  <div part="backdrop"></div>
  <aside part="sidebar"><slot name="sidebar"></slot></aside>
  <main part="main">
    <button part="menu" type="button" aria-label="Menu">☰</button>
    <slot name="main"></slot>
    <slot></slot>
  </main>
</div>`;

    const toggle = () => this.toggleAttribute("data-show-left");
    this.shadowRoot.querySelector('[part="menu"]').addEventListener("click", toggle);
    this.shadowRoot.querySelector('[part="backdrop"]').addEventListener("click", () => {
      this.removeAttribute("data-show-left");
    });
  }
}

customElements.define("lariv-layout-sidebar", LarivLayoutSidebar);

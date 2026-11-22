class LarivLayoutTopbar extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
    this.#width = Number(localStorage.getItem("lariv-right-sidebar-width") || "320");
  }

  #width;

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: flex; flex-direction: column; height: 100vh; overflow: hidden; }
[part="topbar"] { flex: none; }
[part="body"] { flex: 1; display: flex; min-height: 0; position: relative; }
[part="main"] { flex: 1; min-width: 0; overflow: auto; }
[part="backdrop"] { display: none; position: absolute; inset: 0; background: rgba(0,0,0,0.4); z-index: 30; }
:host([data-show-right]) [part="backdrop"] { display: block; }
[part="resizer"] { display: none; width: 0.5rem; cursor: col-resize; flex: none; }
:host([data-show-right]) [part="resizer"] { display: flex; }
[part="aside"] { display: none; flex: none; overflow: hidden; border-left: 1px solid #ccc; background: #fff; }
:host([data-show-right]) [part="aside"] { display: flex; flex-direction: column; }
[part="tabs"] { display: flex; gap: 0.25rem; padding: 0.25rem; }
button[part="tab"] { cursor: pointer; }
[part="panels"] { flex: 1; overflow: auto; }
</style>
<header part="topbar"><slot name="topbar"></slot></header>
<div part="body">
  <div part="main"><slot name="main"></slot><slot></slot></div>
  <div part="backdrop"></div>
  <div part="resizer"></div>
  <aside part="aside" style="width: ${this.#width}px">
    <div part="tabs"></div>
    <div part="panels"><slot name="panels"></slot></div>
  </aside>
</div>`;

    const aside = this.shadowRoot.querySelector('[part="aside"]');
    this.shadowRoot.querySelector('[part="backdrop"]').addEventListener("click", () => {
      this.removeAttribute("data-show-right");
    });

    const resizer = this.shadowRoot.querySelector('[part="resizer"]');
    let resizing = false;
    resizer.addEventListener("mousedown", (e) => {
      resizing = true;
      e.preventDefault();
    });
    window.addEventListener("mousemove", (e) => {
      if (!resizing) return;
      this.#width = Math.max(200, Math.min(600, window.innerWidth - e.clientX));
      aside.style.width = this.#width + "px";
    });
    window.addEventListener("mouseup", () => {
      if (!resizing) return;
      resizing = false;
      localStorage.setItem("lariv-right-sidebar-width", String(this.#width));
    });

    this.toggleRight = () => this.toggleAttribute("data-show-right");
  }
}

customElements.define("lariv-layout-topbar", LarivLayoutTopbar);

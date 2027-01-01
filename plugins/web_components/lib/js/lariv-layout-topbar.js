import "./lariv-theme.js";
import "./lariv-runtime.js";

{
  const href = "https://api.fontshare.com/v2/css?f[]=satoshi@400,500,700&display=swap";
  if (!document.querySelector("link[data-lariv-font='satoshi']")) {
    const link = document.createElement("link");
    link.rel = "stylesheet";
    link.href = href;
    link.dataset.larivFont = "satoshi";
    document.head.appendChild(link);
  }
  if (!document.querySelector("style[data-lariv-page]")) {
    const style = document.createElement("style");
    style.dataset.larivPage = "";
    style.textContent = "html, body { margin: 0; min-height: 100%; background-color: var(--lariv-color-0); background-image: var(--lariv-texture-background-image, none); background-size: var(--lariv-texture-background-size, auto); background-repeat: repeat; background-blend-mode: var(--lariv-texture-background-blend, normal); }";
    document.head.appendChild(style);
  }
}

class LarivLayoutTopbar extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
    const savedWidth = Number(localStorage.getItem("lariv-right-sidebar-width") || "320");
    this.#width = Number.isFinite(savedWidth) && savedWidth >= 200 ? savedWidth : 320;
  }

  #width;

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: flex; flex-direction: column; height: 100svh; overflow: hidden; color: var(--lariv-color-0-text); font: inherit; font-family: Satoshi, sans-serif; background: var(--lariv-color-0); }
[part="topbar"] { flex: none; display: flex; align-items: center; justify-content: flex-end; gap: 0.5rem; height: 4rem; box-sizing: border-box; padding-inline: 1rem; background-color: var(--lariv-color-4); background-image: var(--lariv-texture-topbar-image, none); background-size: var(--lariv-texture-topbar-size, auto); background-repeat: repeat; background-blend-mode: var(--lariv-texture-topbar-blend, normal); color: var(--lariv-color-4-text); border-bottom: 1px solid var(--lariv-color-5); }
[part="body"] { flex: 1; display: flex; min-height: 0; position: relative; }
[part="main"] { flex: 1; min-width: 0; min-height: 0; overflow: hidden; display: flex; flex-direction: column; background-color: var(--lariv-color-0); background-image: var(--lariv-texture-background-image, none); background-size: var(--lariv-texture-background-size, auto); background-repeat: repeat; background-blend-mode: var(--lariv-texture-background-blend, normal); color: var(--lariv-color-0-text); }
::slotted([slot="main"]) { flex: 1; min-height: 0; }
[part="resizer"] { display: none; width: 0.5rem; cursor: col-resize; flex: none; }
:host([data-show-right]) [part="resizer"] { display: flex; }
[part="resizer"]:hover { background: var(--lariv-selection-1); }
[part="aside"] { display: none; flex: none; overflow: hidden; background-color: var(--lariv-color-3); background-image: var(--lariv-texture-right-sidebar-image, none); background-size: var(--lariv-texture-right-sidebar-size, auto); background-repeat: repeat; background-blend-mode: var(--lariv-texture-right-sidebar-blend, normal); color: var(--lariv-color-3-text); border-left: 1px solid var(--lariv-color-4); }
:host([data-show-right]) [part="aside"] { display: flex; flex-direction: column; }
[part="tabs"] { display: flex; gap: 0.25rem; padding: 0.25rem; border-bottom: 1px solid var(--lariv-color-4); }
[part="tabs"]:empty { display: none; }
[part="tab"] { width: 2rem; height: 2rem; padding: 0; border-radius: 0.5rem; border: 1px solid transparent; background: transparent; color: inherit; cursor: pointer; }
[part="tab"]:hover { background: var(--lariv-color-4); color: var(--lariv-color-4-text); }
[part="panels"] { flex: 1; overflow: auto; }
@media (max-width: 48rem) {
  :host([data-show-right]) [part="resizer"] { display: none; }
  :host([data-show-right]) [part="main"] { display: none; }
  :host([data-show-right]) [part="aside"] { width: 100% !important; border-left: none; }
}
</style>
<header part="topbar"><slot name="topbar"></slot></header>
<div part="body">
  <div part="main"><slot name="main"></slot><slot></slot></div>
  <div part="resizer"></div>
  <aside part="aside" style="width: ${this.#width}px">
    <div part="tabs"></div>
    <div part="panels"><slot name="panels"></slot></div>
  </aside>
</div>`;

    const aside = this.shadowRoot.querySelector('[part="aside"]');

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

    const panelsSlot = this.shadowRoot.querySelector('slot[name="panels"]');
    const syncRight = () => {
      const hasPanels = panelsSlot.assignedElements().length > 0;
      const wantOpen = localStorage.getItem("lariv-right-sidebar-open") === "true";
      this.toggleAttribute("data-show-right", hasPanels && wantOpen);
    };
    panelsSlot.addEventListener("slotchange", syncRight);
    syncRight();

    this.toggleRight = () => {
      const hasPanels = panelsSlot.assignedElements().length > 0;
      if (!hasPanels) {
        this.removeAttribute("data-show-right");
        return false;
      }
      const open = this.toggleAttribute("data-show-right");
      localStorage.setItem("lariv-right-sidebar-open", open ? "true" : "false");
      return open;
    };
  }
}

if (!customElements.get("lariv-layout-topbar")) customElements.define("lariv-layout-topbar", LarivLayoutTopbar);

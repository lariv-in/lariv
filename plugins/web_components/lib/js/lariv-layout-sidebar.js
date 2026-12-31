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
  if (!document.querySelector("style[data-lariv-sidebar]")) {
    const style = document.createElement("style");
    style.dataset.larivSidebar = "";
    style.textContent = "lariv-layout-sidebar p { margin: 0.25rem 0.75rem; }";
    document.head.appendChild(style);
  }
}

const MOBILE_QUERY = "(max-width: 767px)";

class LarivLayoutSidebar extends HTMLElement {
  #mq;
  #onMq;
  #onSwap;
  #ready = false;

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (!this.#ready) {
      this.#render();
      this.#syncViewport();
      this.#setOpen(!this.hasAttribute("data-mobile"));
      this.#ready = true;
    } else {
      this.#syncViewport();
    }
    this.#watchViewport();
  }

  disconnectedCallback() {
    this.#mq?.removeEventListener("change", this.#onMq);
    this.removeEventListener("htmx:after-swap", this.#onSwap);
    this.#mq = undefined;
    this.#onMq = undefined;
    this.#onSwap = undefined;
  }

  #render() {
    this.shadowRoot.innerHTML = `<style>
:host { display: flex; flex: 1; flex-direction: column; width: 100%; height: 100%; min-height: 0; background: var(--lariv-color-0); color: var(--lariv-color-0-text); font: inherit; font-family: Satoshi, sans-serif; }
[part="layout"] { display: grid; grid-template-columns: 0px minmax(0, 1fr); width: 100%; flex: 1; min-height: 0; height: 100%; position: relative; background: var(--lariv-color-0); transition: grid-template-columns 400ms ease-in; }
:host([data-show-left]:not([data-mobile])) [part="layout"] { grid-template-columns: 250px minmax(0, 1fr); }
:host([data-mobile]) [part="layout"] { grid-template-columns: minmax(0, 1fr); transition: none; }
[part="backdrop"] { display: none; position: absolute; inset: 0; background: color-mix(in oklab, var(--lariv-color-20) 50%, transparent); z-index: 40; }
:host([data-mobile][data-show-left]) [part="backdrop"] { display: block; }
[part="sidebar"] { min-width: 0; overflow: hidden; }
[part="drawer"] { display: flex; flex-direction: column; width: 250px; height: 100%; box-sizing: border-box; overflow: auto; background-color: var(--lariv-color-2); background-image: var(--lariv-texture-left-sidebar-image, none); background-size: var(--lariv-texture-left-sidebar-size, auto); background-repeat: repeat; background-blend-mode: var(--lariv-texture-left-sidebar-blend, normal); color: var(--lariv-color-2-text); border-right: 1px solid var(--lariv-color-3); padding: 0.5rem; }
[part="sidebar-menu"] { flex: none; }
[part="all-apps"] { display: flex; align-items: center; gap: 0.5rem; padding: 0.5rem 0.75rem; margin-top: 0.5rem; border: none; border-radius: 0.375rem; color: inherit; text-decoration: none; font-size: 0.875rem; font-weight: 500; }
[part="all-apps"]:hover { background: var(--lariv-color-3); color: var(--lariv-color-3-text); }
[part="all-apps"] lariv-icon { width: 1rem; height: 1rem; flex: none; }
:host([data-mobile]) [part="sidebar"] { position: absolute; left: 0; top: 0; bottom: 0; z-index: 50; width: 250px; transform: translateX(-100%); transition: transform 300ms ease-in; box-shadow: 0 20px 25px -5px color-mix(in oklab, var(--lariv-color-20) 10%, transparent), 0 8px 10px -6px color-mix(in oklab, var(--lariv-color-20) 10%, transparent); }
:host([data-mobile][data-show-left]) [part="sidebar"] { transform: translateX(0); }
[part="main"] { min-width: 0; min-height: 0; overflow: auto; padding: 1rem; background-color: var(--lariv-color-0); background-image: var(--lariv-texture-background-image, none); background-size: var(--lariv-texture-background-size, auto); background-repeat: repeat; background-blend-mode: var(--lariv-texture-background-blend, normal); }
[part="heading"] { display: flex; align-items: center; gap: 1rem; margin-bottom: 0.5rem; min-width: 0; }
[part="crumbs"] { flex: 1; min-width: 0; overflow: hidden; font-size: 0.875rem; color: var(--lariv-color-0-text); }
[part="menu"] { display: inline-flex; align-items: center; justify-content: center; flex: none; width: 2rem; height: 2rem; padding: 0; border-radius: 0.25rem; border: 1px solid var(--lariv-color-2); background: var(--lariv-color-1); color: var(--lariv-color-0-text); cursor: pointer; }
[part="menu"]:hover { background: var(--lariv-color-2); }
</style>
<div part="layout">
  <div part="backdrop"></div>
  <aside part="sidebar"><div part="drawer"><div part="sidebar-menu"><slot name="sidebar"></slot><a part="all-apps" href="/dashboard"><lariv-icon name="layout-grid"></lariv-icon><span>All Apps</span></a></div></div></aside>
  <main part="main">
    <div part="heading">
      <button part="menu" type="button" aria-label="Menu" aria-expanded="false"><lariv-icon name="menu-2"></lariv-icon></button>
      <div part="crumbs"><slot name="crumbs"></slot></div>
    </div>
    <slot name="main"></slot>
    <slot></slot>
  </main>
</div>`;

    this.shadowRoot.querySelector('[part="menu"]').addEventListener("click", () => this.#toggle());
    this.shadowRoot.querySelector('[part="backdrop"]').addEventListener("click", () => this.#close());
  }

  #watchViewport() {
    this.#mq?.removeEventListener("change", this.#onMq);
    this.removeEventListener("htmx:after-swap", this.#onSwap);
    this.#mq = window.matchMedia(MOBILE_QUERY);
    this.#onMq = () => {
      this.#syncViewport();
      this.#setOpen(!this.hasAttribute("data-mobile"));
    };
    this.#onSwap = (event) => {
      this.#syncViewport();
      const id = event.detail?.target?.id;
      if (this.hasAttribute("data-mobile") && (id === "main-content" || id === "app-layout")) {
        this.#setOpen(false);
      }
    };
    this.#mq.addEventListener("change", this.#onMq);
    this.addEventListener("htmx:after-swap", this.#onSwap);
  }

  #syncViewport() {
    if (window.matchMedia(MOBILE_QUERY).matches) this.setAttribute("data-mobile", "");
    else this.removeAttribute("data-mobile");
  }

  #setOpen(open) {
    if (open) this.setAttribute("data-show-left", "");
    else this.removeAttribute("data-show-left");
    const button = this.shadowRoot.querySelector('[part="menu"]');
    if (button) button.setAttribute("aria-expanded", open ? "true" : "false");
  }

  #toggle() {
    this.#syncViewport();
    this.#setOpen(!this.hasAttribute("data-show-left"));
  }

  #close() {
    this.#syncViewport();
    if (this.hasAttribute("data-mobile")) this.#setOpen(false);
  }
}

if (!customElements.get("lariv-layout-sidebar")) customElements.define("lariv-layout-sidebar", LarivLayoutSidebar);

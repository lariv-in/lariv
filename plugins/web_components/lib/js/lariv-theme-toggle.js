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

class LarivThemeToggle extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (localStorage.getItem("lariv-theme") === "dark") {
      document.documentElement.dataset.theme = "dark";
    }
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: inline-block; font-family: Satoshi, sans-serif; }
button { display: inline-flex; align-items: center; justify-content: center; width: 2rem; height: 2rem; padding: 0; border-radius: 0.25rem; border: 1px solid transparent; background: transparent; color: var(--lariv-base-content, #18181b); cursor: pointer; }
button:hover { background: color-mix(in srgb, var(--lariv-base-content, #18181b) 8%, transparent); }
:host-context([data-theme="dark"]) button { color: var(--lariv-base-content, #a6adbb); }
</style>
<button type="button" aria-label="Theme"><lariv-icon name="sun"></lariv-icon></button>`;
    this.shadowRoot.querySelector("button").addEventListener("click", () => {
      const dark = document.documentElement.dataset.theme === "dark";
      if (dark) delete document.documentElement.dataset.theme;
      else document.documentElement.dataset.theme = "dark";
      localStorage.setItem("lariv-theme", dark ? "" : "dark");
    });
  }
}

if (!customElements.get("lariv-theme-toggle")) customElements.define("lariv-theme-toggle", LarivThemeToggle);

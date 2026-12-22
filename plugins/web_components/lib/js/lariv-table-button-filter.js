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

class LarivTableButtonFilter extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: inline-block; position: relative; flex: none; font-family: Satoshi, sans-serif; }
[part="menu"] { position: relative; }
[part="button"] { display: inline-flex; align-items: center; justify-content: center; width: 2rem; height: 2rem; padding: 0; list-style: none; cursor: pointer; border-radius: 0.25rem; border: 1px solid color-mix(in srgb, var(--lariv-primary, #422ad5) 92%, black); background: var(--lariv-primary, #422ad5); color: var(--lariv-primary-content, #e0e7ff); }
:host-context([data-theme="dark"]) [part="button"] { background: var(--lariv-primary, #661ae6); border-color: var(--lariv-primary, #661ae6); }
[part="button"]::-webkit-details-marker { display: none; }
[part="button"]::marker { content: ""; }
[part="button"]:hover { background: color-mix(in srgb, var(--lariv-primary, #422ad5) 90%, black); }
[part="panel"] { display: none; position: fixed; z-index: 50; flex-direction: column; align-items: stretch; gap: 0.75rem; width: min(36rem, calc(100vw - 2rem)); box-sizing: border-box; background: var(--lariv-base-100, #fff); border: 1px solid var(--lariv-base-300, #eeeeee); border-radius: 0.5rem; padding: 1rem; box-shadow: 0 20px 25px -5px rgb(0 0 0 / 0.1), 0 8px 10px -6px rgb(0 0 0 / 0.1); }
[part="menu"][open] [part="panel"] { display: flex; }
:host-context([data-theme="dark"]) [part="panel"] { background: var(--lariv-base-100, #1d232a); border-color: var(--lariv-base-300, #15191e); color: var(--lariv-base-content, #a6adbb); }
[part="bar"] { display: flex; gap: 0.5rem; align-items: center; }
</style>
<details part="menu">
  <summary part="button" aria-label="Filter"><lariv-icon name="filter"></lariv-icon></summary>
  <div part="panel">
    <slot name="fields"></slot>
    <div part="bar"><slot name="buttons"></slot></div>
  </div>
</details>`;
    const details = this.shadowRoot.querySelector('[part="menu"]');
    const panel = this.shadowRoot.querySelector('[part="panel"]');
    const place = () => {
      const button = this.shadowRoot.querySelector('[part="button"]');
      const rect = button.getBoundingClientRect();
      const left = Math.min(rect.right - panel.offsetWidth, window.innerWidth - panel.offsetWidth - 8);
      panel.style.top = `${Math.round(rect.bottom + 8)}px`;
      panel.style.left = `${Math.round(Math.max(8, left))}px`;
      panel.style.right = "auto";
    };
    details.addEventListener("toggle", () => {
      if (details.open) place();
    });
    document.addEventListener("click", (e) => {
      if (!this.contains(e.target) && !e.target.closest?.("lariv-modal")) {
        details.removeAttribute("open");
      }
    });
  }
}

if (!customElements.get("lariv-table-button-filter")) customElements.define("lariv-table-button-filter", LarivTableButtonFilter);

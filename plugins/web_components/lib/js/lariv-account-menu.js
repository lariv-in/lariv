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

class LarivAccountMenu extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    const name = this.getAttribute("name") || "";
    const initial = name.trim().charAt(0).toUpperCase() || "?";
    this.shadowRoot.innerHTML = `<style>
:host { display: inline-block; font-family: Satoshi, sans-serif; }
[part="menu"] { position: relative; }
[part="button"] { display: inline-flex; align-items: center; justify-content: center; box-sizing: border-box; width: 2rem; height: 2rem; padding: 0; border-radius: 9999px; border: 1px solid var(--lariv-base-300, #eeeeee); background: var(--lariv-base-200, #f8f8f8); color: var(--lariv-base-content, #18181b); font: inherit; font-size: 0.875rem; font-weight: 600; list-style: none; cursor: pointer; }
:host-context([data-theme="dark"]) [part="button"] { border-color: var(--lariv-base-300, #15191e); background: var(--lariv-base-100, #1d232a); color: var(--lariv-base-content, #a6adbb); }
[part="button"]::-webkit-details-marker { display: none; }
[part="button"]::marker { content: ""; }
[part="panel"] { display: none; position: fixed; z-index: 60; width: 20rem; max-width: calc(100vw - 2rem); box-sizing: border-box; flex-direction: column; gap: 0.75rem; padding: 1rem; background: var(--lariv-base-100, #fff); border: 1px solid var(--lariv-base-300, #eeeeee); border-radius: 0.5rem; box-shadow: 0 20px 25px -5px rgb(0 0 0 / 0.1), 0 8px 10px -6px rgb(0 0 0 / 0.1); }
[part="menu"][open] [part="panel"] { display: flex; }
:host-context([data-theme="dark"]) [part="panel"] { background: var(--lariv-base-100, #1d232a); border-color: var(--lariv-base-300, #15191e); color: var(--lariv-base-content, #a6adbb); }
[part="name"] { font-size: 1.125rem; font-weight: 700; }
[part="links"] { display: flex; flex-direction: column; gap: 0.5rem; margin-top: 0.25rem; padding-top: 0.75rem; border-top: 1px solid var(--lariv-base-300, #eeeeee); }
:host-context([data-theme="dark"]) [part="links"] { border-top-color: var(--lariv-base-300, #15191e); }
::slotted(a) { display: flex; align-items: center; box-sizing: border-box; min-height: 2.5rem; padding: 0 0.75rem; border-radius: 0.25rem; border: 1px solid var(--lariv-base-300, #eeeeee); color: inherit; text-decoration: none; font-weight: 600; }
::slotted(a):hover { background: color-mix(in srgb, var(--lariv-base-content, #18181b) 8%, transparent); }
::slotted(lariv-form) { width: 100%; }
::slotted([slot="extra"]) { display: block; min-width: 0; max-width: 100%; }
</style>
<details part="menu">
  <summary part="button"><span part="avatar"></span></summary>
  <div part="panel">
    <div part="name"></div>
    <slot name="extra"></slot>
    <div part="links"><slot name="links"></slot></div>
  </div>
</details>`;
    const button = this.shadowRoot.querySelector('[part="button"]');
    button.setAttribute("aria-label", name || "Account");
    this.shadowRoot.querySelector('[part="avatar"]').textContent = initial;
    this.shadowRoot.querySelector('[part="name"]').textContent = name;
    const details = this.shadowRoot.querySelector('[part="menu"]');
    const panel = this.shadowRoot.querySelector('[part="panel"]');
    details.addEventListener("toggle", () => {
      if (!details.open) return;
      const rect = this.shadowRoot.querySelector('[part="button"]').getBoundingClientRect();
      panel.style.top = `${Math.round(rect.bottom + 8)}px`;
      panel.style.right = "1rem";
    });
    document.addEventListener("click", (e) => {
      if (!this.contains(e.target) && !e.target.closest?.("lariv-modal")) {
        details.removeAttribute("open");
      }
    });
  }
}

if (!customElements.get("lariv-account-menu")) customElements.define("lariv-account-menu", LarivAccountMenu);

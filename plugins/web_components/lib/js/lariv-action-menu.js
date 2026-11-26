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

/**
 * An icon button that opens a vertical menu of its slotted children, such as a group of
 * <lariv-selection-action> buttons. Pick an item and the menu closes.
 *
 * label is the accessible name and tooltip; icon is the lariv-icon name shown on the trigger.
 */
class LarivActionMenu extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    // lariv-icon reads its name once, when it connects, so the name must be in the markup.
    const iconName = this.getAttribute("icon") || "";
    const iconHTML = /^[a-z0-9-]+$/.test(iconName) ? `<lariv-icon name="${iconName}"></lariv-icon>` : "";
    this.shadowRoot.innerHTML = `<style>
:host { display: inline-block; position: relative; flex: none; font-family: Satoshi, sans-serif; }
[part="menu"] { position: relative; }
[part="button"] { display: inline-flex; align-items: center; justify-content: center; box-sizing: border-box; width: 2rem; height: 2rem; padding: 0; list-style: none; cursor: pointer; border-radius: 0.25rem; border: 1px solid var(--lariv-base-300, #eeeeee); background: var(--lariv-base-100, #fff); color: var(--lariv-base-content, #18181b); }
:host-context([data-theme="dark"]) [part="button"] { border-color: var(--lariv-base-300, #15191e); background: var(--lariv-base-100, #1d232a); color: var(--lariv-base-content, #a6adbb); }
[part="button"]::-webkit-details-marker { display: none; }
[part="button"]::marker { content: ""; }
[part="button"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #18181b) 8%, transparent); }
[part="panel"] { display: none; position: fixed; z-index: 50; width: 12rem; box-sizing: border-box; flex-direction: column; gap: 0.25rem; background: var(--lariv-base-100, #fff); border: 1px solid var(--lariv-base-300, #eeeeee); border-radius: 0.5rem; padding: 0.375rem; box-shadow: 0 20px 25px -5px rgb(0 0 0 / 0.1), 0 8px 10px -6px rgb(0 0 0 / 0.1); }
[part="menu"][open] [part="panel"] { display: flex; }
:host-context([data-theme="dark"]) [part="panel"] { background: var(--lariv-base-100, #1d232a); border-color: var(--lariv-base-300, #15191e); color: var(--lariv-base-content, #a6adbb); }
::slotted(*) { display: block; width: 100%; }
</style>
<details part="menu">
  <summary part="button">${iconHTML}</summary>
  <div part="panel"><slot></slot></div>
</details>`;

    const label = this.getAttribute("label") || "";
    const button = this.shadowRoot.querySelector('[part="button"]');
    button.setAttribute("aria-label", label);
    button.setAttribute("title", label);
    const details = this.shadowRoot.querySelector('[part="menu"]');
    const panel = this.shadowRoot.querySelector('[part="panel"]');
    details.addEventListener("toggle", () => {
      if (!details.open) return;
      // Anchor the panel's right edge to the button's right edge, so it opens leftward from the trigger.
      // Clamp it so the panel stays inside the viewport.
      const rect = button.getBoundingClientRect();
      const width = panel.offsetWidth;
      const left = Math.min(rect.right - width, window.innerWidth - width - 8);
      panel.style.top = `${Math.round(rect.bottom + 8)}px`;
      panel.style.left = `${Math.round(Math.max(8, left))}px`;
    });
    // Picking an item closes the menu. The item's own click still runs.
    this.addEventListener("click", (e) => {
      if (e.target.closest?.("lariv-selection-action, lariv-button-submit, lariv-button-modal, a")) {
        details.removeAttribute("open");
      }
    });
    document.addEventListener("click", (e) => {
      if (!this.contains(e.target) && !e.target.closest?.("lariv-modal")) {
        details.removeAttribute("open");
      }
    });
  }
}

if (!customElements.get("lariv-action-menu")) customElements.define("lariv-action-menu", LarivActionMenu);

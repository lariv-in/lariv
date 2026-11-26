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

class LarivTableRow extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    document.addEventListener("lariv-selection-changed", this.#onSelectionChanged);
    if (this.shadowRoot.childElementCount > 0) return;
    this.addEventListener("dblclick", (e) => {
      // Multi-select rows use a single click to select, so a double click opens the row's detail page.
      if (!this.hasAttribute("multi") || this.hasAttribute("header")) return;
      if (e.target.closest("button, input, select, textarea, summary")) return;
      const href = this.getAttribute("href") || this.querySelector("a[href]:not([data-lariv-sort])")?.getAttribute("href");
      if (href) location.assign(href);
    });
    this.shadowRoot.innerHTML = `<style>
:host { display: flex; font-family: Satoshi, sans-serif; border-bottom: 1px solid var(--lariv-base-300, #eeeeee); }
:host-context([data-theme="dark"]) { border-bottom-color: var(--lariv-base-300, #15191e); }
:host([data-selected]) [part="row"] { background: #16a34a; color: #fff; }
[part="row"] { display: flex; width: 100%; min-width: 0; cursor: pointer; }
:host([multi]) [part="row"] { user-select: none; }
:host(:not([header])) [part="row"]:hover { background: var(--lariv-base-200, #f2f2f2); }
:host(:not([header])):host-context([data-theme="dark"]) [part="row"]:hover { background: var(--lariv-base-200, #191e24); }
:host([data-selected]) [part="row"]:hover { background: #15803d; }
:host([header]) [part="row"] { cursor: default; }
:host([header]) ::slotted(*:hover) { background: var(--lariv-base-200, #f2f2f2); cursor: pointer; }
:host([header]):host-context([data-theme="dark"]) ::slotted(*:hover) { background: var(--lariv-base-200, #191e24); }
::slotted(*) { flex: 1 1 0; min-width: 0; box-sizing: border-box; padding: 12px 16px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 0.875rem; }
::slotted([hidden]) { display: none; }
::slotted(a) { color: var(--lariv-primary, #422ad5); text-decoration: none; }
:host-context([data-theme="dark"]) ::slotted(a) { color: var(--lariv-primary, #661ae6); }
::slotted(a:hover) { text-decoration: underline; }
:host([data-selected]) ::slotted(a) { color: inherit; }
:host([header]) ::slotted(*) { font-weight: 700; color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent); }
:host([header]) ::slotted(a) { display: inline-flex; align-items: center; gap: 0.35rem; font-weight: 700; color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent); text-decoration: none; }
:host([header]):host-context([data-theme="dark"]) ::slotted(*),
:host([header]):host-context([data-theme="dark"]) ::slotted(a) { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent); }
</style>
<div part="row"><slot></slot></div>`;

    this.addEventListener("click", (e) => {
      if (this.hasAttribute("header")) return;
      if (e.target.closest("button, input, select, textarea, summary")) return;
      const multi = this.hasAttribute("multi");
      // A link in a multi-select row opens its page. It must not toggle the row.
      if (multi && e.target.closest("a[href]")) return;
      const forId = this.getAttribute("for");
      const value = this.getAttribute("value");
      const display = this.getAttribute("display") || this.textContent.trim();
      const target = forId ? document.getElementById(forId) : null;
      if (target) {
        target.dispatchEvent(new CustomEvent(multi ? "lariv-toggle" : "lariv-select", {
          bubbles: true,
          detail: { value, display, name: target.getAttribute("name") },
        }));
      }
      if (multi) {
        // With a selection, lariv-selection-changed sets data-selected from the selection's state.
        // Toggling here as well would undo that change. Toggle locally only when no selection holds the row.
        if (!target) this.toggleAttribute("data-selected");
        return;
      }
      this.closest("lariv-modal")?.remove();
      document.querySelector("lariv-modal")?.remove();
      const href = this.getAttribute("href") || this.querySelector("a[href]:not([data-lariv-sort])")?.getAttribute("href") || "";
      if (!href || e.target.closest("a[href]")) return;
      location.assign(href);
    });

  }

  disconnectedCallback() {
    document.removeEventListener("lariv-selection-changed", this.#onSelectionChanged);
  }

  #onSelectionChanged = (e) => {
    const name = this.getAttribute("selection-name") || this.getAttribute("for");
    if (!name || e.detail?.name !== name) return;
    const items = e.detail.items;
    if (items) {
      const selected = items.some((i) => String(i.Key ?? i.value) === String(this.getAttribute("value")));
      this.toggleAttribute("data-selected", selected);
    }
  };
}

if (!customElements.get("lariv-table-row")) customElements.define("lariv-table-row", LarivTableRow);

import "./lariv-icon.js";
import { navigateTo } from "./lariv-runtime.js";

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

const CUSTOM_BUTTON_SELECTOR = [
  "lariv-button-clear",
  "lariv-button-delete",
  "lariv-button-download",
  "lariv-button-link",
  "lariv-button-modal",
  "lariv-button-modal-form",
  "lariv-button-post",
  "lariv-button-submit",
  "lariv-selection-action",
].join(", ");

function isInteractiveTarget(target) {
  return Boolean(
    target?.closest("button, input, select, textarea, summary, a[href]") ||
      target?.closest(CUSTOM_BUTTON_SELECTOR)
  );
}

class LarivTableRow extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    document.addEventListener("lariv-selection-changed", this.#onSelectionChanged);
    this.#syncInitialSelection();
    if (this.shadowRoot.childElementCount > 0) return;
    this.addEventListener("dblclick", (e) => {
      // Multi-select rows use a single click to select, so a double click opens the row's detail page.
      if (!this.hasAttribute("multi") || this.hasAttribute("header")) return;
      if (isInteractiveTarget(e.target)) return;
      const rowLink = this.#rowLink();
      if (rowLink) {
        rowLink.click();
        return;
      }
      const href = this.getAttribute("href");
      if (href) navigateTo(href);
    });
    this.shadowRoot.innerHTML = `<style>
:host { display: flex; font-family: Satoshi, sans-serif; border-bottom: 1px solid var(--lariv-base-300, #eeeeee); }
:host(:not([card])) { min-width: 100%; width: max-content; }
:host-context([data-theme="dark"]) { border-bottom-color: var(--lariv-base-300, #15191e); }
:host([data-selected]) [part="row"] { background: #16a34a; color: #fff; }
[part="row"] { display: flex; width: 100%; min-width: 0; cursor: pointer; }
:host([multi]) [part="row"] { user-select: none; }
:host(:not([header]):not([static]):not([data-selected])) [part="row"]:hover { background: var(--lariv-base-200, #f2f2f2); }
:host(:not([header]):not([static]):not([data-selected])):host-context([data-theme="dark"]) [part="row"]:hover { background: var(--lariv-base-200, #191e24); }
:host([data-context-active]:not([data-selected])) [part="row"] { background: var(--lariv-base-200, #f2f2f2); }
:host([data-context-active]:not([data-selected])):host-context([data-theme="dark"]) [part="row"] { background: var(--lariv-base-200, #191e24); }
:host([data-selected]) [part="row"]:hover { background: #15803d; }
:host([header]) [part="row"], :host([static]) [part="row"] { cursor: default; }
:host([header]) ::slotted(*:hover) { background: var(--lariv-base-200, #f2f2f2); cursor: pointer; }
:host([header]):host-context([data-theme="dark"]) ::slotted(*:hover) { background: var(--lariv-base-200, #191e24); }
::slotted(*) { flex: 1 0 8rem; width: 8rem; min-width: 8rem; box-sizing: border-box; padding: 12px 16px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 0.875rem; }
::slotted([hidden]) { display: none !important; }
::slotted(a) { color: var(--lariv-primary, #422ad5); text-decoration: none; }
:host-context([data-theme="dark"]) ::slotted(a) { color: #a78bfa; }
::slotted(a:hover) { text-decoration: underline; }
:host([data-selected]) ::slotted(a) { color: inherit; }
:host([header]) ::slotted(*) { font-weight: 700; color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent); }
:host([header]) ::slotted(a) { display: inline-flex; align-items: center; gap: 0.35rem; font-weight: 700; color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent); text-decoration: none; }
:host([header]):host-context([data-theme="dark"]) ::slotted(*),
:host([header]):host-context([data-theme="dark"]) ::slotted(a) { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent); }
:host([card]) { display: block; max-width: min(100%, 24rem); overflow: hidden; border: 1px solid var(--lariv-base-300, #e5e6e6); border-radius: 0.5rem; background: var(--lariv-base-100, #fff); color: var(--lariv-base-content, #18181b); }
:host([card]):host-context([data-theme="dark"]) { border-color: var(--lariv-base-300, #15191e); background: var(--lariv-base-100, #1d232a); color: var(--lariv-base-content, #a6adbb); }
:host([card]) [part="row"] { display: grid; grid-template-columns: minmax(0, 1fr); box-sizing: border-box; gap: 0.5rem; padding: 1rem; }
:host([card]) ::slotted(*) { flex: none; width: auto; min-width: 0; padding: 0; white-space: normal; }
</style>
<div part="row"><slot></slot></div>`;

    this.addEventListener("click", (e) => {
      // A static row only displays data: clicking it does nothing, so it cannot close an enclosing modal.
      if (this.hasAttribute("header") || this.hasAttribute("static")) return;
      if (isInteractiveTarget(e.target)) return;
      const multi = this.hasAttribute("multi");
      const forId = this.#forId();
      const value = this.getAttribute("value");
      const display = this.getAttribute("display") || this.textContent.trim();
      const target = forId ? document.getElementById(forId) : null;
      if (target) {
        const detail = { value, display, name: target.getAttribute("name") };
        for (const [attr, key] of [
          ["color", "color"],
          ["percentage", "percentage"],
          ["tax-type", "tax_type"],
        ]) {
          const attrVal = this.getAttribute(attr);
          if (attrVal) detail[key] = attrVal;
        }
        for (const [attr, key] of [
          ["hsn-code", "hsn_code"],
          ["sales-price", "sales_price"],
          ["sales-price-formula", "sales_price_formula"],
          ["variables", "variables"],
          ["remarks", "remarks"],
          ["qty-unit", "qty_unit"],
          ["qty-type", "qty_type"],
        ]) {
          const attrVal = this.getAttribute(attr);
          if (attrVal != null) detail[key] = attrVal;
        }
        target.dispatchEvent(new CustomEvent(multi ? "lariv-toggle" : "lariv-select", {
          bubbles: true,
          detail,
        }));
      }
      if (multi) {
        // With a selection, lariv-selection-changed sets data-selected from the selection's state.
        // Toggling here as well would undo that change. Toggle locally only when no selection holds the row.
        if (!target) this.toggleAttribute("data-selected");
        return;
      }
      if (forId) {
        this.closest("lariv-modal")?.remove();
        return;
      }
      const rowLink = this.#rowLink();
      if (rowLink?.hasAttribute("data-lariv-reload")) {
        rowLink.click();
        return;
      }
      const href = this.getAttribute("href") || "";
      if (href && (this.hasAttribute("data-lariv-reload") || (this.closest("lariv-modal")?.hasAttribute("for") && !this.hasAttribute("value")))) {
        this.closest("lariv-table")?.dispatchEvent(new CustomEvent("lariv-table-reload", { detail: { href } }));
        return;
      }
      this.closest("lariv-modal")?.remove();
      if (rowLink) {
        rowLink.click();
        return;
      }
      if (href) navigateTo(href);
    });

  }

  disconnectedCallback() {
    document.removeEventListener("lariv-selection-changed", this.#onSelectionChanged);
  }

  #rowLink() {
    return [...this.querySelectorAll("a[href]:not([data-lariv-sort])")].find((a) => !a.closest('[slot="context-menu"]'));
  }

  #forId() {
    return this.getAttribute("for") || this.closest("lariv-modal")?.getAttribute("for") || "";
  }

  #syncInitialSelection() {
    if (!this.hasAttribute("multi") || this.hasAttribute("header") || this.hasAttribute("static")) return;
    if (!this.hasAttribute("value")) return;
    const forId = this.#forId();
    const target = forId ? document.getElementById(forId) : null;
    if (!target) return;
    const rowVal = String(this.getAttribute("value"));
    if (Array.isArray(target.items)) {
      this.toggleAttribute("data-selected", target.items.some((i) => String(i.Key ?? i.value) === rowVal));
    } else if (Array.isArray(target.value)) {
      this.toggleAttribute("data-selected", target.value.some((v) => String(v) === rowVal));
    }
  }

  #onSelectionChanged = (e) => {
    const selectionName = this.getAttribute("selection-name");
    const forId = this.#forId();
    const matches = (selectionName && e.detail?.name === selectionName) ||
      (forId && (e.target?.id === forId || e.detail?.name === forId));
    if (!matches) return;
    const items = e.detail?.items;
    if (items) {
      const selected = items.some((i) => String(i.Key ?? i.value) === String(this.getAttribute("value")));
      this.toggleAttribute("data-selected", selected);
    }
  };
}

if (!customElements.get("lariv-table-row")) customElements.define("lariv-table-row", LarivTableRow);

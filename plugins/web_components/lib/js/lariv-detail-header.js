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

const ACTION_SELECTOR = [
  "lariv-button-submit",
  "lariv-button-link",
  "lariv-button-download",
  "lariv-button-modal",
  "lariv-button-modal-form",
  "lariv-button-post",
  "lariv-button-delete",
  "lariv-button-clear",
  "lariv-selection-action",
  "lariv-document-print-button",
  "a",
  "button",
].join(", ");

function normalizeAction(el) {
  if (!el || el.nodeType !== Node.ELEMENT_NODE) return;
  const isButton = el.matches?.(ACTION_SELECTOR) || el.localName.includes("button");
  if (!isButton) return;
  if (el.hasAttribute("fit")) el.removeAttribute("fit");
  const shape = el.getAttribute("shape");
  if (shape === "square" || shape === "circle") el.removeAttribute("shape");
  if (!el.getAttribute("label")) {
    const label = el.getAttribute("aria-label") || el.getAttribute("title") || "";
    if (label) {
      el.setAttribute("label", label);
      const partLabel = el.shadowRoot?.querySelector('[part="label"]');
      if (partLabel) partLabel.textContent = label;
    }
  }
}

class LarivDetailHeader extends HTMLElement {
  #onDocumentClick = null;
  #onKeyDown = null;

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.#onDocumentClick) document.addEventListener("click", this.#onDocumentClick);
    if (this.#onKeyDown) document.addEventListener("keydown", this.#onKeyDown);
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: flex; align-items: center; gap: 0.5rem 1rem; width: 100%; box-sizing: border-box; font-family: Satoshi, sans-serif; }
:host([hidden]) { display: none; }
[part="title"] { flex: 1; min-width: 0; font-size: 1.25rem; font-weight: 600; color: var(--lariv-primary, #422ad5); overflow-wrap: anywhere; }
:host-context([data-theme="dark"]) [part="title"] { color: var(--lariv-primary, #661ae6); }
[part="title"]:empty { display: none; }
[part="menu"] { position: relative; flex: none; margin-left: auto; }
[part="menu"][hidden] { display: none; }
[part="button"] { display: inline-flex; align-items: center; justify-content: center; box-sizing: border-box; width: 2rem; height: 2rem; padding: 0; list-style: none; cursor: pointer; border-radius: 0.25rem; border: 1px solid var(--lariv-base-300, #eeeeee); background: var(--lariv-base-100, #fff); color: var(--lariv-base-content, #18181b); }
:host-context([data-theme="dark"]) [part="button"] { border-color: var(--lariv-base-300, #15191e); background: var(--lariv-base-100, #1d232a); color: var(--lariv-base-content, #a6adbb); }
[part="button"]::-webkit-details-marker { display: none; }
[part="button"]::marker { content: ""; }
[part="button"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #18181b) 8%, transparent); }
[part="button"]:focus-visible { outline: 2px solid var(--lariv-primary, #422ad5); outline-offset: 2px; }
:host-context([data-theme="dark"]) [part="button"]:focus-visible { outline-color: var(--lariv-primary, #661ae6); }
[part="panel"] { display: none; position: fixed; z-index: 50; min-width: 12rem; max-width: calc(100vw - 1rem); width: max-content; box-sizing: border-box; flex-direction: column; gap: 0.25rem; background: var(--lariv-base-100, #fff); border: 1px solid var(--lariv-base-300, #eeeeee); border-radius: 0.5rem; padding: 0.375rem; box-shadow: 0 20px 25px -5px rgb(0 0 0 / 0.1), 0 8px 10px -6px rgb(0 0 0 / 0.1); }
[part="menu"][open] [part="panel"] { display: flex; }
:host-context([data-theme="dark"]) [part="panel"] { background: var(--lariv-base-100, #1d232a); border-color: var(--lariv-base-300, #15191e); color: var(--lariv-base-content, #a6adbb); }
::slotted(*) { display: block; width: 100%; box-sizing: border-box; }
::slotted(span:empty) { display: none; }
</style>
<div part="title"></div>
<details part="menu">
  <summary part="button" aria-label="Actions" title="Actions"><lariv-icon name="dots-vertical"></lariv-icon></summary>
  <div part="panel"><slot name="actions"></slot><slot></slot></div>
</details>`;
    const title = this.shadowRoot.querySelector('[part="title"]');
    if (title) title.textContent = this.getAttribute("title") || "";
    const details = this.shadowRoot.querySelector('[part="menu"]');
    const button = this.shadowRoot.querySelector('[part="button"]');
    const panel = this.shadowRoot.querySelector('[part="panel"]');
    const slots = [...this.shadowRoot.querySelectorAll("slot")];

    const syncActions = () => {
      let hasActions = false;
      for (const slot of slots) {
        for (const el of slot.assignedElements({ flatten: true })) {
          hasActions = true;
          normalizeAction(el);
        }
      }
      details.hidden = !hasActions;
      if (!hasActions) details.removeAttribute("open");
    };
    for (const slot of slots) slot.addEventListener("slotchange", syncActions);
    syncActions();

    details.addEventListener("toggle", () => {
      if (!details.open) return;
      const rect = button.getBoundingClientRect();
      const width = panel.offsetWidth;
      const height = panel.offsetHeight;
      const left = Math.min(rect.right - width, window.innerWidth - width - 8);
      let top = rect.bottom + 8;
      if (top + height > window.innerHeight - 8 && rect.top - height - 8 >= 8) {
        top = rect.top - height - 8;
      }
      panel.style.top = `${Math.round(top)}px`;
      panel.style.left = `${Math.round(Math.max(8, left))}px`;
    });

    this.addEventListener("click", (e) => {
      const item = e.target.closest?.(ACTION_SELECTOR);
      if (item && this.contains(item) && !item.hasAttribute("disabled")) {
        details.removeAttribute("open");
      }
    });

    this.#onDocumentClick = (e) => {
      if (!this.contains(e.target) && !e.target.closest?.("lariv-modal")) {
        details.removeAttribute("open");
      }
    };
    this.#onKeyDown = (e) => {
      if (e.key === "Escape" && details.open) {
        details.removeAttribute("open");
        button.focus();
      }
    };
    document.addEventListener("click", this.#onDocumentClick);
    document.addEventListener("keydown", this.#onKeyDown);
  }

  disconnectedCallback() {
    if (this.#onDocumentClick) document.removeEventListener("click", this.#onDocumentClick);
    if (this.#onKeyDown) document.removeEventListener("keydown", this.#onKeyDown);
  }
}

if (!customElements.get("lariv-detail-header")) customElements.define("lariv-detail-header", LarivDetailHeader);

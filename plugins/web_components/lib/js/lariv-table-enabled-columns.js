import "./lariv-icon.js";
import { tableStorageKey } from "./lariv-table.js";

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

class LarivTableEnabledColumns extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    document.addEventListener("click", this.#onOutsideClick);
    document.addEventListener("keydown", this.#onKeyDown);
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: inline-block; position: relative; flex: none; font-family: Satoshi, sans-serif; }
[part="menu"] { position: relative; }
[part="button"] { display: inline-flex; align-items: center; justify-content: center; width: 2rem; height: 2rem; padding: 0; list-style: none; cursor: pointer; border-radius: 0.25rem; border: 1px solid var(--lariv-base-300, #eeeeee); background: var(--lariv-base-100, #fff); color: var(--lariv-base-content, #18181b); }
:host-context([data-theme="dark"]) [part="button"] { border-color: var(--lariv-base-300, #15191e); background: var(--lariv-base-100, #1d232a); color: var(--lariv-base-content, #a6adbb); }
[part="button"]::-webkit-details-marker { display: none; }
[part="button"]::marker { content: ""; }
[part="button"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #18181b) 8%, transparent); }
[part="panel"] { display: none; position: fixed; z-index: 50; width: 16rem; box-sizing: border-box; flex-direction: column; gap: 0.35rem; background: var(--lariv-base-100, #fff); border: 1px solid var(--lariv-base-300, #eeeeee); border-radius: 0.5rem; padding: 0.75rem; box-shadow: 0 20px 25px -5px rgb(0 0 0 / 0.1), 0 8px 10px -6px rgb(0 0 0 / 0.1); }
[part="menu"][open] [part="panel"] { display: flex; }
:host-context([data-theme="dark"]) [part="panel"] { background: var(--lariv-base-100, #1d232a); border-color: var(--lariv-base-300, #15191e); color: var(--lariv-base-content, #a6adbb); }
[part="heading"] { font-size: 0.875rem; font-weight: 600; margin-bottom: 0.25rem; }
::slotted(label) { display: flex; align-items: center; gap: 0.5rem; font-size: 0.875rem; }
::slotted(button) { align-self: flex-start; margin-top: 0.25rem; padding: 0.15rem 0.5rem; border: 0; background: transparent; color: inherit; font: inherit; font-size: 0.75rem; cursor: pointer; }
</style>
<details part="menu">
  <summary part="button" aria-label="Columns"><lariv-icon name="columns"></lariv-icon></summary>
  <div part="panel"><div part="heading">Columns</div><slot></slot></div>
</details>`;
    const details = this.shadowRoot.querySelector('[part="menu"]');
    const panel = this.shadowRoot.querySelector('[part="panel"]');
    const place = () => {
      const button = this.shadowRoot.querySelector('[part="button"]');
      const rect = button.getBoundingClientRect();
      const width = panel.offsetWidth;
      const left = Math.min(rect.right - width, window.innerWidth - width - 8);
      panel.style.top = `${Math.round(rect.bottom + 8)}px`;
      panel.style.left = `${Math.round(Math.max(8, left))}px`;
    };
    details.addEventListener("toggle", () => {
      if (details.open) place();
    });
    this.addEventListener("change", (e) => {
      const input = e.target.closest("input[data-column]");
      if (!input) return;
      this.#applyColumn(Number(input.dataset.column), input.checked);
      this.#save();
      this.#columnsChanged();
    });
    this.addEventListener("click", (e) => {
      const reset = e.target.closest("[data-reset]");
      if (!reset || !this.contains(reset)) return;
      for (const input of this.querySelectorAll("input[data-column]")) {
        input.checked = true;
        this.#applyColumn(Number(input.dataset.column), true);
      }
      this.#save();
      this.#columnsChanged();
    });
    this.#restore();
  }

  disconnectedCallback() {
    document.removeEventListener("click", this.#onOutsideClick);
    document.removeEventListener("keydown", this.#onKeyDown);
  }

  #onOutsideClick = (e) => {
    const details = this.shadowRoot?.querySelector('[part="menu"]');
    if (details?.open && !e.composedPath().includes(this)) {
      details.removeAttribute("open");
    }
  };

  #onKeyDown = (e) => {
    if (e.key !== "Escape") return;
    const details = this.shadowRoot?.querySelector('[part="menu"]');
    if (!details?.open) return;
    details.removeAttribute("open");
    this.shadowRoot.querySelector('[part="button"]')?.focus();
  };

  #applyColumn(index, visible) {
    const table = this.closest("lariv-table");
    if (!table || Number.isNaN(index)) return;
    for (const row of table.querySelectorAll("lariv-table-row:not([card])")) {
      const cell = row.children[index];
      if (cell) cell.toggleAttribute("hidden", !visible);
    }
  }

  #storageKey() {
    const key = tableStorageKey(this.closest("lariv-table"));
    return key ? `lariv-table-columns:${key}` : "";
  }

  #restore() {
    const key = this.#storageKey();
    if (!key) return;
    let raw = null;
    try {
      raw = localStorage.getItem(key);
    } catch {
      return;
    }
    if (!raw) return;
    let parsed;
    try {
      parsed = JSON.parse(raw);
    } catch {
      return;
    }
    if (!Array.isArray(parsed) || parsed.length === 0) return;
    const hidden = new Set(parsed.map((n) => Number(n)).filter((n) => !Number.isNaN(n)));
    if (hidden.size === 0) return;
    for (const input of this.querySelectorAll("input[data-column]")) {
      const idx = Number(input.dataset.column);
      const visible = !hidden.has(idx);
      input.checked = visible;
      this.#applyColumn(idx, visible);
    }
    this.#columnsChanged();
  }

  #save() {
    const key = this.#storageKey();
    if (!key) return;
    const hidden = [];
    for (const input of this.querySelectorAll("input[data-column]")) {
      if (!input.checked) hidden.push(Number(input.dataset.column));
    }
    try {
      if (hidden.length === 0) localStorage.removeItem(key);
      else localStorage.setItem(key, JSON.stringify(hidden));
    } catch {
      /* ignore storage failures */
    }
  }

  // Lets the table rebuild its grid cards with the same columns.
  #columnsChanged() {
    this.closest("lariv-table")?.dispatchEvent(new CustomEvent("lariv-columns-changed"));
  }
}

if (!customElements.get("lariv-table-enabled-columns")) customElements.define("lariv-table-enabled-columns", LarivTableEnabledColumns);

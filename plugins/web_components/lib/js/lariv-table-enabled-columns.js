import "./lariv-icon.js";
import { tableDefaultColumns, tableStorageKey } from "./lariv-table.js";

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

const reopenMenus = new Set();
const pendingColumnRestore = new Set();

class LarivTableEnabledColumns extends HTMLElement {
  static formAssociated = true;

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
    this.internals_ = this.attachInternals();
  }

  get enabledColumns() {
    return [...this.querySelectorAll("input[data-column]:checked")]
      .map((el) => el.dataset.column)
      .filter(Boolean);
  }

  get value() {
    return this.enabledColumns.join(",");
  }

  connectedCallback() {
    document.addEventListener("click", this.#onOutsideClick);
    document.addEventListener("keydown", this.#onKeyDown);
    if (!this.hasAttribute("name")) this.setAttribute("name", "columns");
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: inline-block; position: relative; flex: none; font-family: Satoshi, sans-serif; }
[part="menu"] { position: relative; }
[part="button"] { display: inline-flex; align-items: center; justify-content: center; width: 2rem; height: 2rem; padding: 0; list-style: none; cursor: pointer; border-radius: 0.25rem; border: 1px solid var(--lariv-base-300, #eeeeee); background: var(--lariv-base-100, #fff); color: var(--lariv-base-content, #18181b); }
:host-context([data-theme="dark"]) [part="button"] { border-color: var(--lariv-base-300, #15191e); background: var(--lariv-base-100, #1d232a); color: var(--lariv-base-content, #a6adbb); }
[part="button"]::-webkit-details-marker { display: none; }
[part="button"]::marker { content: ""; }
[part="button"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #18181b) 8%, transparent); }
[part="panel"] { display: none; position: fixed; z-index: 50; width: 16rem; max-width: calc(100vw - 1rem); max-height: min(20rem, calc(100dvh - 6rem)); overflow: auto; box-sizing: border-box; flex-direction: column; gap: 0.35rem; background: var(--lariv-base-100, #fff); border: 1px solid var(--lariv-base-300, #eeeeee); border-radius: 0.5rem; padding: 0.75rem; box-shadow: 0 20px 25px -5px rgb(0 0 0 / 0.1), 0 8px 10px -6px rgb(0 0 0 / 0.1); }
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
      if (!input.checked && this.enabledColumns.length === 0) {
        input.checked = true;
        return;
      }
      if (details.open) reopenMenus.add(this.#reopenKey());
      this.#syncFormValue();
      this.#save();
      this.#columnsChanged("user");
    });
    this.addEventListener("click", (e) => {
      const reset = e.target.closest("[data-reset]");
      if (!reset || !this.contains(reset)) return;
      const inputs = [...this.querySelectorAll("input[data-column]")];
      const defaults = this.#defaultColumns(inputs);
      for (const input of inputs) {
        input.checked = defaults.has(input.dataset.column);
      }
      if (details.open) reopenMenus.add(this.#reopenKey());
      this.#syncFormValue();
      this.#save();
      this.#columnsChanged("user");
    });
    const init = () => {
      this.#restore();
      if (reopenMenus.delete(this.#reopenKey())) {
        details.setAttribute("open", "");
        requestAnimationFrame(() => place());
      }
    };
    if (this.querySelector("input[data-column]") || document.readyState !== "loading") {
      init();
    } else {
      document.addEventListener("DOMContentLoaded", init, { once: true });
    }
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

  #syncFormValue() {
    this.internals_.setFormValue(this.value);
  }

  #reopenKey() {
    return tableStorageKey(this.closest("lariv-table")) || "__default__";
  }

  #storageKey() {
    const key = tableStorageKey(this.closest("lariv-table"));
    return key ? `lariv-table-columns:${key}` : "";
  }

  #defaultColumns(inputs) {
    const validKeys = new Set(inputs.map((i) => i.dataset.column).filter(Boolean));
    const configured = tableDefaultColumns(this.closest("lariv-table"));
    if (configured) {
      const matched = new Set(configured.filter((k) => validKeys.has(k)));
      if (matched.size > 0) return matched;
    }
    return validKeys;
  }

  #matchesDefault(enabled, inputs) {
    const defaults = this.#defaultColumns(inputs);
    return enabled.length === defaults.size && enabled.every((k) => defaults.has(k));
  }

  #restore() {
    this.#syncFormValue();
    const inputs = [...this.querySelectorAll("input[data-column]")];
    if (inputs.length === 0) return;
    const validKeys = new Set(inputs.map((i) => i.dataset.column).filter(Boolean));
    const key = this.#storageKey();
    const restoredJustNow = key ? pendingColumnRestore.delete(key) : false;

    let target = null;
    if (key) {
      let raw = null;
      try {
        raw = localStorage.getItem(key);
      } catch {
        raw = null;
      }
      if (raw) {
        try {
          const parsed = JSON.parse(raw);
          if (Array.isArray(parsed) && parsed.length > 0) {
            const saved = new Set(parsed.map((k) => String(k)).filter((k) => validKeys.has(k)));
            if (saved.size > 0) target = saved;
          }
        } catch {
          /* ignore invalid storage */
        }
      }
    }

    let reason = "restore";
    if (!target) {
      const configured = tableDefaultColumns(this.closest("lariv-table"));
      if (!configured) return;
      if (new URLSearchParams(location.search).has("columns")) return;
      const defaults = new Set(configured.filter((k) => validKeys.has(k)));
      if (defaults.size === 0) return;
      target = defaults;
      reason = "default";
    }

    let changed = false;
    for (const input of inputs) {
      const want = target.has(input.dataset.column);
      if (input.checked !== want) {
        input.checked = want;
        changed = true;
      }
    }
    this.#syncFormValue();
    if (changed && !restoredJustNow) {
      if (key) pendingColumnRestore.add(key);
      // Microtask ensures parent lariv-table has attached its listener regardless of upgrade order.
      queueMicrotask(() => this.#columnsChanged(reason));
    }
  }

  #save() {
    const key = this.#storageKey();
    if (!key) return;
    const inputs = [...this.querySelectorAll("input[data-column]")];
    const enabled = this.enabledColumns;
    try {
      if (this.#matchesDefault(enabled, inputs)) localStorage.removeItem(key);
      else localStorage.setItem(key, JSON.stringify(enabled));
    } catch {
      /* ignore storage failures */
    }
  }

  #columnsChanged(reason) {
    this.closest("lariv-table")?.dispatchEvent(
      new CustomEvent("lariv-columns-changed", {
        detail: { columns: this.enabledColumns, value: this.value, reason },
      })
    );
  }
}

if (!customElements.get("lariv-table-enabled-columns")) customElements.define("lariv-table-enabled-columns", LarivTableEnabledColumns);

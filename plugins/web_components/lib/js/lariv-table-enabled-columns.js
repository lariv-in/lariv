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

class LarivTableEnabledColumns extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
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
      panel.style.top = `${Math.round(rect.bottom + 8)}px`;
      panel.style.right = "1rem";
    };
    details.addEventListener("toggle", () => {
      if (details.open) place();
    });
    this.addEventListener("change", (e) => {
      const input = e.target.closest("input[data-column]");
      if (!input) return;
      this.#applyColumn(Number(input.dataset.column), input.checked);
      this.#columnsChanged();
    });
    this.addEventListener("click", (e) => {
      const reset = e.target.closest("[data-reset]");
      if (!reset || !this.contains(reset)) return;
      for (const input of this.querySelectorAll("input[data-column]")) {
        input.checked = true;
        this.#applyColumn(Number(input.dataset.column), true);
      }
      this.#columnsChanged();
    });
    document.addEventListener("click", (e) => {
      if (!this.contains(e.target) && !e.target.closest?.("lariv-modal")) {
        details.removeAttribute("open");
      }
    });
  }

  #applyColumn(index, visible) {
    const table = this.closest("lariv-table");
    if (!table || Number.isNaN(index)) return;
    for (const row of table.querySelectorAll("lariv-table-row")) {
      const cell = row.children[index];
      if (cell) cell.toggleAttribute("hidden", !visible);
    }
  }

  // Lets the table rebuild its grid cards with the same columns.
  #columnsChanged() {
    this.closest("lariv-table")?.dispatchEvent(new CustomEvent("lariv-columns-changed"));
  }
}

if (!customElements.get("lariv-table-enabled-columns")) customElements.define("lariv-table-enabled-columns", LarivTableEnabledColumns);

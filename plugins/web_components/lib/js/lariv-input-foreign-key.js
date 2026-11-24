import "./lariv-icon.js";
import "./lariv-modal.js";
import { fetchFragment } from "./lariv-runtime.js";
import { LarivInputSearchableSelect } from "./lariv-input-searchable-select.js";

class LarivInputForeignKey extends LarivInputSearchableSelect {
  controlStyle() {
    return `${super.controlStyle()}
[part="row"] { display: flex; width: 100%; min-width: 0; align-items: stretch; }
[part="row"] [part="control"] { flex: 1; width: auto; min-width: 0; border-start-end-radius: 0; border-end-end-radius: 0; }
:host { min-width: 0; }
[part="open"], [part="clear"] { display: inline-flex; align-items: center; justify-content: center; flex: none; box-sizing: border-box; width: 2.5rem; height: 2.5rem; margin-inline-start: -1px; padding: 0; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 20%, transparent); color: var(--lariv-base-content, #18181b); font: inherit; cursor: pointer; }
:host-context([data-theme="dark"]) [part="open"], :host-context([data-theme="dark"]) [part="clear"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); color: var(--lariv-base-content, #a6adbb); }
[part="open"] { border-radius: 0 0.25rem 0.25rem 0; background: var(--lariv-base-200, #f2f2f2); }
:host-context([data-theme="dark"]) [part="open"] { background: var(--lariv-base-200, #191e24); }
:host([data-has-value]) [part="open"] { border-radius: 0; }
[part="clear"] { border-radius: 0 0.25rem 0.25rem 0; background: transparent; }
[part="open"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #1f2937) 10%, var(--lariv-base-200, #f2f2f2)); }
[part="clear"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #1f2937) 10%, transparent); }
[part="open"]:hover, [part="open"]:focus-visible, [part="clear"]:hover, [part="clear"]:focus-visible, [part="row"] [part="control"]:focus { position: relative; z-index: 1; }
[part="open"] lariv-icon, [part="clear"] lariv-icon { width: 1.5rem; height: 1.5rem; }
:host(:not([data-has-value])) [part="clear"] { display: none; }`;
  }

  connectedCallback() {
    const first = this.shadowRoot.childElementCount === 0;
    super.connectedCallback();
    if (!first) return;

    const control = this.shadowRoot.querySelector('[part="control"]');
    const row = document.createElement("div");
    row.setAttribute("part", "row");
    control.replaceWith(row);
    const open = document.createElement("button");
    open.type = "button";
    open.setAttribute("part", "open");
    open.setAttribute("aria-label", "Open selection table");
    const table = document.createElement("lariv-icon");
    table.setAttribute("name", "table");
    open.append(table);
    const clear = document.createElement("button");
    clear.type = "button";
    clear.setAttribute("part", "clear");
    clear.setAttribute("aria-label", "Clear selection");
    const mark = document.createElement("lariv-icon");
    mark.setAttribute("name", "x");
    clear.append(mark);
    row.append(control, open, clear);

    open.addEventListener("click", () => this.#openPicker());
    clear.addEventListener("click", (e) => {
      e.stopPropagation();
      this.removeAttribute("display");
      this.value = "";
    });
    this.addEventListener("lariv-select", (e) => {
      const detail = e.detail || {};
      if (detail.display) this.setAttribute("display", detail.display);
      else this.removeAttribute("display");
      this.value = detail.value ?? "";
    });
  }

  async #openPicker() {
    const href = this.getAttribute("href");
    if (!href) return;
    const result = await fetchFragment(href, { method: "GET" });
    if (!result) return;
    for (const node of result.nodes) {
      if (node.nodeType === 1) {
        if (this.id) node.setAttribute("for", this.id);
        document.body.appendChild(node);
      }
    }
  }
}

if (!customElements.get("lariv-input-foreign-key")) customElements.define("lariv-input-foreign-key", LarivInputForeignKey);

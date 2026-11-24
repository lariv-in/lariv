import "./lariv-input-select.js";
import { fetchFragment } from "./lariv-runtime.js";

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


class LarivTable extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; width: 100%; color: var(--lariv-base-content, #1f2937); font: inherit; font-family: Satoshi, sans-serif; }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }
[part="header"] { display: flex; justify-content: space-between; align-items: center; margin: 0.5rem 0; }
[part="title"] { font-size: 1.25rem; font-weight: 600; }
[part="title"]:empty, [part="subtitle"]:empty { display: none; }
[part="subtitle"] { font-size: 0.875rem; color: color-mix(in srgb, var(--lariv-base-content, #1f2937) 60%, transparent); }
:host-context([data-theme="dark"]) [part="subtitle"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent); }
[part="actions"] { display: flex; gap: 0.5rem; align-items: center; }
[part="view"] { flex: none; width: 8rem; margin: 0; }
[part="view"]::part(label) { display: none; }
[part="body"] { position: relative; }
</style>
<div part="header">
  <div>
    <div part="title"></div>
    <div part="subtitle"></div>
  </div>
  <div part="actions">
    <lariv-input-select part="view" aria-label="View"></lariv-input-select>
    <slot name="actions"></slot>
  </div>
</div>
<div part="body">
  <slot name="displays"></slot>
  <slot name="pagination"></slot>
</div>`;

    this.shadowRoot.querySelector('[part="title"]').textContent = this.getAttribute("title") || "";
    this.shadowRoot.querySelector('[part="subtitle"]').textContent = this.getAttribute("subtitle") || "";

    const viewSelect = this.shadowRoot.querySelector('[part="view"]');
    const views = (this.getAttribute("views") || "list,grid").split(",").map((s) => s.trim()).filter(Boolean);
    let current = this.getAttribute("view") || views[0] || "list";
    const labelFor = (name) => name ? name.charAt(0).toUpperCase() + name.slice(1) : name;
    const applyView = () => {
      if (viewSelect.value) current = viewSelect.value;
      this.setAttribute("view", current);
      for (const el of this.querySelectorAll("[slot=displays], [data-view]")) {
        const name = el.getAttribute("data-view") || el.getAttribute("name");
        if (name) el.toggleAttribute("hidden", name !== current);
      }
    };
    viewSelect.addEventListener("lariv-selection-changed", applyView);
    for (const name of views) {
      const option = document.createElement("option");
      option.value = name;
      option.textContent = labelFor(name);
      viewSelect.append(option);
    }
    if (current) viewSelect.value = current;
    if (views.length < 2) viewSelect.hidden = true;
    applyView();

    this.addEventListener("click", (e) => {
      const a = e.target.closest("a[href]");
      if (!a || !this.contains(a)) return;
      if (a.hasAttribute("data-lariv-sort") || a.closest("lariv-table-pagination")) {
        e.preventDefault();
        this.#reload(a.getAttribute("href"));
      }
    });
  }

  async #reload(href) {
    if (!href) return;
    const result = await fetchFragment(href, { method: "GET" });
    if (!result) return;
    const next = tableFromFragment(result.nodes);
    if (!next) return;
    const slot = this.getAttribute("slot");
    if (slot) next.setAttribute("slot", slot);
    this.replaceWith(next);
  }
}

function tableFromFragment(nodes) {
  for (const node of nodes) {
    if (node.nodeType !== 1) continue;
    if (node.localName === "lariv-table") return node;
    const nested = node.querySelector("lariv-table");
    if (nested) return nested;
  }
  return null;
}

if (!customElements.get("lariv-table")) customElements.define("lariv-table", LarivTable);

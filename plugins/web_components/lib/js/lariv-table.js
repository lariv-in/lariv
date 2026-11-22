import { fetchFragment } from "./lariv-runtime.js";

class LarivTable extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; width: 100%; }
[part="header"] { display: flex; justify-content: space-between; align-items: center; margin: 0.5rem 0; }
[part="title"] { font-size: 1.25rem; font-weight: 600; }
[part="subtitle"] { font-size: 0.875rem; opacity: 0.7; }
[part="actions"] { display: flex; gap: 0.5rem; align-items: center; }
select[part="view"] { cursor: pointer; }
[part="body"] { position: relative; }
</style>
<div part="header">
  <div>
    <div part="title"></div>
    <div part="subtitle"></div>
  </div>
  <div part="actions">
    <select part="view"></select>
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
    for (const v of views) {
      const opt = document.createElement("option");
      opt.value = v;
      opt.textContent = v;
      if (v === current) opt.selected = true;
      viewSelect.appendChild(opt);
    }
    const applyView = () => {
      current = viewSelect.value;
      this.setAttribute("view", current);
      for (const el of this.querySelectorAll("[slot=displays], [data-view]")) {
        const name = el.getAttribute("data-view") || el.getAttribute("name");
        if (name) el.toggleAttribute("hidden", name !== current);
      }
    };
    viewSelect.addEventListener("change", applyView);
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
    const next = result.nodes.find((n) => n.nodeType === 1 && n.localName === "lariv-table");
    if (next) this.replaceWith(next);
    else if (result.nodes.length) this.replaceWith(...result.nodes);
  }
}

customElements.define("lariv-table", LarivTable);

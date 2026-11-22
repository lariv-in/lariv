import { fetchFragment } from "./lariv-runtime.js";

class LarivTablePagination extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; }
[part="nav"] { display: flex; gap: 0.25rem; flex-wrap: wrap; }
a[part="page"] { cursor: pointer; text-decoration: none; padding: 0.25rem 0.5rem; }
a[part="page"][data-current] { font-weight: 700; }
</style>
<nav part="nav"><slot></slot></nav>`;

    this.addEventListener("click", async (e) => {
      const a = e.target.closest("a[href]");
      if (!a || !this.contains(a)) return;
      e.preventDefault();
      const table = this.closest("lariv-table");
      const result = await fetchFragment(a.getAttribute("href"), { method: "GET" });
      if (!result) return;
      const next = result.nodes.find((n) => n.nodeType === 1 && n.localName === "lariv-table");
      if (table && next) table.replaceWith(next);
      else if (table && result.nodes.length) table.replaceWith(...result.nodes);
    });
  }
}

customElements.define("lariv-table-pagination", LarivTablePagination);

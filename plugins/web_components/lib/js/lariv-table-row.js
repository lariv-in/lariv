class LarivTableRow extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; }
:host([data-selected]) [part="row"] { background: #16a34a; color: #fff; }
[part="row"] { display: block; padding: 0.5rem; cursor: pointer; }
[part="row"]:hover { background: #f3f4f6; }
:host([data-selected]) [part="row"]:hover { background: #15803d; }
</style>
<div part="row"><slot></slot></div>`;

    this.addEventListener("click", () => {
      const forId = this.getAttribute("for");
      const value = this.getAttribute("value");
      const display = this.getAttribute("display") || this.textContent.trim();
      const multi = this.hasAttribute("multi");
      const target = forId ? document.getElementById(forId) : null;
      if (target) {
        target.dispatchEvent(new CustomEvent(multi ? "lariv-toggle" : "lariv-select", {
          bubbles: true,
          detail: { value, display, name: target.getAttribute("name") },
        }));
      }
      if (!multi) {
        this.closest("lariv-modal")?.remove();
        document.querySelector("lariv-modal")?.remove();
      } else {
        this.toggleAttribute("data-selected");
      }
    });

    document.addEventListener("lariv-selection-changed", (e) => {
      const name = this.getAttribute("selection-name") || this.getAttribute("for");
      if (!name || e.detail?.name !== name) return;
      const items = e.detail.items;
      if (items) {
        const selected = items.some((i) => String(i.Key ?? i.value) === String(this.getAttribute("value")));
        this.toggleAttribute("data-selected", selected);
      }
    });
  }
}

customElements.define("lariv-table-row", LarivTableRow);

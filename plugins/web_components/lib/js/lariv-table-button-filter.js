class LarivTableButtonFilter extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: inline-block; position: relative; }
details[part="menu"] { position: relative; }
summary[part="button"] { cursor: pointer; list-style: none; }
[part="panel"] { position: absolute; right: 0; z-index: 10; background: #fff; border: 1px solid #ccc; padding: 0.5rem; min-width: 12rem; }
</style>
<details part="menu">
  <summary part="button"><span part="label"></span><slot name="icon"></slot></summary>
  <div part="panel"><slot></slot></div>
</details>`;
    this.shadowRoot.querySelector('[part="label"]').textContent = this.getAttribute("label") || "Filter";
    const details = this.shadowRoot.querySelector('[part="menu"]');
    document.addEventListener("click", (e) => {
      if (!this.contains(e.target) && !e.target.closest?.("lariv-modal")) {
        details.removeAttribute("open");
      }
    });
  }
}

customElements.define("lariv-table-button-filter", LarivTableButtonFilter);

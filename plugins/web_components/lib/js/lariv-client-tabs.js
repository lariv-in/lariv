class LarivClientTabs extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: flex; flex-direction: column; gap: 1rem; }
[part="ribbon"] { display: flex; gap: 0.25rem; flex-wrap: wrap; }
button[part="tab"] { cursor: pointer; }
button[part="tab"][data-active] { font-weight: 700; }
[part="panel"] { min-width: 0; flex: 1; }
</style>
<div part="ribbon"></div>
<div part="panel"><slot></slot></div>`;

    const ribbon = this.shadowRoot.querySelector('[part="ribbon"]');
    const tabs = [...this.querySelectorAll("[slot=tab], [data-tab]")];
    const names = tabs.length
      ? tabs.map((t) => t.getAttribute("data-tab") || t.getAttribute("slot") || t.getAttribute("label"))
      : (this.getAttribute("tabs") || "").split(",").map((s) => s.trim()).filter(Boolean);

    let active = this.getAttribute("default") || names[0] || "";
    const render = () => {
      ribbon.innerHTML = "";
      for (const name of names) {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.setAttribute("part", "tab");
        btn.textContent = name;
        if (name === active) btn.setAttribute("data-active", "");
        btn.addEventListener("click", () => {
          active = name;
          this.setAttribute("active", active);
          render();
          this.#showPanels(active);
        });
        ribbon.appendChild(btn);
      }
      this.#showPanels(active);
    };
    render();
  }

  #showPanels(active) {
    for (const child of this.children) {
      const key = child.getAttribute("data-tab") || child.getAttribute("slot");
      if (!key || key === "tab") continue;
      child.toggleAttribute("hidden", key !== active);
    }
  }
}

customElements.define("lariv-client-tabs", LarivClientTabs);

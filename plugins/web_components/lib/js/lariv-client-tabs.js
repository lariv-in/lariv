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

class LarivClientTabs extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: flex; flex-direction: column; gap: 1rem; font-family: Satoshi, sans-serif; }
[part="ribbon"] { display: flex; gap: 0.5rem; flex-wrap: wrap; }
[part="tab"] { display: inline-flex; align-items: center; justify-content: center; height: 2rem; padding-inline: 0.75rem; border-radius: 0.5rem; border: 1px solid var(--lariv-primary, #570df8); background: transparent; color: var(--lariv-primary, #570df8); font: inherit; font-weight: 600; font-size: 0.875rem; cursor: pointer; }
:host-context([data-theme="dark"]) [part="tab"] { border-color: var(--lariv-primary, #661ae6); color: var(--lariv-primary, #661ae6); }
[part="tab"][data-active] { background: var(--lariv-primary, #570df8); color: var(--lariv-primary-content, #fff); border-color: transparent; }
:host-context([data-theme="dark"]) [part="tab"][data-active] { background: var(--lariv-primary, #661ae6); color: var(--lariv-primary-content, #fff); }
[part="tab"]:disabled { opacity: 0.5; pointer-events: none; }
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

if (!customElements.get("lariv-client-tabs")) customElements.define("lariv-client-tabs", LarivClientTabs);

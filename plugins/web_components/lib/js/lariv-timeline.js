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

class LarivTimeline extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; font-family: Satoshi, sans-serif; }
[part="list"] { display: flex; flex-direction: column; gap: 1rem; position: relative; padding-left: 1.25rem; }
[part="list"]::before { content: ""; position: absolute; left: 0.3rem; top: 0; bottom: 0; width: 2px; background: var(--lariv-selection-1); }
[part="item"] { display: flex; gap: 0.75rem; }
[part="marker"] { width: 0.75rem; height: 0.75rem; border-radius: 50%; background: var(--lariv-selection-4); margin-top: 0.35rem; flex: none; }
[part="content"] { flex: 1; min-width: 0; background: var(--lariv-color-0); border: 1px solid var(--lariv-color-2); border-radius: 1rem; padding: 0.5rem; }
::slotted(*) { background: var(--lariv-color-0); border: 1px solid var(--lariv-color-2); border-radius: 1rem; padding: 0.5rem; }
</style>
<div part="list"><slot></slot></div>`;

    this.addEventListener("click", (e) => {
      const details = e.target.closest("details");
      if (!details) {
        for (const d of this.querySelectorAll("details[open]")) d.removeAttribute("open");
      }
    });
  }
}

if (!customElements.get("lariv-timeline")) customElements.define("lariv-timeline", LarivTimeline);

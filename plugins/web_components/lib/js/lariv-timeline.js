class LarivTimeline extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; }
[part="list"] { display: flex; flex-direction: column; gap: 1rem; }
[part="item"] { display: flex; gap: 0.75rem; }
[part="marker"] { width: 0.75rem; height: 0.75rem; border-radius: 50%; background: currentColor; margin-top: 0.35rem; flex: none; }
[part="content"] { flex: 1; min-width: 0; }
details[part="menu"] { position: relative; }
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

customElements.define("lariv-timeline", LarivTimeline);

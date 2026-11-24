import { loadIcon } from "./lariv-icons.js";

class LarivIcon extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.setAttribute("aria-hidden", "true");
    const style = `<style>
:host { display: inline-flex; width: 1rem; height: 1rem; color: inherit; }
svg { width: 100%; height: 100%; display: block; }
</style>`;
    this.shadowRoot.innerHTML = style;
    const name = this.getAttribute("name") || "";
    if (!/^[a-z0-9-]+$/.test(name)) return;
    loadIcon(name).then((svg) => {
      if (!this.isConnected) return;
      this.shadowRoot.innerHTML = style + svg;
    }).catch(() => {});
  }
}

if (!customElements.get("lariv-icon")) customElements.define("lariv-icon", LarivIcon);

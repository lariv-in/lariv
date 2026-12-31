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

// lariv-app-grid is a search box above a grid of launchpad tiles. Each tile is a
// light-DOM child with a data-app-name attribute. Typing hides tiles whose name
// does not contain the query.
class LarivAppGrid extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; box-sizing: border-box; height: 100%; overflow: auto; max-width: 64rem; margin: 0 auto; padding: 1rem; font-family: Satoshi, sans-serif; color: var(--lariv-color-0-text); }
[part="search"] { display: block; width: 100%; box-sizing: border-box; margin-bottom: 1rem; padding: 0.5rem 0.75rem; border-radius: 0.5rem; border: 1px solid var(--lariv-color-2); background: var(--lariv-color-0); color: inherit; font: inherit; }
[part="grid"] { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 0.75rem; }
@media (min-width: 40rem) { [part="grid"] { grid-template-columns: repeat(auto-fill, minmax(9rem, 1fr)); } }
::slotted(a[data-app-name]) { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 0.5rem; height: 7rem; box-sizing: border-box; padding: 0.75rem; min-width: 0; overflow: hidden; border-radius: 0.5rem; border: 1px solid var(--lariv-color-3); background-color: var(--lariv-color-1); background-image: var(--lariv-texture-tables-image, none); background-size: var(--lariv-texture-tables-size, auto); background-repeat: repeat; background-blend-mode: var(--lariv-texture-tables-blend, normal); color: var(--lariv-color-1-text); text-decoration: none; text-align: center; font-size: 0.875rem; }
::slotted(a[data-app-name]:hover) { background: var(--lariv-color-2); color: var(--lariv-color-2-text); }
::slotted(a[data-app-name]:focus-visible) { outline: 2px solid currentColor; outline-offset: 2px; }
::slotted([hidden]) { display: none !important; }
</style>
<input part="search" type="search" placeholder="Search apps..." aria-label="Search apps">
<div part="grid"><slot></slot></div>`;
    this.shadowRoot.querySelector('[part="search"]').addEventListener("input", (event) => {
      this.#filter(event.target.value);
    });
  }

  #filter(query) {
    const needle = query.trim().toLowerCase();
    for (const tile of this.querySelectorAll("[data-app-name]")) {
      const name = (tile.dataset.appName || "").toLowerCase();
      tile.hidden = needle !== "" && !name.includes(needle);
    }
  }
}

if (!customElements.get("lariv-app-grid")) customElements.define("lariv-app-grid", LarivAppGrid);

import "./lariv-icon.js";
import { fetchFragment } from "./lariv-runtime.js";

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

/**
 * Wraps the filesystem picker table so folder links, breadcrumbs, pagination, up navigation, and
 * in-picker creation reload the picker form in place, and adds a button to select the current folder.
 *
 * With the `refresh` attribute, it closes the enclosing modal and triggers the open picker to reload.
 */
class LarivFsPicker extends HTMLElement {
  #loading = false;

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.hasAttribute("refresh")) {
      this.closest("lariv-modal")?.remove();
      document.dispatchEvent(new CustomEvent("lariv-fs-picker-refresh"));
      return;
    }

    document.addEventListener("lariv-fs-picker-refresh", this.#onRefresh);

    if (this.shadowRoot.childElementCount === 0) {
      this.shadowRoot.innerHTML = `<style>
:host { display: block; width: 100%; font-family: Satoshi, sans-serif; color: var(--lariv-base-content, #1f2937); }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }
[part="bar"] { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 0.5rem; margin-bottom: 0.5rem; }
[part="bar"][hidden] { display: none; }
[part="up"] { display: inline-flex; align-items: center; justify-content: center; gap: 0.25rem; height: 2rem; padding-inline: 0.625rem; border-radius: 0.375rem; border: 1px solid var(--lariv-base-300, #eeeeee); background: var(--lariv-base-100, #fff); color: var(--lariv-base-content, #18181b); font: inherit; font-size: 0.875rem; font-weight: 600; cursor: pointer; white-space: nowrap; }
[part="up"][hidden] { display: none; }
[part="up"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #18181b) 8%, transparent); }
[part="up"] lariv-icon { width: 1rem; height: 1rem; }
:host-context([data-theme="dark"]) [part="up"] { border-color: var(--lariv-base-300, #15191e); background: var(--lariv-base-100, #1d232a); color: var(--lariv-base-content, #a6adbb); }
:host-context([data-theme="dark"]) [part="up"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 10%, transparent); }
[part="crumbs"] { flex: 1 1 auto; min-width: 0; }
[part="choose"] { display: inline-flex; align-items: center; justify-content: center; height: 2rem; padding-inline: 0.75rem; border-radius: 0.375rem; border: 1px solid var(--lariv-primary, #422ad5); background: transparent; color: var(--lariv-primary, #422ad5); font: inherit; font-size: 0.875rem; font-weight: 600; cursor: pointer; white-space: nowrap; }
[part="choose"][hidden] { display: none; }
[part="choose"]:hover { background: color-mix(in srgb, var(--lariv-primary, #422ad5) 10%, transparent); }
:host-context([data-theme="dark"]) [part="choose"] { border-color: var(--lariv-primary, #661ae6); color: var(--lariv-primary, #661ae6); }
:host-context([data-theme="dark"]) [part="choose"]:hover { background: color-mix(in srgb, var(--lariv-primary, #661ae6) 15%, transparent); }
</style>
<div part="bar">
  <button part="up" type="button" aria-label="Up a level"><lariv-icon name="arrow-up"></lariv-icon><span>Up</span></button>
  <div part="crumbs"><slot name="crumbs"></slot></div>
  <button part="choose" type="button"></button>
</div>
<slot></slot>`;

      const up = this.shadowRoot.querySelector('[part="up"]');
      const choose = this.shadowRoot.querySelector('[part="choose"]');
      const bar = this.shadowRoot.querySelector('[part="bar"]');
      const crumbsSlot = this.shadowRoot.querySelector('slot[name="crumbs"]');
      const syncBar = () => {
        const upHref = this.getAttribute("up-href") || "";
        const selectLabel = this.getAttribute("select-label") || "";
        const hasCrumbs = crumbsSlot.assignedElements().length > 0 || !!this.querySelector('[slot="crumbs"]');
        up.hidden = !upHref;
        if (selectLabel) {
          choose.textContent = selectLabel;
          choose.hidden = false;
        } else {
          choose.hidden = true;
        }
        bar.hidden = !upHref && !selectLabel && !hasCrumbs;
      };
      syncBar();
      crumbsSlot.addEventListener("slotchange", syncBar);

      up.addEventListener("click", () => {
        const upHref = this.getAttribute("up-href");
        if (upHref) this.#reload(upHref);
      });
      choose.addEventListener("click", () => this.#selectCurrent());
      this.addEventListener("click", this.#onClick, true);
    }

    this.#syncMultiSelection();
  }

  disconnectedCallback() {
    document.removeEventListener("lariv-fs-picker-refresh", this.#onRefresh);
  }

  #onRefresh = () => {
    const action = this.closest("lariv-form")?.getAttribute("action");
    if (action) this.#reload(action);
  };

  #selectCurrent() {
    const forId = this.getAttribute("for");
    const value = this.getAttribute("current-id") ?? "0";
    const display = this.getAttribute("current-display") || "Filesystem root";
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
    }
  }

  #onClick = (e) => {
    const el = e.target instanceof Element ? e.target : e.target?.parentElement;
    if (!el) return;

    const crumb = el.closest("lariv-breadcrumbs-item[href]");
    if (crumb && this.contains(crumb)) {
      e.preventDefault();
      e.stopPropagation();
      this.#reload(crumb.getAttribute("href"));
      return;
    }

    const link = el.closest("a[href]");
    if (link && this.contains(link) && (link.hasAttribute("data-lariv-reload") || link.closest("lariv-table-pagination"))) {
      e.preventDefault();
      e.stopPropagation();
      this.#reload(link.getAttribute("href"));
    }
  };

  #syncMultiSelection() {
    if (!this.hasAttribute("multi")) return;
    const forId = this.getAttribute("for");
    const target = forId ? document.getElementById(forId) : null;
    const values = target?.value;
    if (!Array.isArray(values)) return;
    const selected = new Set(values.map((v) => String(v)));
    for (const row of this.querySelectorAll("lariv-table-row[value]")) {
      row.toggleAttribute("data-selected", selected.has(String(row.getAttribute("value"))));
    }
  }

  async #reload(href) {
    if (!href || this.#loading) return;
    this.#loading = true;
    try {
      const result = await fetchFragment(href, { method: "GET" });
      if (!result) return;
      const currentView = this.querySelector("lariv-table")?.getAttribute("view");
      const next = formFromFragment(result.nodes);
      const host = this.closest("lariv-form");
      if (!next || !host) return;
      const nextTable = next.querySelector("lariv-table");
      if (nextTable && currentView) {
        const views = (nextTable.getAttribute("views") || "").split(",").map((s) => s.trim());
        if (views.includes(currentView)) nextTable.setAttribute("view", currentView);
      }
      host.replaceWith(next);
    } finally {
      this.#loading = false;
    }
  }
}

function formFromFragment(nodes) {
  for (const node of nodes) {
    if (node.nodeType !== 1) continue;
    if (node.localName === "lariv-form") return node;
    if (node.localName === "lariv-modal") {
      const inner = node.querySelector("lariv-form") || node.firstElementChild;
      if (inner) return inner;
    }
    const nested = node.querySelector("lariv-form");
    if (nested) return nested;
  }
  for (const node of nodes) {
    if (node.nodeType === 1) return node;
  }
  return null;
}

if (!customElements.get("lariv-fs-picker")) customElements.define("lariv-fs-picker", LarivFsPicker);

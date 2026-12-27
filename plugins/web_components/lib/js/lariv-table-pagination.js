import { fetchFragment } from "./lariv-runtime.js";
import { tableStorageKey } from "./lariv-table.js";
import "./lariv-icon.js";

function parsePage(raw) {
  const n = Number.parseInt(String(raw ?? "").trim(), 10);
  return Number.isInteger(n) && n > 0 ? String(n) : "";
}

function paginationStorageKey(el) {
  const table = el.closest("lariv-table");
  const key = table
    ? tableStorageKey(table)
    : ((el.getAttribute("storage-key") || el.getAttribute("id") || "").trim() || location.pathname);
  return key ? `lariv-table-page:${key}` : "";
}

function writeStorage(key, value) {
  try {
    localStorage.setItem(key, value);
  } catch {
    /* ignore storage failures */
  }
}

function removeStorage(key) {
  try {
    localStorage.removeItem(key);
  } catch {
    /* ignore storage failures */
  }
}

function savePage(key, page) {
  if (!key) return;
  const parsed = parsePage(page);
  if (!parsed || parsed === "1") removeStorage(key);
  else writeStorage(key, parsed);
}

function pageFromLink(a) {
  if (!a) return "";
  try {
    const href = a.getAttribute("href");
    if (href) {
      const fromUrl = parsePage(new URL(href, location.href).searchParams.get("page"));
      if (fromUrl) return fromUrl;
    }
  } catch {
    /* ignore invalid URL */
  }
  return parsePage(a.textContent);
}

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


class LarivTablePagination extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: flex; justify-content: flex-start; max-width: 100%; min-width: 0; padding: 0.5rem 0; box-sizing: border-box; font-family: Satoshi, sans-serif; }
[part="nav"] { display: flex; flex-wrap: nowrap; margin-inline: auto; max-width: 100%; overflow-x: auto; scrollbar-width: thin; }
::slotted(a), ::slotted([data-gap]), [part="page"] { flex: 0 0 auto; display: inline-flex; align-items: center; justify-content: center; height: 2rem; padding-inline: 0.75rem; margin-left: -1px; border: 1px solid var(--lariv-base-300, #e5e6e6); background: var(--lariv-base-100, #fff); color: var(--lariv-base-content, #1f2937); text-decoration: none; font-weight: 600; font-size: 0.875rem; cursor: pointer; white-space: nowrap; }
::slotted([data-gap]) { cursor: default; opacity: 0.6; }
:host-context([data-theme="dark"]) ::slotted(a), :host-context([data-theme="dark"]) ::slotted([data-gap]), :host-context([data-theme="dark"]) [part="page"] { border-color: var(--lariv-base-300, #15191e); background: var(--lariv-base-100, #1d232a); color: var(--lariv-base-content, #a6adbb); }
::slotted(a:first-child) { margin-left: 0; border-radius: 0.25rem 0 0 0.25rem; }
::slotted(a:last-child) { border-radius: 0 0.25rem 0.25rem 0; }
::slotted(a:only-child) { border-radius: 0.25rem; }
::slotted(a[data-current]), [part="page"][data-current] { background: var(--lariv-primary, #422ad5); color: var(--lariv-primary-content, #e0e7ff); border-color: var(--lariv-primary, #422ad5); }
:host-context([data-theme="dark"]) ::slotted(a[data-current]), :host-context([data-theme="dark"]) [part="page"][data-current] { background: var(--lariv-primary, #661ae6); border-color: var(--lariv-primary, #661ae6); }
</style>
<nav part="nav"><slot></slot></nav>`;

    const nav = this.shadowRoot.querySelector('[part="nav"]');
    const slot = this.shadowRoot.querySelector("slot");
    const iconForRel = { prev: "chevron-left", next: "chevron-right" };
    const syncNavIcons = () => {
      for (const [rel, name] of Object.entries(iconForRel)) {
        const a = this.querySelector(`a[rel="${rel}"]`);
        if (!a || a.querySelector("lariv-icon")) continue;
        a.innerHTML = `<lariv-icon name="${name}"></lariv-icon>`;
      }
    };
    const centerCurrent = () => {
      const current = this.querySelector("[data-current]");
      if (!current || nav.scrollWidth <= nav.clientWidth) return;
      nav.scrollLeft = current.offsetLeft - nav.offsetLeft - (nav.clientWidth - current.offsetWidth) / 2;
    };
    slot.addEventListener("slotchange", () => {
      syncNavIcons();
      requestAnimationFrame(centerCurrent);
    });
    syncNavIcons();
    requestAnimationFrame(centerCurrent);

    this.addEventListener("click", async (e) => {
      const a = e.target.closest("a[href]");
      if (!a || !this.contains(a)) return;
      const pageKey = paginationStorageKey(this);
      const nextPage = pageFromLink(a);
      if (pageKey && nextPage) savePage(pageKey, nextPage);
      if (this.closest("lariv-table")) return;
      e.preventDefault();
      const table = this.closest("lariv-table");
      const result = await fetchFragment(a.getAttribute("href"), { method: "GET" });
      if (!result) return;
      const next = result.nodes.reduce((found, node) => {
        if (found || node.nodeType !== 1) return found;
        if (node.localName === "lariv-table") return node;
        return node.querySelector("lariv-table");
      }, null);
      if (table && next) {
        const slot = table.getAttribute("slot");
        if (slot) next.setAttribute("slot", slot);
        table.replaceWith(next);
      }
    });
  }
}

if (!customElements.get("lariv-table-pagination")) customElements.define("lariv-table-pagination", LarivTablePagination);

import "./lariv-modal.js";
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


class LarivInputManyToMany extends HTMLElement {
  static formAssociated = true;

  constructor() {
    super();
    this.internals_ = this.attachInternals();
    this.attachShadow({ mode: "open" });
    this.#items = [];
  }

  #items;

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; position: relative; color: var(--lariv-base-content, #1f2937); font: inherit; font-family: Satoshi, sans-serif; }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }
label[part="label"] { display: flex; flex-direction: column; align-items: flex-start; gap: 0.25rem; font-size: 0.875rem; font-weight: 700; color: color-mix(in srgb, var(--lariv-base-content, #1f2937) 70%, transparent); }
:host-context([data-theme="dark"]) label[part="label"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 70%, transparent); }
[part="display"] { width: 100%; cursor: pointer; flex-wrap: wrap; gap: 0.5rem; box-sizing: border-box; min-height: 3rem; padding: 0.75rem; display: flex; align-items: center; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #1f2937) 20%, transparent); border-radius: 0.5rem; background: var(--lariv-base-100, #fff); color: var(--lariv-base-content, #1f2937); height: auto; }
:host-context([data-theme="dark"]) [part="display"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); background: var(--lariv-base-100, #1d232a); color: var(--lariv-base-content, #a6adbb); }
[part="chip"] { display: flex; align-items: center; gap: 0.25rem; max-width: 100%; padding: 0.25rem 0.5rem; background: var(--lariv-base-200, #f2f2f2); color: var(--lariv-base-content, #1f2937); border-radius: 0.5rem; }
:host-context([data-theme="dark"]) [part="chip"] { background: var(--lariv-base-200, #191e24); color: var(--lariv-base-content, #a6adbb); }
[part="add"], [part="remove"], [part="clear"] { display: inline-flex; align-items: center; justify-content: center; height: 2rem; padding-inline: 0.75rem; border-radius: 0.5rem; border: 1px solid transparent; background: transparent; color: var(--lariv-base-content, #1f2937); font: inherit; font-weight: 600; font-size: 0.875rem; cursor: pointer; }
:host-context([data-theme="dark"]) [part="add"], :host-context([data-theme="dark"]) [part="remove"], :host-context([data-theme="dark"]) [part="clear"] { color: var(--lariv-base-content, #a6adbb); }
[part="add"]:hover, [part="remove"]:hover, [part="clear"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #1f2937) 10%, transparent); }
:host-context([data-theme="dark"]) [part="add"]:hover, :host-context([data-theme="dark"]) [part="remove"]:hover, :host-context([data-theme="dark"]) [part="clear"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 10%, transparent); }
[part="clear"] { width: 2rem; padding: 0; }
[part="chip"] [part="remove"] { width: 2rem; padding: 0; }
[part="placeholder"] { opacity: 0.5; }
</style>
<label part="label">
  <span part="label-text"></span>
  <div part="display"></div>
</label>`;

    this.shadowRoot.querySelector('[part="label-text"]').textContent = this.getAttribute("label") || "";
    try {
      this.#items = JSON.parse(this.getAttribute("items") || "[]");
    } catch {
      this.#items = [];
    }
    this.#render();

    this.shadowRoot.querySelector('[part="display"]').addEventListener("click", (e) => {
      if (e.target.closest('[part="remove"]')) return;
      this.#openPicker();
    });

    this.addEventListener("lariv-toggle", (e) => {
      const { value, display } = e.detail || {};
      this.#toggle(value, display, e.detail?.color);
    });
    this.addEventListener("lariv-select", (e) => {
      const { value, display } = e.detail || {};
      if (value == null || value === "") return;
      const idx = this.#items.findIndex((i) => String(i.Key ?? i.value) === String(value));
      if (idx >= 0) return;
      this.#items.push(this.#item(value, display, e.detail?.color));
      this.#commitSelection();
    });
  }

  #item(value, display, color) {
    const item = { Key: value, Value: display ?? value };
    if (color) item.Color = color;
    return item;
  }

  #toggle(value, display, color) {
    const idx = this.#items.findIndex((i) => String(i.Key ?? i.value) === String(value));
    if (idx >= 0) this.#items.splice(idx, 1);
    else this.#items.push(this.#item(value, display, color));
    this.#commitSelection();
  }

  #commitSelection() {
    this.#render();
    this.dispatchEvent(new CustomEvent("lariv-selection-changed", {
      bubbles: true,
      detail: { name: this.getAttribute("name"), items: this.#items },
    }));
  }

  get value() {
    return this.#items.map((i) => i.Key ?? i.value);
  }

  #render() {
    const display = this.shadowRoot.querySelector('[part="display"]');
    display.innerHTML = "";
    if (!this.#items.length) {
      const ph = document.createElement("span");
      ph.setAttribute("part", "placeholder");
      ph.textContent = this.getAttribute("placeholder") || "";
      display.appendChild(ph);
    } else {
      for (const item of this.#items) {
        const chip = document.createElement("div");
        chip.setAttribute("part", "chip");
        const label = document.createElement("span");
        label.textContent = item.Value ?? item.display ?? item.Key ?? "";
        if (item.Color && /^#[0-9a-fA-F]{6}$/.test(item.Color)) {
          const swatch = document.createElement("span");
          swatch.setAttribute("part", "swatch");
          swatch.style.cssText = "width:0.75rem;height:0.75rem;border-radius:9999px;flex:none;background:" + item.Color;
          chip.append(swatch);
        }
        chip.append(label);
        const remove = document.createElement("button");
        remove.setAttribute("part", "remove");
        remove.type = "button";
        remove.setAttribute("aria-label", "Remove");
        remove.textContent = "×";
        chip.append(remove);
        chip.querySelector('[part="remove"]').addEventListener("click", (e) => {
          e.stopPropagation();
          this.#items = this.#items.filter((i) => i !== item);
          this.#commitSelection();
        });
        display.appendChild(chip);
      }
    }
    const fd = new FormData();
    const name = this.getAttribute("name") || "ids";
    for (const item of this.#items) fd.append(name, item.Key ?? item.value);
    this.internals_.setFormValue(fd);
  }

  async #openPicker() {
    const href = this.getAttribute("href");
    if (!href) return;
    const result = await fetchFragment(href, { method: "GET" });
    if (!result) return;
    for (const node of result.nodes) {
      if (node.nodeType === 1) {
        if (this.id) node.setAttribute("for", this.id);
        document.body.appendChild(node);
      }
    }
  }
}

if (!customElements.get("lariv-input-many-to-many")) customElements.define("lariv-input-many-to-many", LarivInputManyToMany);

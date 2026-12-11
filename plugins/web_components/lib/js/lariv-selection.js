/**
 * Holds the selected values for a list of rows.
 *
 * Rows opt in with <lariv-table-row multi for="{this id}" value="...">. Each click on such a row
 * dispatches lariv-toggle at this element, which adds or removes the row's value. The element then
 * dispatches lariv-selection-changed so rows can highlight and child <lariv-selection-action>
 * buttons can enable or disable themselves.
 */
export class LarivSelection extends HTMLElement {
  #items = new Map();

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
    this.addEventListener("lariv-toggle", (e) => this.#onToggle(e));
  }

  connectedCallback() {
    if (!this.shadowRoot.childElementCount) {
      this.shadowRoot.innerHTML = `<style>
:host { display: inline-flex; align-items: center; gap: 0.5rem; }
</style>
<slot></slot>`;
    }
    this.#sync();
  }

  get value() {
    return Array.from(this.#items.keys());
  }

  get items() {
    return this.#itemList();
  }

  restore(items) {
    this.#items.clear();
    for (const item of items || []) {
      const key = item?.Key ?? item?.key ?? item?.value;
      if (key === undefined || key === null) continue;
      const k = String(key);
      this.#items.set(k, item?.Value ?? item?.value ?? k);
    }
    this.#sync();
    this.dispatchEvent(new CustomEvent("lariv-selection-changed", {
      bubbles: true,
      detail: { name: this.id, items: this.#itemList(), restored: true },
    }));
  }

  #onToggle(e) {
    const { value, display } = e.detail || {};
    if (value === undefined || value === null) return;
    const key = String(value);
    if (this.#items.has(key)) this.#items.delete(key);
    else this.#items.set(key, display ?? key);
    this.#sync();
    this.dispatchEvent(new CustomEvent("lariv-selection-changed", {
      bubbles: true,
      detail: { name: this.id, items: this.#itemList() },
    }));
  }

  #itemList() {
    return Array.from(this.#items, ([Key, Value]) => ({ Key, Value }));
  }

  #sync() {
    const count = this.#items.size;
    for (const action of this.querySelectorAll("lariv-selection-action")) {
      action.toggleAttribute("disabled", count === 0);
    }
  }
}

if (!customElements.get("lariv-selection")) customElements.define("lariv-selection", LarivSelection);

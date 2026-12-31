import "./lariv-icon.js";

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
 * Renders child components as a reorderable list and serializes them as a JSON array.
 *
 * Each non-<template> child element becomes one draggable row with a grip handle.
 * - A single form-associated / native input child serializes to its value.
 * - A container child holding named inputs serializes to an object { [name]: value }.
 * - An optional <template> child enables a "+ Add" button to append new cloned rows.
 * - Add `removable` (or include a <template>) to show a per-row remove button.
 */
class LarivJsonList extends HTMLElement {
  static formAssociated = true;

  #template = null;
  #draggedRow = null;

  constructor() {
    super();
    this.internals_ = this.attachInternals();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;

    const initialItems = [];
    for (const child of [...this.children]) {
      if (child.localName === "template") {
        if (!this.#template) this.#template = child;
      } else {
        initialItems.push(child);
      }
    }

    this.shadowRoot.innerHTML = `<style>
:host { display: block; margin-block: 0.25rem; color: var(--lariv-color-0-text); font: inherit; font-family: Satoshi, sans-serif; }
:host([hidden]) { display: none; }
label[part="label"] { display: flex; flex-direction: column; align-items: flex-start; gap: 0.25rem; font-size: 0.875rem; font-weight: 700; margin-bottom: 0.25rem; color: inherit; }
label[part="label"]:empty { display: none; }
[part="rows"] { display: flex; flex-direction: column; gap: 0.5rem; }
[part="row"] { display: flex; align-items: stretch; gap: 0.375rem; }
[part="row"][data-dragging] { opacity: 0.4; }
[part="item"] { flex: 1; min-width: 0; }
[part="handle"] { display: block; flex: none; align-self: stretch; width: 1.25rem; min-height: 2.25rem; padding: 0; border: 0; background-color: transparent; background-image: radial-gradient(currentColor 1.25px, transparent 1.25px); background-size: 6px 6px; background-position: center; color: inherit; font-style: italic; cursor: grab; touch-action: none; }
[part="handle"]:hover { color: var(--lariv-color-0-text); }
[part="handle"]:active { cursor: grabbing; }
[part="handle"]:focus-visible { outline: 2px solid var(--lariv-selection-4); outline-offset: 2px; border-radius: 0.25rem; }
[part="remove"] { display: inline-flex; align-items: center; justify-content: center; flex: none; align-self: center; width: 2.25rem; height: 2.25rem; padding: 0; border-radius: 0.375rem; border: 1px solid var(--lariv-color-3); background: transparent; color: var(--lariv-color-0-text); cursor: pointer; }
[part="remove"]:hover { background: var(--lariv-color-1); }
[part="remove"] lariv-icon { width: 1.125rem; height: 1.125rem; }
[part="add"] { display: inline-flex; align-items: center; justify-content: center; height: 2rem; margin-top: 0.5rem; padding-inline: 0.75rem; border-radius: 0.375rem; border: 1px solid var(--lariv-color-3); background: transparent; color: var(--lariv-color-0-text); font: inherit; font-weight: 600; font-size: 0.875rem; cursor: pointer; }
[part="add"]:hover { background: var(--lariv-color-1); }
[part="add"][hidden] { display: none; }
</style>
<label part="label"></label>
<div part="rows"></div>
<button part="add" type="button" hidden></button>`;

    this.shadowRoot.querySelector('[part="label"]').textContent = this.getAttribute("label") || "";

    const rows = this.shadowRoot.querySelector('[part="rows"]');
    rows.addEventListener("drop", (e) => {
      if (this.#draggedRow) {
        e.preventDefault();
        e.stopPropagation();
      }
    });

    const syncHandler = () => this.#sync();
    rows.addEventListener("input", syncHandler);
    rows.addEventListener("change", syncHandler);
    rows.addEventListener("lariv-selection-changed", syncHandler);
    rows.addEventListener("lariv-select", syncHandler);

    const addBtn = this.shadowRoot.querySelector('[part="add"]');
    if (this.#template) {
      addBtn.textContent = this.getAttribute("add-label") || "+ Add";
      addBtn.hidden = false;
      addBtn.addEventListener("click", () => {
        const frag = this.#template.content.cloneNode(true);
        const child = frag.firstElementChild;
        if (!child) return;
        this.#addRow(child);
        this.#sync();
      });
    }

    for (const item of initialItems) {
      this.#addRow(item);
    }
    this.#sync();
  }

  get items() {
    const rows = this.shadowRoot?.querySelector('[part="rows"]');
    if (!rows) return [];
    const out = [];
    for (const row of rows.querySelectorAll(':scope > [part="row"]')) {
      const child = row.querySelector(':scope > [part="item"]')?.firstElementChild;
      if (!child) continue;
      out.push(this.#serializeItem(child));
    }
    return out;
  }

  get value() {
    return JSON.stringify(this.items);
  }

  #addRow(childEl) {
    const rows = this.shadowRoot.querySelector('[part="rows"]');
    const row = document.createElement("div");
    row.setAttribute("part", "row");

    const handle = document.createElement("button");
    handle.setAttribute("part", "handle");
    handle.type = "button";
    handle.setAttribute("aria-label", "Drag to reorder");

    handle.addEventListener("pointerdown", () => {
      row.draggable = true;
    });
    handle.addEventListener("pointerup", () => {
      row.draggable = false;
    });
    handle.addEventListener("keydown", (e) => {
      if (e.key === "ArrowUp" && row.previousElementSibling) {
        e.preventDefault();
        rows.insertBefore(row, row.previousElementSibling);
        handle.focus();
        this.#sync();
      } else if (e.key === "ArrowDown" && row.nextElementSibling) {
        e.preventDefault();
        rows.insertBefore(row.nextElementSibling, row);
        handle.focus();
        this.#sync();
      }
    });

    row.addEventListener("dragstart", (e) => {
      if (e.target !== row) return;
      if (!row.draggable) {
        e.preventDefault();
        return;
      }
      e.stopPropagation();
      this.#draggedRow = row;
      row.setAttribute("data-dragging", "");
      if (e.dataTransfer) {
        e.dataTransfer.effectAllowed = "move";
        e.dataTransfer.setData("text/plain", "");
      }
    });
    row.addEventListener("dragover", (e) => {
      if (!this.#draggedRow || this.#draggedRow === row) return;
      e.preventDefault();
      e.stopPropagation();
      if (e.dataTransfer) e.dataTransfer.dropEffect = "move";
      const rect = row.getBoundingClientRect();
      const after = e.clientY > rect.top + rect.height / 2;
      rows.insertBefore(this.#draggedRow, after ? row.nextElementSibling : row);
    });
    row.addEventListener("dragend", (e) => {
      if (e.target !== row) return;
      e.stopPropagation();
      row.draggable = false;
      row.removeAttribute("data-dragging");
      this.#draggedRow = null;
      this.#sync();
      this.dispatchEvent(new Event("change", { bubbles: true }));
    });

    const itemWrap = document.createElement("div");
    itemWrap.setAttribute("part", "item");
    itemWrap.append(childEl);

    row.append(handle, itemWrap);

    if (this.hasAttribute("removable") || this.#template) {
      const remove = document.createElement("button");
      remove.setAttribute("part", "remove");
      remove.type = "button";
      remove.setAttribute("aria-label", "Remove item");
      const removeIcon = document.createElement("lariv-icon");
      removeIcon.setAttribute("name", "x");
      remove.append(removeIcon);
      remove.addEventListener("click", () => {
        row.remove();
        this.#sync();
      });
      row.append(remove);
    }

    rows.appendChild(row);
  }

  #readControlValue(el) {
    if (el.localName === "lariv-json-object") {
      return el.object;
    }
    if (el.localName === "lariv-json-list") {
      return el.items;
    }
    if (typeof el.formEntries === "function") {
      const obj = {};
      for (const [k, v] of el.formEntries()) obj[k] = v;
      return obj;
    }
    if (el.localName === "input" && el.type === "checkbox") {
      return el.checked;
    }
    const shadowControl = el.shadowRoot?.querySelector('[part="control"]');
    if (shadowControl?.type === "checkbox") {
      return shadowControl.checked;
    }
    if (typeof el.value !== "undefined") {
      return el.value;
    }
    return el.getAttribute("value") ?? el.textContent.trim();
  }

  #isValueControl(el) {
    return Boolean(el.constructor?.formAssociated)
      || el.localName === "input"
      || el.localName === "select"
      || el.localName === "textarea";
  }

  #serializeItem(child) {
    if (this.#isValueControl(child)) {
      return this.#readControlValue(child);
    }

    const fields = [];
    const collect = (node) => {
      for (const el of node.children) {
        if (this.#isValueControl(el)) {
          fields.push(el);
          continue;
        }
        collect(el);
      }
    };
    collect(child);

    if (fields.length === 0) {
      return child.getAttribute("value") ?? child.textContent.trim();
    }

    const obj = {};
    for (const el of fields) {
      if (typeof el.formEntries === "function") {
        for (const [k, v] of el.formEntries()) obj[k] = v;
        continue;
      }
      const name = el.getAttribute("name");
      if (!name) continue;
      const val = this.#readControlValue(el);
      if (Object.prototype.hasOwnProperty.call(obj, name)) {
        if (Array.isArray(obj[name])) obj[name].push(val);
        else obj[name] = [obj[name], val];
      } else {
        obj[name] = val;
      }
    }
    return Object.keys(obj).length > 0 ? obj : this.#readControlValue(fields[0]);
  }

  #sync() {
    const json = this.value;
    this.internals_.setFormValue(json);
    this.setAttribute("value", json);
  }
}

if (!customElements.get("lariv-json-list")) {
  customElements.define("lariv-json-list", LarivJsonList);
}

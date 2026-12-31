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

class LarivInputKeyValue extends HTMLElement {
  static formAssociated = true;

  constructor() {
    super();
    this.internals_ = this.attachInternals();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; color: var(--lariv-color-0-text); font: inherit; font-family: Satoshi, sans-serif; }
label[part="label"] { display: flex; flex-direction: column; align-items: flex-start; gap: 0.25rem; font-size: 0.875rem; font-weight: 700; margin-bottom: 0.25rem; color: inherit; }
[part="rows"] { display: flex; flex-direction: column; gap: 0.375rem; }
[part="row"] { display: flex; gap: 0.375rem; align-items: center; }
[part="control"], [part="key"], [part="value"] { flex: 1; min-width: 0; box-sizing: border-box; height: 2.5rem; padding: 0.5rem 0.75rem; border: 1px solid var(--lariv-color-3); border-radius: 0.375rem; background: var(--lariv-color-0); color: var(--lariv-color-0-text); font: inherit; }
[part="key"]:focus, [part="value"]:focus { outline: 2px solid var(--lariv-selection-4); outline-offset: 2px; }
[part="add"] { display: inline-flex; align-items: center; justify-content: center; height: 2rem; margin-top: 0.375rem; padding-inline: 0.75rem; border-radius: 0.375rem; border: 1px solid var(--lariv-color-3); background: transparent; color: var(--lariv-color-0-text); font: inherit; font-weight: 600; font-size: 0.875rem; cursor: pointer; }
[part="action"] { display: inline-flex; align-items: center; justify-content: center; flex: none; width: 2.25rem; height: 2.25rem; padding: 0; border-radius: 0.375rem; border: 1px solid var(--lariv-color-3); background: transparent; color: var(--lariv-color-0-text); cursor: pointer; }
[part="add"]:hover, [part="action"]:hover { background: var(--lariv-color-1); }
[part="action"] lariv-icon, [part="handle"] lariv-icon { width: 1.125rem; height: 1.125rem; }
[part="handle"] { display: inline-flex; align-items: center; justify-content: center; flex: none; width: 1.75rem; height: 2.25rem; padding: 0; border: 0; background: transparent; color: inherit; font-style: italic; cursor: grab; touch-action: none; }
[part="handle"]:hover { color: var(--lariv-color-0-text); }
[part="handle"]:active { cursor: grabbing; }
[part="row"][data-dragging] { opacity: 0.4; }
</style>
<label part="label"></label>
<div part="rows"></div>
<button part="add" type="button">+ Add</button>`;

    this.shadowRoot.querySelector('[part="label"]').textContent = this.getAttribute("label") || "";
    let initial = [];
    try {
      const raw = this.getAttribute("value") || this.getAttribute("items") || "[]";
      initial = JSON.parse(raw);
    } catch {
      initial = [];
    }
    const rows = this.shadowRoot.querySelector('[part="rows"]');
    let draggedRow = null;
    rows.addEventListener("drop", (e) => {
      if (draggedRow) e.preventDefault();
    });
    const sync = () => {
      const pairs = [];
      for (const row of rows.querySelectorAll('[part="row"]')) {
        const k = row.querySelector('[part="key"]').value;
        const v = row.querySelector('[part="value"]').value;
        if (k.trim() === "" && v.trim() === "") continue;
        pairs.push([k, v]);
      }
      const json = JSON.stringify(pairs);
      this.internals_.setFormValue(json);
      this.setAttribute("value", json);
    };
    const addRow = (key = "", value = "") => {
      const row = document.createElement("div");
      row.setAttribute("part", "row");

      const handle = document.createElement("button");
      handle.setAttribute("part", "handle");
      handle.type = "button";
      handle.setAttribute("aria-label", "Drag to reorder");
      const handleIcon = document.createElement("lariv-icon");
      handleIcon.setAttribute("name", "grip-vertical");
      handle.append(handleIcon);
      handle.addEventListener("pointerdown", () => {
        row.draggable = true;
      });
      handle.addEventListener("pointerup", () => {
        row.draggable = false;
      });

      row.addEventListener("dragstart", (e) => {
        if (!row.draggable) {
          e.preventDefault();
          return;
        }
        draggedRow = row;
        row.setAttribute("data-dragging", "");
        if (e.dataTransfer) {
          e.dataTransfer.effectAllowed = "move";
          e.dataTransfer.setData("text/plain", "");
        }
      });
      row.addEventListener("dragover", (e) => {
        if (!draggedRow || draggedRow === row) return;
        e.preventDefault();
        if (e.dataTransfer) e.dataTransfer.dropEffect = "move";
        const rect = row.getBoundingClientRect();
        const after = e.clientY > rect.top + rect.height / 2;
        rows.insertBefore(draggedRow, after ? row.nextElementSibling : row);
      });
      row.addEventListener("dragend", () => {
        row.draggable = false;
        row.removeAttribute("data-dragging");
        draggedRow = null;
        sync();
      });

      const keyInput = document.createElement("input");
      keyInput.setAttribute("part", "key");
      keyInput.type = "text";
      keyInput.placeholder = "Key";
      keyInput.value = key;
      keyInput.addEventListener("input", sync);

      const valInput = document.createElement("input");
      valInput.setAttribute("part", "value");
      valInput.type = "text";
      valInput.placeholder = "Value";
      valInput.value = value;
      valInput.addEventListener("input", sync);

      const remove = document.createElement("button");
      remove.setAttribute("part", "action");
      remove.type = "button";
      remove.setAttribute("aria-label", "Remove");
      const removeIcon = document.createElement("lariv-icon");
      removeIcon.setAttribute("name", "x");
      remove.append(removeIcon);
      remove.addEventListener("click", () => {
        row.remove();
        sync();
      });

      row.append(handle, keyInput, valInput, remove);
      rows.appendChild(row);
      sync();
    };
    this.shadowRoot.querySelector('[part="add"]').addEventListener("click", () => addRow());
    if (Array.isArray(initial) && initial.length) {
      for (const p of initial) {
        if (Array.isArray(p)) {
          addRow(String(p[0] ?? ""), String(p[1] ?? ""));
        } else if (p && typeof p === "object") {
          addRow(String(p.key ?? p.Key ?? ""), String(p.value ?? p.Value ?? ""));
        }
      }
    } else if (initial && typeof initial === "object" && !Array.isArray(initial) && Object.keys(initial).length) {
      for (const [k, v] of Object.entries(initial)) addRow(k, String(v ?? ""));
    } else {
      addRow();
    }
    sync();
  }

  get value() {
    return this.getAttribute("value") || "[]";
  }
}

if (!customElements.get("lariv-input-key-value")) customElements.define("lariv-input-key-value", LarivInputKeyValue);

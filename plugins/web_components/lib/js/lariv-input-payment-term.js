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

class LarivInputPaymentTerm extends HTMLElement {
  static formAssociated = true;

  constructor() {
    super();
    this.internals_ = this.attachInternals();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; color: var(--lariv-base-content, #1f2937); font: inherit; font-family: Satoshi, sans-serif; }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }
label[part="label"] { display: flex; flex-direction: column; align-items: flex-start; gap: 0.25rem; font-size: 0.875rem; font-weight: 700; margin-bottom: 0.25rem; color: color-mix(in srgb, var(--lariv-base-content, #1f2937) 70%, transparent); }
:host-context([data-theme="dark"]) label[part="label"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 70%, transparent); }
[part="rows"] { display: flex; flex-direction: column; gap: 0.375rem; }
[part="row"] { display: flex; flex-wrap: wrap; gap: 0.375rem; align-items: center; }
[part="control"] { flex: 1; min-width: 7rem; box-sizing: border-box; height: 2.5rem; padding: 0.5rem 0.75rem; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #1f2937) 20%, transparent); border-radius: 0.375rem; background: var(--lariv-base-100, #fff); color: var(--lariv-base-content, #1f2937); font: inherit; }
:host-context([data-theme="dark"]) [part="control"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); background: var(--lariv-base-100, #1d232a); color: var(--lariv-base-content, #a6adbb); }
[part="control"]:focus { outline: 2px solid var(--lariv-primary, #570df8); outline-offset: 2px; }
:host-context([data-theme="dark"]) [part="control"]:focus { outline-color: var(--lariv-primary, #661ae6); }
[part="add"] { display: inline-flex; align-items: center; justify-content: center; height: 2rem; margin-top: 0.375rem; padding-inline: 0.75rem; border-radius: 0.375rem; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #1f2937) 20%, transparent); background: transparent; color: var(--lariv-base-content, #1f2937); font: inherit; font-weight: 600; font-size: 0.875rem; cursor: pointer; }
:host-context([data-theme="dark"]) [part="add"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); color: var(--lariv-base-content, #a6adbb); }
[part="action"] { display: inline-flex; align-items: center; justify-content: center; flex: none; width: 2.25rem; height: 2.25rem; padding: 0; border-radius: 0.375rem; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #1f2937) 20%, transparent); background: transparent; color: var(--lariv-base-content, #1f2937); cursor: pointer; }
:host-context([data-theme="dark"]) [part="action"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); color: var(--lariv-base-content, #a6adbb); }
[part="add"]:hover, [part="action"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #1f2937) 10%, transparent); }
:host-context([data-theme="dark"]) [part="add"]:hover, :host-context([data-theme="dark"]) [part="action"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 10%, transparent); }
[part="action"] lariv-icon, [part="handle"] lariv-icon { width: 1.125rem; height: 1.125rem; }
[part="handle"] { display: inline-flex; align-items: center; justify-content: center; flex: none; width: 1.75rem; height: 2.25rem; padding: 0; border: 0; background: transparent; color: color-mix(in srgb, var(--lariv-base-content, #1f2937) 50%, transparent); cursor: grab; touch-action: none; }
:host-context([data-theme="dark"]) [part="handle"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 50%, transparent); }
[part="handle"]:hover { color: var(--lariv-base-content, #1f2937); }
:host-context([data-theme="dark"]) [part="handle"]:hover { color: var(--lariv-base-content, #a6adbb); }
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
      if (!Array.isArray(initial)) initial = [];
    } catch {
      initial = [];
    }

    const rows = this.shadowRoot.querySelector('[part="rows"]');
    let draggedRow = null;
    rows.addEventListener("drop", (e) => {
      if (draggedRow) e.preventDefault();
    });

    const sync = () => {
      const items = [];
      for (const row of rows.querySelectorAll('[part="row"]')) {
        const dateKind = row.querySelector('[data-field="date_kind"]').value;
        const dueVal = row.querySelector('[data-field="due_val"]').value.trim();
        const amountKind = row.querySelector('[data-field="amount_kind"]').value;
        const amountVal = row.querySelector('[data-field="amount_val"]').value.trim();
        if (dueVal === "" && amountVal === "") continue;
        items.push({
          date_kind: dateKind,
          due_date: dateKind === "absolute" ? dueVal : "",
          due_days: dateKind === "relative" ? dueVal : "",
          amount_kind: amountKind,
          amount: amountKind === "absolute" ? amountVal : "",
          amount_percentage: amountKind === "percentage" ? amountVal : "",
        });
      }
      const json = JSON.stringify(items);
      this.internals_.setFormValue(json);
      this.setAttribute("value", json);
    };

    const addRow = (item = {}) => {
      const dateKindVal = item.date_kind === "absolute" ? "absolute" : "relative";
      const amountKindVal = item.amount_kind === "absolute" ? "absolute" : "percentage";
      const dueInitial = dateKindVal === "absolute" ? (item.due_date || "") : (item.due_days || "");
      const amountInitial = amountKindVal === "absolute" ? (item.amount || "") : (item.amount_percentage || "");

      const row = document.createElement("div");
      row.setAttribute("part", "row");

      const handle = document.createElement("span");
      handle.setAttribute("part", "handle");
      handle.setAttribute("aria-label", "Drag to reorder");
      handle.innerHTML = `<lariv-icon name="grip-vertical"></lariv-icon>`;
      handle.addEventListener("pointerdown", () => { row.draggable = true; });
      handle.addEventListener("pointerup", () => { row.draggable = false; });

      const dateKindSel = document.createElement("select");
      dateKindSel.setAttribute("part", "control");
      dateKindSel.dataset.field = "date_kind";
      dateKindSel.innerHTML = `<option value="relative">Relative (days)</option><option value="absolute">Absolute (date)</option>`;
      dateKindSel.value = dateKindVal;

      const dueInput = document.createElement("input");
      dueInput.setAttribute("part", "control");
      dueInput.dataset.field = "due_val";
      const configureDueInput = (kind, val) => {
        if (kind === "absolute") {
          dueInput.type = "date";
          dueInput.removeAttribute("min");
          dueInput.removeAttribute("step");
          dueInput.placeholder = "";
        } else {
          dueInput.type = "number";
          dueInput.min = "0";
          dueInput.step = "1";
          dueInput.placeholder = "Days";
        }
        dueInput.value = val;
      };
      configureDueInput(dateKindVal, dueInitial);

      dateKindSel.addEventListener("change", () => {
        configureDueInput(dateKindSel.value, "");
        sync();
      });
      dueInput.addEventListener("input", sync);

      const amountKindSel = document.createElement("select");
      amountKindSel.setAttribute("part", "control");
      amountKindSel.dataset.field = "amount_kind";
      amountKindSel.innerHTML = `<option value="percentage">Percentage (%)</option><option value="absolute">Fixed amount</option>`;
      amountKindSel.value = amountKindVal;

      const amountInput = document.createElement("input");
      amountInput.setAttribute("part", "control");
      amountInput.dataset.field = "amount_val";
      amountInput.type = "number";
      amountInput.min = "0";
      amountInput.step = "any";
      const configureAmountInput = (kind, val) => {
        amountInput.placeholder = kind === "percentage" ? "%" : "Amount";
        amountInput.value = val;
      };
      configureAmountInput(amountKindVal, amountInitial);

      amountKindSel.addEventListener("change", () => {
        configureAmountInput(amountKindSel.value, "");
        sync();
      });
      amountInput.addEventListener("input", sync);

      const remove = document.createElement("button");
      remove.setAttribute("part", "action");
      remove.type = "button";
      remove.setAttribute("aria-label", "Remove");
      remove.innerHTML = `<lariv-icon name="trash"></lariv-icon>`;
      remove.addEventListener("click", () => {
        row.remove();
        sync();
      });

      row.addEventListener("dragstart", (e) => {
        draggedRow = row;
        row.dataset.dragging = "";
        if (e.dataTransfer) {
          e.dataTransfer.effectAllowed = "move";
          e.dataTransfer.setData("text/plain", "");
        }
      });
      row.addEventListener("dragover", (e) => {
        if (!draggedRow || draggedRow === row) return;
        e.preventDefault();
        const rect = row.getBoundingClientRect();
        const after = e.clientY >= rect.top + rect.height / 2;
        rows.insertBefore(draggedRow, after ? row.nextSibling : row);
      });
      row.addEventListener("dragend", () => {
        row.draggable = false;
        delete row.dataset.dragging;
        draggedRow = null;
        sync();
      });

      row.append(handle, dateKindSel, dueInput, amountKindSel, amountInput, remove);
      rows.appendChild(row);
    };

    for (const item of initial) {
      addRow(item || {});
    }
    sync();

    this.shadowRoot.querySelector('[part="add"]').addEventListener("click", () => {
      addRow();
      sync();
    });
  }
}

if (!customElements.get("lariv-input-payment-term")) {
  customElements.define("lariv-input-payment-term", LarivInputPaymentTerm);
}

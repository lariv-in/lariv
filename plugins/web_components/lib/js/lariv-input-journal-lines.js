import "./lariv-icon.js";
import "./lariv-input-foreign-key.js";
import "./lariv-input-number.js";

class LarivInputJournalLines extends HTMLElement {
  static formAssociated = true;

  #rowSeq = 0;

  constructor() {
    super();
    this.internals_ = this.attachInternals();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; margin-block: 0.25rem; color: var(--lariv-base-content, #18181b); font: inherit; font-family: Satoshi, sans-serif; }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }
label[part="label"] { display: flex; flex-direction: column; align-items: flex-start; gap: 0.25rem; font-size: 0.875rem; font-weight: 700; padding: 0; margin-bottom: 0.25rem; color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent); }
:host-context([data-theme="dark"]) label[part="label"] { color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent); }
[part="rows"] { display: flex; flex-direction: column; gap: 0.5rem; }
::slotted([data-row]) { display: flex; flex-wrap: wrap; gap: 0.5rem; align-items: flex-end; }
[part="footer"] { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0.75rem; margin-top: 0.5rem; }
[part="add"] { display: inline-flex; align-items: center; justify-content: center; gap: 0.25rem; height: 2rem; padding-inline: 0.75rem; border-radius: 0.25rem; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 20%, transparent); background: transparent; color: var(--lariv-base-content, #18181b); font: inherit; font-weight: 600; font-size: 0.875rem; cursor: pointer; }
:host-context([data-theme="dark"]) [part="add"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); color: var(--lariv-base-content, #a6adbb); }
[part="add"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #18181b) 10%, transparent); }
[part="summary"] { font-size: 0.8125rem; opacity: 0.8; }
</style>
<label part="label"></label>
<div part="rows"><slot></slot></div>
<div part="footer">
  <button part="add" type="button">+ Add line</button>
  <span part="summary"></span>
</div>`;

    this.shadowRoot.querySelector('[part="label"]').textContent = this.getAttribute("label") || "Journal Lines";
    this.shadowRoot.querySelector('[part="add"]').addEventListener("click", () => {
      this.#addRow();
      this.#sync();
    });

    const syncHandler = () => this.#sync();
    this.addEventListener("input", syncHandler);
    this.addEventListener("change", syncHandler);
    this.addEventListener("lariv-selection-changed", syncHandler);
    this.addEventListener("lariv-select", syncHandler);

    let items = [];
    try {
      const parsed = JSON.parse(this.getAttribute("items") || this.getAttribute("value") || "[]");
      if (Array.isArray(parsed)) items = parsed;
    } catch {
      items = [];
    }

    if (items.length > 0) {
      for (const item of items) {
        const amt = Number.parseFloat(item?.amount ?? "0");
        const debit = Number.isFinite(amt) && amt > 0 ? String(amt) : "";
        const credit = Number.isFinite(amt) && amt < 0 ? String(-amt) : "";
        this.#addRow(item?.account_id ?? "", item?.account_display ?? "", debit, credit);
      }
    } else if (!this.hasAttribute("optional")) {
      this.#addRow();
      this.#addRow();
    }
    this.#sync();
  }

  get value() {
    const out = [];
    for (const row of this.querySelectorAll(":scope > [data-row]")) {
      const fkey = row.querySelector("lariv-input-foreign-key");
      const debitEl = row.querySelector('[data-field="debit"]');
      const creditEl = row.querySelector('[data-field="credit"]');
      const rawId = (fkey?.value || "").trim();
      const debit = Number.parseFloat(debitEl?.value || "0") || 0;
      const credit = Number.parseFloat(creditEl?.value || "0") || 0;
      if (!rawId && debit === 0 && credit === 0) continue;
      const accountId = Number.parseInt(rawId, 10);
      const amount = debit > 0 ? String(debit) : (credit > 0 ? String(-credit) : "0");
      const line = {
        account_id: Number.isFinite(accountId) && accountId > 0 ? accountId : 0,
        amount,
      };
      // Echo the account label so a form re-rendered with this value shows the
      // account's code and name, not the bare id the picker falls back to.
      const display = (fkey?.getAttribute("display") || "").trim();
      if (display) line.account_display = display;
      out.push(line);
    }
    return JSON.stringify(out);
  }

  #addRow(accountId = "", accountDisplay = "", debit = "", credit = "") {
    const seq = ++this.#rowSeq;
    const baseId = this.id || this.getAttribute("name") || "journal-lines";
    const fkId = `${baseId}_account_${seq}`;
    const accountHref = this.getAttribute("account-href") || "/dashboard/finance/accounts/select?leaf=1";
    const sep = accountHref.includes("?") ? "&" : "?";

    const row = document.createElement("div");
    row.setAttribute("data-row", "");

    const fkey = document.createElement("lariv-input-foreign-key");
    fkey.id = fkId;
    fkey.setAttribute("label", "Account");
    fkey.setAttribute("placeholder", "Select account…");
    fkey.setAttribute("href", `${accountHref}${sep}for=${encodeURIComponent(fkId)}`);
    if (accountId !== "" && accountId !== 0 && accountId != null) {
      fkey.setAttribute("value", String(accountId));
    }
    if (accountDisplay) fkey.setAttribute("display", accountDisplay);
    fkey.style.flex = "1 1 15rem";
    fkey.style.minWidth = "0";

    const debitInput = document.createElement("lariv-input-number");
    debitInput.setAttribute("data-field", "debit");
    debitInput.setAttribute("label", "Debit");
    debitInput.setAttribute("min", "0");
    debitInput.setAttribute("step", "0.01");
    if (debit) debitInput.setAttribute("value", debit);
    debitInput.style.flex = "0 1 8rem";

    const creditInput = document.createElement("lariv-input-number");
    creditInput.setAttribute("data-field", "credit");
    creditInput.setAttribute("label", "Credit");
    creditInput.setAttribute("min", "0");
    creditInput.setAttribute("step", "0.01");
    if (credit) creditInput.setAttribute("value", credit);
    creditInput.style.flex = "0 1 8rem";

    debitInput.addEventListener("input", () => {
      if ((Number.parseFloat(debitInput.value || "0") || 0) > 0) {
        creditInput.value = "";
        creditInput.removeAttribute("value");
      }
      this.#sync();
    });
    creditInput.addEventListener("input", () => {
      if ((Number.parseFloat(creditInput.value || "0") || 0) > 0) {
        debitInput.value = "";
        debitInput.removeAttribute("value");
      }
      this.#sync();
    });

    const remove = document.createElement("button");
    remove.type = "button";
    remove.setAttribute("aria-label", "Remove line");
    remove.style.cssText = "display:inline-flex;align-items:center;justify-content:center;flex:none;width:2.5rem;height:2.5rem;margin-block:0.25rem;padding:0;border-radius:0.25rem;border:1px solid color-mix(in srgb, currentColor 20%, transparent);background:transparent;color:inherit;cursor:pointer;";
    const icon = document.createElement("lariv-icon");
    icon.setAttribute("name", "x");
    icon.style.cssText = "width:1.25rem;height:1.25rem;";
    remove.append(icon);
    remove.addEventListener("click", () => {
      row.remove();
      if (!this.hasAttribute("optional") && this.querySelectorAll(":scope > [data-row]").length === 0) {
        this.#addRow();
      }
      this.#sync();
    });

    row.append(fkey, debitInput, creditInput, remove);
    this.appendChild(row);
  }

  #sync() {
    const val = this.value;
    this.internals_.setFormValue(val);
    this.setAttribute("value", val);
    let totalD = 0;
    let totalC = 0;
    for (const row of this.querySelectorAll(":scope > [data-row]")) {
      totalD += Number.parseFloat(row.querySelector('[data-field="debit"]')?.value || "0") || 0;
      totalC += Number.parseFloat(row.querySelector('[data-field="credit"]')?.value || "0") || 0;
    }
    const diff = totalD - totalC;
    const summary = this.shadowRoot.querySelector('[part="summary"]');
    if (summary) {
      summary.textContent = `Debit: ${totalD.toFixed(2)} · Credit: ${totalC.toFixed(2)} · Diff: ${diff.toFixed(2)}`;
    }
  }
}

if (!customElements.get("lariv-input-journal-lines")) {
  customElements.define("lariv-input-journal-lines", LarivInputJournalLines);
}

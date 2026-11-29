import "./lariv-icon.js";
import "./lariv-input-foreign-key.js";
import "./lariv-input-text.js";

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

class LarivInputJournalTemplate extends HTMLElement {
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
[part="add"] { display: inline-flex; align-items: center; justify-content: center; gap: 0.25rem; margin-top: 0.5rem; height: 2rem; padding-inline: 0.75rem; border-radius: 0.25rem; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 20%, transparent); background: transparent; color: var(--lariv-base-content, #18181b); font: inherit; font-weight: 600; font-size: 0.875rem; cursor: pointer; }
:host-context([data-theme="dark"]) [part="add"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); color: var(--lariv-base-content, #a6adbb); }
[part="add"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #18181b) 10%, transparent); }
:host-context([data-theme="dark"]) [part="add"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 10%, transparent); }
</style>
<label part="label"></label>
<div part="rows"><slot></slot></div>
<button part="add" type="button">+ Add line</button>`;

    this.shadowRoot.querySelector('[part="label"]').textContent = this.getAttribute("label") || "";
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
        this.#addRow(
          item?.account_id ?? "",
          item?.account_display ?? "",
          item?.formula ?? "",
        );
      }
    } else {
      this.#addRow();
    }
    this.#sync();
  }

  get value() {
    const out = [];
    for (const row of this.querySelectorAll(":scope > [data-row]")) {
      const fkey = row.querySelector("lariv-input-foreign-key");
      const formulaInput = row.querySelector("lariv-input-text");
      const rawId = (fkey?.value || "").trim();
      const formula = (formulaInput?.value || "").trim();
      if (!rawId && !formula) continue;
      const accountId = Number.parseInt(rawId, 10);
      out.push({
        account_id: Number.isFinite(accountId) && accountId > 0 ? accountId : 0,
        formula,
      });
    }
    return JSON.stringify(out);
  }

  #addRow(accountId = "", accountDisplay = "", formula = "") {
    const seq = ++this.#rowSeq;
    const baseId = this.id || this.getAttribute("name") || "journal-template";
    const fkId = `${baseId}_account_${seq}`;
    const accountHref = this.getAttribute("account-href") || "/dashboard/finance/accounts/select?leaf=1";
    const sep = accountHref.includes("?") ? "&" : "?";

    const row = document.createElement("div");
    row.setAttribute("data-row", "");

    const fkey = document.createElement("lariv-input-foreign-key");
    fkey.id = fkId;
    fkey.setAttribute("label", this.getAttribute("account-label") || "Account");
    fkey.setAttribute("placeholder", this.getAttribute("account-placeholder") || "Select account…");
    fkey.setAttribute("href", `${accountHref}${sep}for=${encodeURIComponent(fkId)}`);
    if (accountId !== "" && accountId !== 0 && accountId != null) {
      fkey.setAttribute("value", String(accountId));
    }
    if (accountDisplay) {
      fkey.setAttribute("display", accountDisplay);
    }
    fkey.style.flex = "1 1 16rem";
    fkey.style.minWidth = "0";

    const formulaInput = document.createElement("lariv-input-text");
    formulaInput.setAttribute("label", this.getAttribute("formula-label") || "Amount Formula");
    formulaInput.setAttribute("placeholder", this.getAttribute("formula-placeholder") || "Formula expression");
    if (formula) {
      formulaInput.setAttribute("value", formula);
    }
    formulaInput.style.flex = "1 1 12rem";
    formulaInput.style.minWidth = "0";

    const remove = document.createElement("button");
    remove.type = "button";
    remove.setAttribute("data-remove", "");
    remove.setAttribute("aria-label", "Remove line");
    remove.style.cssText = "display:inline-flex;align-items:center;justify-content:center;flex:none;width:2.5rem;height:2.5rem;margin-block:0.25rem;padding:0;border-radius:0.25rem;border:1px solid color-mix(in srgb, currentColor 20%, transparent);background:transparent;color:inherit;cursor:pointer;";
    const icon = document.createElement("lariv-icon");
    icon.setAttribute("name", "x");
    icon.style.cssText = "width:1.25rem;height:1.25rem;";
    remove.append(icon);
    remove.addEventListener("click", () => {
      row.remove();
      if (this.querySelectorAll(":scope > [data-row]").length === 0) {
        this.#addRow();
      }
      this.#sync();
    });

    row.append(fkey, formulaInput, remove);
    this.appendChild(row);
  }

  #sync() {
    const val = this.value;
    this.internals_.setFormValue(val);
    this.setAttribute("value", val);
  }
}

if (!customElements.get("lariv-input-journal-template")) {
  customElements.define("lariv-input-journal-template", LarivInputJournalTemplate);
}

class LarivWebsitePageSource extends HTMLElement {
  static formAssociated = true;

  #internals;
  #mode = "existing";

  constructor() {
    super();
    this.#internals = this.attachInternals();
    this.attachShadow({ mode: "open" });
  }

  get value() {
    return this.#mode;
  }

  set value(v) {
    this.#setMode(this.#normalizeMode(v));
  }

  #normalizeMode(v) {
    if (v === "create_new" || v === "directory") return v;
    return "existing";
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) {
      this.#sync();
      return;
    }

    this.#mode = this.#normalizeMode(this.getAttribute("value") || "existing");

    this.shadowRoot.innerHTML = `<style>
:host { display: block; font: inherit; color: var(--lariv-base-content, #1f2937); }
:host-context([data-theme="dark"]) { color: var(--lariv-base-content, #a6adbb); }
.tabs { display: flex; gap: 0.5rem; margin-bottom: 0.5rem; flex-wrap: wrap; }
button[part="tab"] {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  padding: 0.35rem 0.75rem;
  border-radius: 0.5rem;
  border: 1px solid color-mix(in srgb, var(--lariv-base-content, #1f2937) 20%, transparent);
  background: transparent;
  color: inherit;
  font: inherit;
  font-size: 0.875rem;
  font-weight: 600;
  cursor: pointer;
}
:host-context([data-theme="dark"]) button[part="tab"] {
  border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent);
}
button[part="tab"][aria-pressed="true"] {
  background: var(--lariv-primary, #422ad5);
  border-color: var(--lariv-primary, #422ad5);
  color: var(--lariv-primary-content, #fff);
}
:host-context([data-theme="dark"]) button[part="tab"][aria-pressed="true"] {
  background: var(--lariv-primary, #661ae6);
  border-color: var(--lariv-primary, #661ae6);
}
.panel[hidden] { display: none; }
</style>
<div part="tabs" class="tabs" role="group" aria-label="Page source">
  <button part="tab" type="button" data-mode="existing">Template Page</button>
  <button part="tab" type="button" data-mode="create_new">Create new HTML file</button>
  <button part="tab" type="button" data-mode="directory">Directory</button>
</div>
<div part="panel-existing" class="panel">
  <slot name="existing"></slot>
</div>
<div part="panel-create" class="panel">
  <slot name="create"></slot>
</div>
<div part="panel-directory" class="panel">
  <slot name="directory"></slot>
</div>`;

    this.shadowRoot.querySelectorAll('button[part="tab"]').forEach((btn) => {
      btn.addEventListener("click", () => {
        this.#setMode(btn.getAttribute("data-mode") || "existing");
      });
    });

    this.#sync();
  }

  #setMode(mode) {
    this.#mode = this.#normalizeMode(mode);
    this.setAttribute("value", this.#mode);
    this.#sync();
  }

  #sync() {
    this.#internals.setFormValue(this.#mode);
    const buttons = this.shadowRoot.querySelectorAll('button[part="tab"]');
    buttons.forEach((btn) => {
      const active = btn.getAttribute("data-mode") === this.#mode;
      btn.setAttribute("aria-pressed", active ? "true" : "false");
    });

    const existingPanel = this.shadowRoot.querySelector('[part="panel-existing"]');
    const createPanel = this.shadowRoot.querySelector('[part="panel-create"]');
    const directoryPanel = this.shadowRoot.querySelector('[part="panel-directory"]');
    if (existingPanel) existingPanel.hidden = this.#mode !== "existing";
    if (createPanel) createPanel.hidden = this.#mode !== "create_new";
    if (directoryPanel) directoryPanel.hidden = this.#mode !== "directory";

    this.querySelectorAll('[slot="existing"], [slot="create"], [slot="directory"]').forEach((el) => {
      const slotName = el.getAttribute("slot");
      const active =
        (slotName === "existing" && this.#mode === "existing") ||
        (slotName === "create" && this.#mode === "create_new") ||
        (slotName === "directory" && this.#mode === "directory");
      el.querySelectorAll("input, select, textarea, lariv-input-text, lariv-input-foreign-key, lariv-input-checkbox").forEach((ctrl) => {
        if (active) ctrl.removeAttribute("disabled");
        else ctrl.setAttribute("disabled", "");
      });
      if (el.matches("input, select, textarea, lariv-input-text, lariv-input-foreign-key, lariv-input-checkbox")) {
        if (active) el.removeAttribute("disabled");
        else el.setAttribute("disabled", "");
      }
    });
  }
}

if (!customElements.get("lariv-website-page-source")) {
  customElements.define("lariv-website-page-source", LarivWebsitePageSource);
}

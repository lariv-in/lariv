import { priorityTextColor } from "./lariv-theme.js";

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

const checkmark = (color) =>
  `url("data:image/svg+xml,${encodeURIComponent(
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="${color}" stroke-width="2.25" stroke-linecap="round" stroke-linejoin="round"><path d="M3.5 8.5l3 3 6-6.5"/></svg>`
  )}")`;

class LarivInputCheckbox extends HTMLElement {
  static formAssociated = true;

  constructor() {
    super();
    this.internals_ = this.attachInternals();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount === 0) {
      this.shadowRoot.innerHTML = `<style>
:host { display: block; margin-block: 0.25rem; color: var(--lariv-color-0-text); font: inherit; font-family: Satoshi, sans-serif; }
label[part="label"] { display: flex; flex-direction: row; align-items: center; gap: 0.5rem; font-size: 0.875rem; font-weight: 700; cursor: pointer; color: inherit; }
[part="control"] { -webkit-appearance: none; appearance: none; width: 1.5rem; height: 1.5rem; margin: 0; flex: none; box-sizing: border-box; border: 1.5px solid var(--lariv-color-4); border-radius: 0.25rem; background-color: var(--lariv-color-0); background-repeat: no-repeat; background-position: center; background-size: 0.95rem; cursor: pointer; }
[part="control"]:hover { border-color: var(--lariv-selection-6); }
[part="control"]:checked { background-color: var(--lariv-selection-6); border-color: var(--lariv-selection-6); background-image: var(--lariv-checkbox-check); }
[part="control"]:focus-visible { outline: 2px solid var(--lariv-selection-6); outline-offset: 2px; }
[part="control"]:disabled { opacity: 0.5; cursor: not-allowed; }
</style>
<label part="label">
  <input part="control" type="checkbox" value="true">
  <span part="label-text"></span>
</label>`;

      const control = this.shadowRoot.querySelector('[part="control"]');
      this.shadowRoot.querySelector('[part="label-text"]').textContent = this.getAttribute("label") || "";
      if (this.hasAttribute("checked")) control.checked = true;
      if (this.hasAttribute("name")) control.name = this.getAttribute("name");
      if (this.hasAttribute("required")) control.required = true;
      if (this.hasAttribute("disabled")) control.disabled = true;

      const syncFormValue = () => {
        this.internals_.setFormValue(control.checked ? (control.value || "true") : null);
      };
      control.addEventListener("change", () => {
        this.toggleAttribute("checked", control.checked);
        syncFormValue();
        this.dispatchEvent(new Event("change", { bubbles: true }));
        if (this.hasAttribute("state")) {
          this.dispatchEvent(new CustomEvent("lariv-state-change", {
            bubbles: true,
            detail: { field: this.getAttribute("state"), value: control.checked },
          }));
        }
      });
      syncFormValue();
    }

    const control = this.shadowRoot.querySelector('[part="control"]');
    if (control) {
      if (!this._onThemeChanged) {
        this._onThemeChanged = () => {
          control.style.setProperty("--lariv-checkbox-check", checkmark(priorityTextColor(6, "selection")));
        };
      }
      this._onThemeChanged();
      document.addEventListener("lariv-theme-changed", this._onThemeChanged);
    }
  }

  disconnectedCallback() {
    if (this._onThemeChanged) document.removeEventListener("lariv-theme-changed", this._onThemeChanged);
  }

  get checked() {
    const control = this.shadowRoot?.querySelector('[part="control"]');
    return control ? control.checked : this.hasAttribute("checked");
  }

  set checked(v) {
    const next = Boolean(v);
    this.toggleAttribute("checked", next);
    const control = this.shadowRoot?.querySelector('[part="control"]');
    if (control) {
      control.checked = next;
      this.internals_.setFormValue(next ? (control.value || "true") : null);
    }
  }

  get value() {
    const control = this.shadowRoot?.querySelector('[part="control"]');
    return control?.checked ? (control.value || "true") : "";
  }
}

if (!customElements.get("lariv-input-checkbox")) customElements.define("lariv-input-checkbox", LarivInputCheckbox);

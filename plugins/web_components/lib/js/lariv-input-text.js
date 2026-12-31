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

export class LarivInputText extends HTMLElement {
  static formAssociated = true;
  static slottedControl = false;

  #control() {
    return this.constructor.slottedControl
      ? this.querySelector(':scope > input[slot="control"]')
      : this.shadowRoot?.querySelector('[part="control"]');
  }

  controlHTML() {
    if (this.constructor.slottedControl) return `<slot name="control"></slot>`;
    const type = this.constructor.controlType || "text";
    return `<input part="control" type="${type}">`;
  }

  controlStyle() {
    return "";
  }

  formValueFor(control) {
    if (control.type === "checkbox") {
      return control.checked ? (control.value || "true") : null;
    }
    if (control.type === "file") {
      const fd = new FormData();
      for (const f of control.files) fd.append(this.getAttribute("name") || "file", f);
      return fd;
    }
    return control.value;
  }

  constructor() {
    super();
    this.internals_ = this.attachInternals();
    this.attachShadow({ mode: "open" });
  }

  connectedCallback() {
    if (this.shadowRoot.childElementCount > 0) return;
    this.shadowRoot.innerHTML = `<style>
:host { display: block; margin-block: 0.25rem; color: var(--lariv-color-0-text); font: inherit; font-family: Satoshi, sans-serif; }
:host([hidden]) { display: none; }
label[part="label"] { display: flex; flex-direction: column; align-items: flex-start; gap: 0.25rem; font-size: 0.875rem; font-weight: 700; padding: 0; color: inherit; }
[part="control"], ::slotted(input) { width: 100%; box-sizing: border-box; padding: 0 0.75rem; border: 1px solid var(--lariv-color-3); border-radius: 0.25rem; background: var(--lariv-color-0); color: inherit; font: inherit; font-size: 0.875rem; font-weight: 700; height: 2.5rem; box-shadow: 0 1px 0 var(--lariv-color-1) inset, 0 -1px 0 color-mix(in oklab, var(--lariv-color-0) 10%, transparent) inset; }
[part="control"]:focus, ::slotted(input:focus) { outline: 2px solid var(--lariv-selection-4); outline-offset: 2px; }
[part="error"] { color: inherit; font-weight: 700; font-size: 0.875rem; }
${this.controlStyle()}
</style>
<label part="label"></label>
${this.controlHTML()}`;

    const label = this.shadowRoot.querySelector('[part="label"]');
    const labelText = this.getAttribute("label") || "";
    if (label && !label.textContent) label.textContent = labelText;
    let control = this.#control();
    if (!control && this.constructor.slottedControl) {
      control = document.createElement("input");
      control.setAttribute("slot", "control");
      control.setAttribute("part", "control");
      this.appendChild(control);
    }
    if (control) {
      for (const a of ["name", "value", "placeholder", "type", "min", "max", "step", "autocomplete", "inputmode", "aria-label", "aria-describedby", "aria-invalid"]) {
        if (this.hasAttribute(a)) control.setAttribute(a, this.getAttribute(a));
      }
      if (this.constructor.controlType && control.localName === "input") {
        control.type = this.constructor.controlType;
      }
      if (this.hasAttribute("required")) control.setAttribute("required", "");
      if (this.hasAttribute("disabled")) control.setAttribute("disabled", "");
      if (this.hasAttribute("readonly")) control.setAttribute("readonly", "");
      if (this.hasAttribute("checked") && control.type === "checkbox") control.checked = true;
      if (this.hasAttribute("multiple")) control.setAttribute("multiple", "");
      if (labelText && !control.hasAttribute("aria-label")) {
        control.setAttribute("aria-label", labelText);
      }
      if (label) {
        label.addEventListener("click", () => control.focus());
      }
      const syncValue = () => {
        if (this.internals_) this.internals_.setFormValue(this.formValueFor(control));
        if (this.hasAttribute("state") && control.type === "checkbox") {
          this.dispatchEvent(new CustomEvent("lariv-state-change", {
            bubbles: true,
            detail: { field: this.getAttribute("state"), value: control.checked }
          }));
        }
      };
      control.addEventListener("input", syncValue);
      control.addEventListener("change", syncValue);
      if (this.internals_ && control.type !== "file") {
        this.internals_.setFormValue(this.formValueFor(control));
      }
    }
    const title = this.shadowRoot.querySelector('[part="title"]');
    if (title) title.textContent = this.getAttribute("title") || "";
  }

  get value() {
    const el = this.#control();
    return el ? el.value : (this.getAttribute("value") || "");
  }
  set value(v) {
    this.setAttribute("value", v);
    const el = this.#control();
    if (el) el.value = v;
    this.internals_?.setFormValue(v);
  }
  get files() {
    const el = this.#control();
    return el?.files || null;
  }
}

if (!customElements.get("lariv-input-text")) customElements.define("lariv-input-text", LarivInputText);

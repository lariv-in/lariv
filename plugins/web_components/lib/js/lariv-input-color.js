import { LarivInputText } from "./lariv-input-text.js";

class LarivInputColor extends LarivInputText {
  static controlType = "color";

  controlHTML() {
    return `<div part="row"><input part="control" type="color"><span part="hex"></span></div>`;
  }

  controlStyle() {
    return `[part="row"] { display: inline-flex; align-items: center; gap: 0.5rem; }
[part="control"] { width: 3.5rem; padding: 0.25rem; cursor: pointer; }
[part="hex"] { font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace; font-size: 0.875rem; font-weight: 600; color: var(--lariv-base-content, #18181b); }
:host-context([data-theme="dark"]) [part="hex"] { color: var(--lariv-base-content, #a6adbb); }`;
  }

  connectedCallback() {
    const first = this.shadowRoot.childElementCount === 0;
    super.connectedCallback();
    if (!first) return;
    const control = this.shadowRoot.querySelector('[part="control"]');
    const hex = this.shadowRoot.querySelector('[part="hex"]');
    if (!control || !hex) return;
    if (!control.value) control.value = "#6366f1";
    hex.textContent = control.value;
    if (this.internals_) this.internals_.setFormValue(control.value);
    control.addEventListener("input", () => {
      hex.textContent = control.value;
    });
  }

  set value(v) {
    super.value = v;
    const hex = this.shadowRoot?.querySelector('[part="hex"]');
    const control = this.shadowRoot?.querySelector('[part="control"]');
    if (hex && control) hex.textContent = control.value;
  }

  get value() {
    return super.value;
  }
}

if (!customElements.get("lariv-input-color")) customElements.define("lariv-input-color", LarivInputColor);

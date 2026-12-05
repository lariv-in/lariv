import "./lariv-icon.js";
import { LarivInputText } from "./lariv-input-text.js";

class LarivInputPassword extends LarivInputText {
  static controlType = "password";
  static slottedControl = true;

  controlHTML() {
    return `<div part="row"><slot name="control"></slot><button type="button" part="toggle" aria-label="Show password" aria-pressed="false"><lariv-icon name="eye"></lariv-icon></button></div>`;
  }

  controlStyle() {
    return `:host { min-width: 0; }
[part="row"] { display: flex; width: 100%; min-width: 0; align-items: stretch; }
[part="row"] ::slotted(input) { flex: 1; width: auto; min-width: 0; box-sizing: border-box; padding: 0 0.75rem; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 20%, transparent); border-radius: 0.25rem 0 0 0.25rem; background: var(--lariv-base-100, #fff); color: color-mix(in srgb, var(--lariv-base-content, #18181b) 60%, transparent); font: inherit; font-size: 0.875rem; font-weight: 700; height: 2.5rem; box-shadow: 0 1px 0 color-mix(in srgb, var(--lariv-base-content, #18181b) 2%, transparent) inset, 0 -1px 0 rgb(255 255 255 / 0.1) inset; }
:host-context([data-theme="dark"]) [part="row"] ::slotted(input) { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); background: var(--lariv-base-100, #1d232a); color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 60%, transparent); }
[part="row"] ::slotted(input:focus) { outline: 2px solid var(--lariv-primary, #422ad5); outline-offset: 2px; position: relative; z-index: 1; }
:host-context([data-theme="dark"]) [part="row"] ::slotted(input:focus) { outline-color: var(--lariv-primary, #661ae6); }
[part="row"] ::slotted(input::-ms-reveal),
[part="row"] ::slotted(input::-ms-clear) { display: none; }
[part="toggle"] { display: inline-flex; align-items: center; justify-content: center; flex: none; box-sizing: border-box; width: 2.5rem; height: 2.5rem; margin-inline-start: -1px; padding: 0; border: 1px solid color-mix(in srgb, var(--lariv-base-content, #18181b) 20%, transparent); border-radius: 0 0.25rem 0.25rem 0; background: var(--lariv-base-200, #f2f2f2); color: var(--lariv-base-content, #18181b); font: inherit; cursor: pointer; }
:host-context([data-theme="dark"]) [part="toggle"] { border-color: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 20%, transparent); background: var(--lariv-base-200, #191e24); color: var(--lariv-base-content, #a6adbb); }
[part="toggle"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #1f2937) 10%, var(--lariv-base-200, #f2f2f2)); }
:host-context([data-theme="dark"]) [part="toggle"]:hover { background: color-mix(in srgb, var(--lariv-base-content, #a6adbb) 10%, var(--lariv-base-200, #191e24)); }
[part="toggle"]:hover, [part="toggle"]:focus-visible { position: relative; z-index: 1; }
[part="toggle"] lariv-icon { width: 1.25rem; height: 1.25rem; }`;
  }

  connectedCallback() {
    const first = this.shadowRoot.childElementCount === 0;
    super.connectedCallback();
    if (!first) return;
    const control = this.querySelector(':scope > input[slot="control"]');
    const toggle = this.shadowRoot.querySelector('[part="toggle"]');
    const icon = toggle?.querySelector("lariv-icon");
    if (!control || !toggle) return;
    toggle.addEventListener("click", () => {
      const showing = control.type === "text";
      control.type = showing ? "password" : "text";
      toggle.setAttribute("aria-pressed", showing ? "false" : "true");
      toggle.setAttribute("aria-label", showing ? "Show password" : "Hide password");
      if (icon) icon.setAttribute("name", showing ? "eye" : "eye-off");
    });
  }
}

if (!customElements.get("lariv-input-password")) customElements.define("lariv-input-password", LarivInputPassword);

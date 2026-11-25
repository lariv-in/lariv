import { LarivFieldText } from "./lariv-field-text.js";

class LarivFieldTitle extends LarivFieldText {
  fieldStyle() {
    return `[part="body"] { font-size: 1.25rem; font-weight: 600; color: var(--lariv-primary, #422ad5); }
:host-context([data-theme="dark"]) [part="body"] { color: var(--lariv-primary, #661ae6); }`;
  }
}

if (!customElements.get("lariv-field-title")) customElements.define("lariv-field-title", LarivFieldTitle);
